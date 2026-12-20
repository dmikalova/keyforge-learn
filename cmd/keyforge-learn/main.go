// Command keyforge-learn serves the KeyForge learn-to-play guide and the
// searchable rules glossary at learn.keyforge.cards.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/dmikalova/mklv-ui/feedback"

	"github.com/dmikalova/keyforge-learn/internal/cards"
	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/feed"
	"github.com/dmikalova/keyforge-learn/internal/groups"
	"github.com/dmikalova/keyforge-learn/internal/rulings"
	"github.com/dmikalova/keyforge-learn/internal/server"
)

const (
	readHeaderTimeout = 10 * time.Second
	shutdownTimeout   = 20 * time.Second
	defaultPort       = "8080"
	datasetTimeout    = 60 * time.Second
	// feedPeriod is how often the rulings feed checks for a change that no
	// request of this instance made, such as an import or another instance.
	feedPeriod = 10 * time.Minute
)

func main() {
	if err := run(); err != nil {
		slog.Error("keyforge-learn stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)

	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	c, err := content.Load()
	if err != nil {
		return fmt.Errorf("load the content: %w", err)
	}

	// On Cloud Run the feedback form sends to the admin inbox. The Discord
	// webhook of the mounted secrets is the fallback. Without the secrets
	// file, as in local work, the form is off.
	webhook, err := feedback.ReadWebhook(feedback.DefaultSecretsPath)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// The card images come from the keyforge-data dataset. The first load
	// runs before the server starts, so the first page has its cards. If it
	// fails, the pages show no cards until a later load works.
	datasetURL := os.Getenv("DATASET_URL")
	if datasetURL == "" {
		datasetURL = cards.DefaultURL
	}

	loader := cards.NewLoader(datasetURL, log)

	loadCtx, cancelLoad := context.WithTimeout(ctx, datasetTimeout)
	if err := loader.Refresh(loadCtx); err != nil {
		log.Warn("first load of the card data", "error", err)
	}

	cancelLoad()

	go loader.Run(ctx)

	// The group finder reads the groups file of keyforge-data, or
	// GROUPS_URL (a URL or a local file). A failed first load shows the
	// empty list until a later load works.
	groupsURL := os.Getenv("GROUPS_URL")
	if groupsURL == "" {
		groupsURL = groups.DefaultURL
	}

	groupList := groups.NewLoader(groupsURL, log)

	loadCtx, cancelLoad = context.WithTimeout(ctx, datasetTimeout)
	if err := groupList.Refresh(loadCtx); err != nil {
		log.Warn("first load of the groups", "error", err)
	}

	cancelLoad()

	go groupList.Run(ctx)

	// The rulings review reads Postgres. Without a database URL the review
	// answers 503 and the rest of the site works.
	var (
		store server.Rulings
		docs  server.Documents
		agent server.Agentics
		pub   *feed.Publisher
	)

	sec, err := readSecrets(feedback.DefaultSecretsPath)
	if err != nil {
		return err
	}

	if sec.DatabaseURL != "" {
		rs, err := rulings.Open(ctx, sec.DatabaseURL)
		if err != nil {
			return err
		}
		defer rs.Close()

		// The other keyforge.cards sites read the published rulings from
		// the public bucket. Without a bucket, as in local work, the feed
		// file is off, but the publisher still builds the glossary.
		var sink feed.Sink
		if bucket := os.Getenv("RULINGS_FEED_BUCKET"); bucket != "" {
			sink = feed.GCS{Bucket: bucket}
		}

		pub = feed.NewPublisher(rs, sink, feedPeriod, log).
			WithTitles(func() map[string]string { return loader.Current().Titles() })
		store = server.NotifyChanges(rs, pub.Kick)
		docs = rs
		agent = rs

		if seeded, err := rs.SeedDocument(
			ctx,
			rulings.DocTimingChart,
			rulings.TimingChartSeed,
		); err != nil {
			log.Error("seed the timing chart", "error", err)
		} else if seeded {
			log.Info("seeded the timing chart")
		}
	} else {
		log.Warn("no database URL: the rulings review is off")
	}

	site := server.New(server.Options{
		Content:     c,
		Cards:       loader,
		Feedback:    server.Feedback(webhook, log),
		Groups:      groupList,
		Rulings:     store,
		Documents:   docs,
		AAWiki:      server.NewAAWiki(sec.AAUser, sec.AAPassword),
		Agentics:    agent,
		BotSecret:   sec.BotSecret,
		LoginSecret: sec.LoginSecret,
		AccountData: server.AccountDataVerifier(accountDataCallers()),
		Submissions: server.Submissions(webhook, log),
		Logger:      log,
	})

	if pub != nil {
		go pub.WithListener(site.SetRulings).Run(ctx)
	}

	if docs != nil {
		go refreshDocuments(ctx, site)
	}

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           site.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
	}

	errs := make(chan error, 1)

	go func() {
		log.Info("listening", "port", port, "entries", len(c.Entries), "chapters", len(c.Chapters))

		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs <- err
		}
	}()

	select {
	case err := <-errs:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		log.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shut down: %w", err)
	}

	return nil
}

// accountDataCallersEnv lists the service account emails that may call the
// account data endpoints: the login service. Empty turns every call away.
const accountDataCallersEnv = "ACCOUNT_DATA_CALLERS"

func accountDataCallers() []string {
	return strings.FieldsFunc(strings.ToLower(os.Getenv(accountDataCallersEnv)),
		func(r rune) bool { return r == ',' || r == ' ' })
}

// docPeriod is how often an instance reads the published documents, so that
// a publish on another instance shows within it.
const docPeriod = time.Minute

func refreshDocuments(ctx context.Context, site *server.Server) {
	t := time.NewTicker(docPeriod)
	defer t.Stop()

	for {
		site.RefreshDocuments(ctx)

		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

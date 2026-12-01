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
	"syscall"
	"time"

	"github.com/dmikalova/keyforge-learn/internal/cards"
	"github.com/dmikalova/keyforge-learn/internal/content"
	"github.com/dmikalova/keyforge-learn/internal/feedback"
	"github.com/dmikalova/keyforge-learn/internal/server"
)

const (
	readHeaderTimeout = 10 * time.Second
	shutdownTimeout   = 20 * time.Second
	defaultPort       = "8080"
	datasetTimeout    = 60 * time.Second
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

	// The feedback form posts to the Discord webhook of the mounted secrets.
	// Without the secrets file, as in local work, the form is off.
	webhook, err := feedback.ReadWebhook(feedback.DefaultSecretsPath)
	if err != nil {
		return err
	}

	var fb http.Handler
	if h := feedback.New(webhook, log); h.Enabled() {
		fb = h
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

	srv := &http.Server{
		Addr: ":" + port,
		Handler: server.New(server.Options{Content: c, Cards: loader, Feedback: fb, Logger: log}).
			Handler(),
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

package server

import (
	"context"
	"image"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	kfui "github.com/dmikalova/keyforge-ui"
	kfpreview "github.com/dmikalova/keyforge-ui/preview"
	"github.com/dmikalova/mklv-ui/feedback"
	"github.com/dmikalova/mklv-ui/preview"

	"github.com/dmikalova/keyforge-learn/internal/groups"
	"github.com/dmikalova/keyforge-learn/internal/web"
)

// Groups is the part of groups.Loader the server uses.
type Groups interface {
	Current() *groups.Directory
}

// local serves the group finder.
func (s *Server) local(w http.ResponseWriter, r *http.Request) {
	v := s.view(r, "Find a KeyForge group", web.LocalDescription, "local")
	v.Feedback = s.submit.Enabled()
	v.OGPath = web.LocalOGPath
	v.OGAlt = "Find a KeyForge group near you"

	var d *groups.Directory
	if s.groups != nil {
		d = s.groups.Current()
	}

	s.render(w, r, web.LocalPage(v, d))
}

// localLook is the link preview of the group finder.
var localLook = kfpreview.Look{
	Title:    "Find a KeyForge group",
	Subtitle: "Stores, clubs and online groups near you. Learn to play KeyForge.",
	Cards:    []string{"images/art/product/tokens.webp"},
	Draw:     func(imgs []image.Image) preview.Art { return kfpreview.Picture(imgs[0]) },
}

// ogLocal serves the link preview of the group finder. If the image cannot
// be drawn, the Learn preview goes out with a short cache.
func (s *Server) ogLocal(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), ogTimeout)
	defer cancel()

	b, err := s.og.drawLook(ctx, "local", localLook)
	cache := cacheOG
	contentType := "image/jpeg"

	if err != nil {
		s.log.Warn("draw the local preview", "error", err)

		if b, err = fs.ReadFile(kfui.Previews(), "previews/"+kfui.Learn+".webp"); err != nil {
			http.Error(w, "no image", http.StatusServiceUnavailable)

			return
		}

		cache = cacheShort
		contentType = "image/webp"
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", cache)
	_, _ = w.Write(b)
}

// submissionFields are the fields of the add-your-group form, in the order
// of the message, with their names for people.
var submissionFields = []struct{ key, name string }{
	{"kind", "Kind"},
	{"country", "Country"},
	{"region", "Region"},
	{"city", "City"},
	{"site", "Website"},
	{"discord", "Discord"},
	{"facebook", "Facebook"},
	{"meetup", "Meetup"},
	{"schedule", "When"},
	{"contact", "Contact"},
}

// maxField is the longest value of a form field in the message.
const maxField = 300

// Submissions returns the handler of the add-your-group form. It sends each
// group to the admin inbox like the feedback form (feedback.NewSender), with
// the limits of the feedback form: five posts, then one each two minutes for
// each address. A person reads the item and adds the group to keyforge-data.
func Submissions(webhook string, log *slog.Logger) *feedback.Handler {
	return feedback.New(feedback.Config{
		Site:         "learn.keyforge.cards",
		Title:        "learn.keyforge.cards group submission",
		Sender:       feedback.NewSender(webhook),
		Logger:       log,
		MessageField: "name",
		MaxMessage:   100,
		Describe:     describeSubmission,
	})
}

// describeSubmission returns the fields of a submission that are set.
func describeSubmission(_ *http.Request, s feedback.Submission) []feedback.Field {
	var out []feedback.Field

	for _, f := range submissionFields {
		v := strings.TrimSpace(s.Values[f.key])
		if v == "" {
			continue
		}

		if utf8.RuneCountInString(v) > maxField {
			v = string([]rune(v)[:maxField]) + "…"
		}

		out = append(out, feedback.Field{Name: f.name, Value: v})
	}

	return out
}

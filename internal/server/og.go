package server

import (
	"context"
	"fmt"
	"image"
	"io/fs"
	"net/http"
	"strings"
	"time"

	kfui "github.com/dmikalova/keyforge-ui"
	kfpreview "github.com/dmikalova/keyforge-ui/preview"
	"github.com/dmikalova/mklv-ui/preview"

	"github.com/dmikalova/keyforge-learn/internal/content"
)

const (
	// ogTimeout bounds one render, the image fetch included.
	ogTimeout = 15 * time.Second
	// cacheOG is the header of a chapter preview. The chapters change with a
	// deploy, so the cache is a day, not a year.
	cacheOG = "public, max-age=86400"
	// cacheShort is the header of the fallback, so a crawler tries again.
	cacheShort = "public, max-age=300"
)

// chapterArt is the art of the preview of each chapter, as paths in the
// public bucket. One card gets labels, one image shows large, and more
// images lie in a fan.
var chapterArt = map[string][]string{
	"the-goal": {"images/art/product/tokens.webp"},
	"setup":    {"images/icons/token/keys-line.webp"},
	"your-turn": {
		"images/cards/callofthearchons/048.webp",
		"images/cards/windsofexchange/221.webp",
		"images/cards/callofthearchons/351.webp",
	},
	"cards":       {"images/cards/aemberskies/275.webp"},
	"using-cards": {"images/cards/windsofexchange/221.webp"},
	"aember":      {"images/icons/token/aember-6.webp"},
	"first-game":  {"images/art/box/starter-windsofexchange.webp"},
}

// chapterPreviews draws the link preview of each chapter and keeps it.
type chapterPreviews struct {
	images kfpreview.Images
	cache  *preview.Cache
}

func newChapterPreviews(images kfpreview.Images) *chapterPreviews {
	if images == nil {
		images = kfpreview.BucketImages(&http.Client{Timeout: ogTimeout})
	}

	return &chapterPreviews{images: kfpreview.CachedImages(images), cache: preview.NewCache(16)}
}

// look returns the look of the preview of a chapter: its title, its number
// and its art.
func chapterLook(ch content.Chapter, total int) kfpreview.Look {
	l := kfpreview.Look{
		Title:    ch.Title,
		Subtitle: fmt.Sprintf("Chapter %d of %d. Learn to play KeyForge.", ch.Number, total),
		Cards:    chapterArt[ch.Slug],
	}

	switch {
	case ch.Slug == "cards":
		l.Draw = func(imgs []image.Image) preview.Art { return kfpreview.Anatomy(imgs[0], kfpreview.CardLabels) }
	case len(l.Cards) == 1:
		l.Draw = func(imgs []image.Image) preview.Art { return kfpreview.Picture(imgs[0]) }
	}

	return l
}

func (p *chapterPreviews) draw(ctx context.Context, ch content.Chapter, total int) ([]byte, error) {
	return p.drawLook(ctx, ch.Slug, chapterLook(ch, total))
}

// drawLook draws the preview of a look and keeps it under key.
func (p *chapterPreviews) drawLook(
	ctx context.Context,
	key string,
	look kfpreview.Look,
) ([]byte, error) {
	b, _, err := p.cache.Get(key, func() ([]byte, bool, error) {
		app, _ := kfui.AppByID(kfui.Learn)

		spec, err := kfpreview.Spec(ctx, app, look, p.images)
		if err != nil {
			return nil, false, err
		}

		img, err := preview.Render(spec, preview.OG)
		if err != nil {
			return nil, false, err
		}

		jpg, err := preview.JPEG(img, kfui.PreviewLimit)

		return jpg, err == nil, err
	})

	return b, err
}

// ogChapter serves the link preview of a chapter: /og/c/<slug>.jpg. If the
// image cannot be drawn, the Learn preview goes out with a short cache. A
// preview never answers 500.
func (s *Server) ogChapter(w http.ResponseWriter, r *http.Request) {
	slug, ok := strings.CutSuffix(r.PathValue("file"), ".jpg")

	i, found := s.content.Chapter(slug)
	if !ok || !found {
		http.NotFound(w, r)

		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), ogTimeout)
	defer cancel()

	b, err := s.og.draw(ctx, s.content.Chapters[i], len(s.content.Chapters))
	cache := cacheOG
	contentType := "image/jpeg"

	if err != nil {
		s.log.Warn("draw a chapter preview", "error", err, "chapter", slug)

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

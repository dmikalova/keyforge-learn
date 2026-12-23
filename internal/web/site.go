// Package web renders the pages and holds the frame and the static files.
package web

import (
	"embed"
	"io/fs"

	kfui "github.com/dmikalova/keyforge-ui"
	"github.com/dmikalova/mklv-ui/assets"
	"github.com/dmikalova/mklv-ui/layout"
)

//go:embed static
var embedded embed.FS

// Static is the static file tree: CSS, JS, fonts and images.
var Static = func() fs.FS {
	sub, err := fs.Sub(embedded, "static")
	if err != nil {
		panic(err) // The embed directive guarantees the directory.
	}

	return sub
}()

// StorageDone is the localStorage key of the guide progress. learn.js keeps
// the slugs of the finished chapters in it.
const StorageDone = "learn.done"

// Site is the frame of every page: the header, the dialogs, the themes and
// the static files. kfui.Themes builds the themes. Its test fails on a theme
// below the contrast minimums, so a bad theme cannot get here.
var Site = func() *layout.Site {
	s, err := kfui.NewSite(kfui.Site{
		App:         kfui.Learn,
		Static:      Static,
		Title:       "Learn KeyForge",
		Description: HomeDescription,
		Intro:       aboutText(),
		Credits: []layout.Credit{
			{
				Text: "Rules text: the KeyForge Master Rulebook, by Ghost Galaxy",
				URL:  "https://keyforging.com",
			},
			kfui.CreditMasterVault,
			{
				Text: "The card data is built with keyforge-data",
				URL:  "https://github.com/dmikalova/keyforge-data",
			},
			kfui.CreditEmoji,
		},
		Search:   true,
		Feedback: true,
		Styles:   []string{assets.PeekCSS, kfui.CardViewCSS, "css/app.css"},
		Scripts:  []string{assets.Peek, "js/learn.js"},
	})
	if err != nil {
		panic(err)
	}

	return s
}()

// WithFeedback returns a copy of Site with the feedback form on or off.
func WithFeedback(on bool) *layout.Site {
	s := *Site
	s.Feedback = on

	return &s
}

// siteFor is the frame of a page, with the feedback form on or off.
func siteFor(v PageView) *layout.Site { return WithFeedback(v.Feedback) }

// HasAsset reports whether static file name exists.
func HasAsset(name string) bool { return Site.Files.HasAsset(name) }

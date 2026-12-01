# keyforge-learn

Conventions for this repository. The open work is in `docs/todo.md`.

## Validation

Run `mage ci:fix && mage ci:check` before calling work done. It must print
`ALL GREEN`. The build step also fails when a `.templ` file changed without
`mage templ`.

Before you push a change to a page, the CSS or `learn.js`, load the page in
headless Chrome and look at it. Headless Chrome does not go below a 500 px
viewport.

## Package layout

| Path                 | Role                                                   |
| -------------------- | ------------------------------------------------------ |
| `cmd/keyforge-learn` | The Cloud Run entrypoint: load the content, serve      |
| `internal/content`   | The guide chapters, the rulebook and the glossary      |
| `internal/cards`     | The card dataset loader, for the card images           |
| `internal/server`    | The routes                                             |
| `internal/web`       | templ pages, view models and the embedded static files |
| `internal/feedback`  | The feedback form sender, copied from keyforge-gallery |

## Rules

- **The guide is for a new player.** Keep a chapter short. Explain a word
  the first time it is used. Link to the glossary for detail.
- **Do not edit `rulebook.md`.** It is a copy of the vex conversion. Fix
  conversion leftovers in `cleanBody` in `internal/content`.
- **Images come from keyforge-data.** Use a `<kf-*>` tag for a card, icon or
  art file. Add a new shared image to keyforge-data `assets/`, not here.
- **Annotated card parts are in percent of the card image.** `partBoxes` in
  `internal/web/kf.go` holds them. Check a new card in the browser.
- **A new search word goes in `aliases.go`.** The test fails for an alias
  that names no entry.
- **Commit the generated templ code.** Run `mage templ` after editing a
  `.templ` file.
- **Do not edit the theme files by hand.** Run `mage theme`.
- **The Discord webhook URL is a credential.** It never appears in a log or
  an error.

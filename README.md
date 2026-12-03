# keyforge-learn

The KeyForge learn-to-play guide and rules glossary at
[learn.keyforge.cards](https://learn.keyforge.cards).

- **The guide** teaches a new player enough to play a first game with a
  friend. It has 7 short chapters.
- **The glossary** has every entry of the Master Rulebook glossary, the
  general FAQ, the card FAQ and the timing chart, plus quick answers to the
  questions new players ask most. The search is fuzzy and runs in the
  browser as you type.

## How it works

1. The guide chapters are Markdown files in `internal/content/guide`. A file
   is `NN-slug.md`. Its first line is `# Title` and its second paragraph,
   after `>`, is the summary.
2. The glossary comes from `internal/content/rulebook.md`, a copy of
   `vex/docs/keyforge-master-rulebook.md`. Each `##` heading in the
   glossary, the general FAQ and the card FAQ is one entry. The quick answers
   are in `internal/content/quick.md`.
3. `internal/content/aliases.go` adds search words to entries, such as
   "graveyard" for the discard pile.
4. The server renders the Markdown once at start. There is no database.
5. The content writes the live parts as `<kf-*>` tags, which
   `internal/web/kf.go` expands for each dataset version:

   | Tag           | Shows                                                        |
   | ------------- | ------------------------------------------------------------ |
   | `kf-icon`     | A shared icon, such as `token/aember` or `bonus/draw`        |
   | `kf-art`      | A shared art file, such as `logo/keyforge`                   |
   | `kf-anatomy`  | A card image with numbered parts and a legend                |
   | `kf-cards`    | A row of card images that link to the card gallery           |
   | `kf-ready`    | A card ready and exhausted                                   |
   | `kf-playarea` | A mock table in the middle of a game                         |
   | `kf-scene`    | One moment of a turn: forge, house, play, ready, draw, fight |

6. The card images come from the keyforge-data dataset in the public bucket
   (`internal/cards`). The server reads it at start and every 5 minutes.
   `DATASET_URL` sets another pointer file.
7. The icons and the art come from keyforge-data `assets/` (its ADR 0010).
   Add a new image there, not to this repository.
8. `internal/web/static/js/learn.js` builds a word index from the glossary
   page and ranks the entries as the player types.
9. The page frame comes from keyforge-ui and mklv-ui: the sticky header, the
   menu, the Feedback, About, Theme and Help dialogs, the themes and the 404
   page. The header has the Guide and Glossary links and the rules search.

## Routes

| Route                | Purpose                                         |
| -------------------- | ----------------------------------------------- |
| `GET /`              | The home page and the chapter list              |
| `GET /learn/{slug}`  | A guide chapter                                 |
| `GET /glossary`      | The glossary; `?q=` fills the search            |
| `POST /api/feedback` | Send feedback to Discord                        |
| `GET /static/*`      | Embedded files, mklv-ui assets and the themes   |
| `GET /favicon.svg`   | The key of the default theme (keyforge-ui)      |
| `GET /sitemap.xml`   | The home page, the chapters and the glossary    |
| `GET /health`        | Liveness                                        |

## Developing

```sh
mage ci:fix && mage ci:check # must print ALL GREEN
mage templ                   # after editing a .templ file
mage ui:check                # check the pages in headless Chrome
go run ./cmd/keyforge-learn  # then open http://localhost:8080
```

To update the rulebook, copy the new conversion from vex and run the tests:

```sh
cp ../vex/docs/keyforge-master-rulebook.md internal/content/rulebook.md
go test ./...
```

Image names in `internal/web/static/img/rules` drop the leading underscore of
the vex names, because `go:embed` skips files that start with `_`.

The link preview `internal/web/static/img/og.jpg` (1200 × 630) is a
screenshot of `docs/og/og.html`. To change it, edit the page and run:

```sh
chrome --headless=new --hide-scrollbars --virtual-time-budget=8000 \
  --window-size=1200,630 --screenshot=og.png "file://$PWD/docs/og/og.html"
sips -s format jpeg -s formatOptions 88 og.png --out internal/web/static/img/og.jpg
```

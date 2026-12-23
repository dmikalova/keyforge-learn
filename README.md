# keyforge-learn

The KeyForge learn-to-play guide and rules glossary at
[learn.keyforge.cards](https://learn.keyforge.cards).

- **The guide** teaches a new player enough to play a first game with a
  friend. It has 7 short chapters.
- **The glossary** has every published ruling of the rulings manager: the
  rules, the general FAQ, the card FAQ, the FFG rulings, the commentary and
  the timing chart, plus quick answers to the questions new players ask
  most. The search is fuzzy and runs in the browser as you type.

## How it works

1. The guide chapters are Markdown files in `internal/content/guide`. A file
   is `NN-slug.md`. Its first line is `# Title` and its second paragraph,
   after `>`, is the summary.
2. The glossary comes from the published rulings (`content.FromRulings`).
   The rulings feed publisher reads them every 10 minutes and after each
   publish, and the server builds the glossary again. The rules are the
   Archon Arcana glossary pages. A rule without a page, such as Turn
   Sequence, and the quick answers are kf.c-only rulings (`kfc-rule:` and
   `kfc-quick:` import keys) that the export to Archon Arcana skips. The FAQs
   group by their Master Rulebook heading, except the "Timing" heading,
   whose questions are not related: each is its own entry. An entry keeps
   the ID of its old rulebook entry in `data-ids`, so old links still open
   it.
3. `internal/content/rulebook.md` (a copy of
   `vex/docs/keyforge-master-rulebook.md`) and `internal/content/quick.md`
   are the glossary until the rulings have the rules. `go run
   ./cmd/rulings-import` reads them, with the Archon Arcana glossary pages
   from `kfdata aa-glossary`, into the rulings. A rule whose Archon Arcana
   text differs from Master Rulebook v18.4 becomes a draft with the rulebook
   text as its origin.
4. `internal/content/aliases.go` adds search words to entries, such as
   "graveyard" for the discard pile.
5. The server renders the guide Markdown once at start.
6. The content writes the live parts as `<kf-*>` tags, which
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

7. The card images come from the keyforge-data dataset in the public bucket
   (`internal/cards`). The server reads it at start and every 5 minutes.
   `DATASET_URL` sets another pointer file.
8. The icons and the art come from keyforge-data `assets/` (its ADR 0010).
   Add a new image there, not to this repository.
9. `internal/web/static/js/learn.js` builds a word index from the glossary
   page and ranks the entries as the player types. The Codex pages also
   load `codex.js`, the scripts of the manager forms and lists.
10. The page frame comes from keyforge-ui and mklv-ui: the sticky header, the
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

The link preview (1200 × 630) comes from keyforge-ui: `App.OG` gives its
versioned URL, and the old URL `/static/img/og.jpg` serves it too. Change
it in keyforge-ui with `mage previews`.

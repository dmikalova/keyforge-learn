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
4. The server renders the Markdown once at start. There is no database and
   no dataset.
5. `internal/web/static/js/learn.js` builds a word index from the glossary
   page and ranks the entries as the player types.

## Routes

| Route                | Purpose                                         |
| -------------------- | ----------------------------------------------- |
| `GET /`              | The home page and the chapter list              |
| `GET /learn/{slug}`  | A guide chapter                                 |
| `GET /glossary`      | The glossary; `?q=` fills the search            |
| `POST /api/feedback` | Send feedback to Discord                        |
| `GET /static/*`      | Embedded CSS, JS, fonts and images              |
| `GET /favicon.svg`   | The key logo that every keyforge.cards site has |
| `GET /health`        | Liveness                                        |

## Developing

```sh
mage ci:fix && mage ci:check # must print ALL GREEN
mage templ                   # after editing a .templ file
mage theme                   # after editing theme/themes.json
go run ./cmd/keyforge-learn  # then open http://localhost:8080
```

To update the rulebook, copy the new conversion from vex and run the tests:

```sh
cp ../vex/docs/keyforge-master-rulebook.md internal/content/rulebook.md
go test ./...
```

Image names in `internal/web/static/img/rules` drop the leading underscore of
the vex names, because `go:embed` skips files that start with `_`.

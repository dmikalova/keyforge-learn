# keyforge-learn

Part of [keyforge.cards](https://github.com/dmikalova/keyforge.cards).

The KeyForge learn-to-play guide at
[learn.keyforge.cards](https://learn.keyforge.cards).

- **The guide** teaches a new player enough to play a first game with a
  friend. It has 7 short chapters.
- **The quick reference** is the rules of a turn on one page.
- **The group finder** (`/local`) lists the local play groups.

The rules glossary and the rulings manager are Codex, at
[codex.keyforge.cards](https://codex.keyforge.cards)
([keyforge-codex](https://github.com/dmikalova/keyforge-codex)). The header
search and the Glossary links go there.

## How it works

1. The guide chapters are Markdown files in `internal/content/guide`. A file
   is `NN-slug.md`. Its first line is `# Title` and its second paragraph,
   after `>`, is the summary.
2. The server renders the guide Markdown once at start.
3. The content writes the live parts as `<kf-*>` tags, which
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

4. The card images come from the keyforge-data dataset in the public bucket
   (`internal/cards`). The server reads it at start and every 5 minutes.
   `DATASET_URL` sets another pointer file.
5. The icons and the art come from keyforge-data `assets/` (its ADR 0010).
   Add a new image there, not to this repository.
6. The page frame comes from keyforge-ui and mklv-ui: the sticky header, the
   menu, the Feedback, About, Theme and Help dialogs, the themes and the 404
   page. The header has the Guide and Glossary links and the rules search.

## Routes

| Route                | Purpose                                         |
| -------------------- | ----------------------------------------------- |
| `GET /`              | The home page and the chapter list              |
| `GET /learn/{slug}`  | A guide chapter                                 |
| `GET /reference`     | The quick reference                             |
| `GET /local`         | The group finder                                |
| `POST /api/feedback` | Send feedback to Discord                        |
| `GET /static/*`      | Embedded files, mklv-ui assets and the themes   |
| `GET /favicon.svg`   | The key of the default theme (keyforge-ui)      |
| `GET /sitemap.xml`   | The home page, the chapters and the other pages |
| `GET /health`        | Liveness                                        |

The old Codex addresses on learn, such as `/glossary` and `/manage/...`,
redirect to Codex (`internal/server/codex.go`).

## Developing

```sh
mage ci:fix && mage ci:check # must print ALL GREEN
mage templ                   # after editing a .templ file
mage ui:check                # check the pages in headless Chrome
go run ./cmd/keyforge-learn  # then open http://localhost:8080
```

The link preview (1200 × 630) comes from keyforge-ui: `App.OG` gives its
versioned URL, and the old URL `/static/img/og.jpg` serves it too. Change
it in keyforge-ui with `mage previews`.

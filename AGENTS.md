# keyforge-learn

Conventions for this repository. The open work is in Notion, on the
"Projects / KeyForge" page. Record new open work there, not in a file in this
repository.

## Validation

Run `mage ci:fix && mage ci:check` before calling work done. It must print
`ALL GREEN`. The build step also fails when a `.templ` file changed without
`mage templ`.

Run `mage ui:check` before you push a change to a page, the CSS,
`learn.js` or `codex.js`. It starts the site and checks each page in
headless Chrome at a desk width and a phone width (390 px), in dark and light mode. It needs
Chrome, so it is not part of `ci:check`. Look at the screenshots in `tmp/ui`.

A local `mage ui:check` sends no request to a live site. Chrome sends each
request to a keyforge.cards host to the guard in `uicheck/liveguard.go`. The
guard answers a stub URL, such as `/api/view` of login, and blocks every
other live request. A blocked request fails the check. A signed-out page
sends no request to `/api/me` of login, and the check fails if it does. Add a
stub in `accountStubs` for a new live URL of a page.

## Package layout

| Path                    | Role                                                      |
| ----------------------- | --------------------------------------------------------- |
| `cmd/keyforge-learn`    | The Cloud Run entrypoint: load the content, serve         |
| `cmd/rulings-import`    | The import of the Archon Arcana rulings into Postgres     |
| `cmd/ruling-overwrite`  | New text for the drafts that no person edited or reviewed |
| `cmd/commentary-titles` | The rule as the glossary title of a general commentary    |
| `internal/content`      | The guide chapters, the rulebook, the glossary, reference |
| `internal/cards`        | The card dataset loader, for the card images              |
| `internal/rulings`      | The rulings: the AA import, the card match and the store  |
| `internal/server`       | The routes                                                |
| `internal/web`          | templ pages, view models and the embedded static files    |
| `db/schema.hcl`         | The Atlas schema of the rulings, which CI applies         |
| `uicheck`               | The browser checks of `mage ui:check` (its own Go module) |

## Rules

- **A ruling keeps its history.** Add a row to `ruling_revisions` for each
  change. Never update or delete a revision. The verdicts need the
  `codex-judge` role of the login service.
- **The editor role opens only the export pages.** `codex-editor` reads the
  records and opens the "Export to Archon Arcana" pages (`exportRoles`).
  It gives no verdict. Only an admin saves to Archon Arcana
  (`canSaveRulings`). An admin or `codex-editor-timing` saves a document
  export (`canSaveDoc`).
- **Codex is a second host of this service.** The root of
  `codex.keyforge.cards` is the public glossary. The rulings manager is
  under `/manage`: the overview is `/manage`, and the list of all rulings
  is `/manage/all`. `/manage/settings` has the Discord posts, and for an
  admin the Discord servers and the role members. `learn.keyforge.cards`
  serves the guide and the public chart page.
- **Keep each path on its host.** `internal/server/codex.go` sends each path
  to its host. The old addresses redirect: learn `/glossary` goes to the
  Codex root, the Codex paths from before `/manage` (`/review/x`) go under
  `/manage`, and `/rulings/...` goes to Codex. Codex `robots.txt` blocks
  only `/manage`. The Manage button of the Codex header shows only to a
  reader with a Codex role. For local work, open `codex.localhost`.
- **The Codex side navigation is the same on every manager page.**
  `codexSideNav` builds it, and each page names only its current link.
  Show each link that the reader's roles may open. Do not add a link that
  shows only on some pages.
- **The rulings manager is behind a role.** The `/manage` pages use
  `client.RequireRole` of login. It sends `no-store` and `noindex`, so use
  `renderPrivate`, not `render`. Without a database URL it answers 503.
- **A post checks the roles again.** `backToForm` asks the login service
  (`UserByID`) and keeps only the token roles that login still gives. A
  Discord role can give a Codex role and can end at any time (login ADR
  0007). A failed check goes back to the form with `error=roles`, so
  codex.js keeps the draft.
- **A verdict is on one revision.** `ruling_reviews` keeps each verdict
  with its revision number and role. The second judge approval of the
  newest revision publishes it (`JudgeApprovals`). The author can be one
  of the judges. Old revisions keep their `editor` approvals: an editor
  published them before the judges did. A "changes"
  verdict takes the ruling out of the queue until a new revision. Only a
  skip can change to another verdict.
- **A proposal comes before the draft.** Status `idea` ("Proposal") is a new
  proposal without an answer, or a published ruling that a reviewer
  brought up with a comment (change `flag`). It is not in the queue. Any
  reviewer writes its wording, which makes it a draft. A flagged ruling
  keeps its published text until an edit is published.
- **Admins turn the Discord servers on.** The bot posts its servers to
  `POST /api/bot/assessments` and gets back the servers with the
  assessments on and the waiting rulings. An admin switches a server on
  `/servers` on Codex. The bot API needs `LEARN_BOT_SECRET`, which the
  infrastructure stack makes. The answer has an ETag. The bot sends it back
  in `If-None-Match`, and an unchanged answer is a 304 with no body.
- **The store tests make their own database.** Each run starts a throwaway
  Postgres in Docker with `db/schema.hcl` applied, and removes it at the end
  (project-standards `testdb`). Docker must run. Without Docker the store
  tests skip. If `LEARN_TEST_DATABASE_URL` is set, the tests use that
  database instead and empty its rulings tables, so never point it at a
  database with data.
- **Import the rulings with `cmd/rulings-import`.** It reads the live
  Archon Arcana rulings and glossary pages. `-files` reads the rulings pages
  from `../keyforge-data/sources/rulings`, for a dry run only: an old copy
  moves the import keys back and undoes newer Archon Arcana edits. Without
  `-write` it only counts. With `-write` it writes to `LEARN_DATABASE_URL`.
  A second run adds a revision only for a changed ruling. Archon Arcana is
  the source of truth: a changed block publishes at once, also over an edit
  in the review. The import moves the import keys first, so a block that
  Archon Arcana added or removed does not shift them. A new block that looks
  like an open proposal is held back. The import prints it with the export
  page, where a reviewer imports it and closes the proposal into it.
- **Nothing seeds the database automatically.** The database and Archon
  Arcana are the seed now. `rulings-import -seed` is a manual run for an
  empty database: it makes the missing sheet drafts, rulebook rules without
  a page, rulebook errata, quick answers and the timing chart. A seed never
  changes a ruling or a document that exists (`Imported.Seed`). `rulings-import -errata` makes
  only the missing errata.
- **Make a bulk edit with `cmd/ruling-overwrite`.** It reads a JSON file of
  `rulings` (`ruling`, `base`, `question`, `answer`, `source`, `note`,
  `edited`, `replace`) and saves each as an edit of the author of
  `-author-id` and `-author-name`. It skips a ruling with a revision newer
  than `base`, and a ruling that a person edited or reviewed unless
  `edited` is true. Each edit is a new revision, or with `replace` takes the
  place of the author's own unreviewed edit. Without `-write` it only checks
  the file.
- **The import key is the record ID.** Its prefix names the source, such as
  `mrb-faq:12`, `community-commentary:85` or `mrb-glossary:Ward`
  (`rulings.KeyFAQ` and the other record prefixes). The Codex shows it.
- **Translate a record key to Archon Arcana only at the AA boundary.**
  `AAPage.Key` (such as `aa-faq`) names the page in the saved sources, the
  export address and the cache. `AAPage.Record` is the prefix of its blocks.
  `rulings.AAKey` and `rulings.FromAAKey` translate one key. A glossary
  record is on Archon Arcana only if its page source is saved (`aaLinked`):
  a rulebook rule without a page has a glossary key and no saved page.
- **A record key is a slug.** `rulings.KeySlug` makes it: lower case, a
  dash between the words, no other marks, such as
  `mrb-glossary:lasting-effects`. A glossary page key is the slug of the
  page title (`rulings.GlossaryRecord`). The `aa_pages.record_key` column
  links a saved page to its record. A rulebook entry whose anchor is the
  key of a page gets the slug of its heading (`mrb-glossary:turn-order`).
  `rulings.RecordID` still reads the keys from before the record IDs, such
  as `aa-faq:12`, for a search.
- **A file source shows its copy from the public bucket.** A source such as
  `Tentacus.jpg` or `[[:File:Tentacus.jpg]]` is an Archon Arcana file
  (`rulings.FileSource`). The Codex shows the webp copy in
  `images/art/rulings/` as a thumbnail. The export writes a bare file name
  as `[[:File:…]]` (`rulings.FileLinks`), and the import treats the two
  forms as the same. For a new file, add the copy to keyforge-data
  `assets/art/rulings`, run `mage art:publish`, and add the name to
  `sourceFiles`.
- **A source cites a Codex record by its ID.** The source builder writes
  `[[record:<id>|<text>]]` (`rulings.RecordSource`). The manager links the
  review page, the glossary links the entry, and the export and the feed
  write the Archon Arcana citation (`Store.ResolveSources`). The import
  keeps the record link when Archon Arcana has that citation.
- **Title a general commentary with `cmd/commentary-titles`.** A commentary
  whose source cites one glossary rule, and whose text is not about one of
  its cards, gets the rule as its glossary title (`rulings.entry_title`).
  The command writes a Markdown preview with the reason for each record.
  `-title KEY=TITLE` sets a title by hand.
  Without `-write` it connects read-only. The import never changes the
  title.
- **A merge as an edit keeps the question.** The text of the duplicate goes
  to the original. An empty question or answer of the duplicate keeps the
  one of the original. The question, the answer, the cards and the
  sources merge when their checkboxes are on, which they are by default.
- **A document is edited as one text on learn.** The Comprehensive Timing
  Chart (`rulings.DocTimingChart`) is Markdown in `document_revisions`, with
  the decisions in `document_decisions`. Learn is its source of truth:
  Archon Arcana gets the export of `/documents/comprehensive-timing-chart/export` on Codex.
  A judge suggests an edit. Only `codex-editor-timing`
  publishes or rejects one. An agentic revision is only for
  `codex-judge-agentic` until that role sends it to the reviewers.
  `rulings-import -seed` writes the seed (`internal/rulings/seed/`) into an
  empty document.
- **Keep agentic ruling proposals in `agentic_proposals`.** No other
  ruling query reads that table, so the list, the queue, Discord and the bot
  never see them. They show in the review queue for the `codex-judge-agentic`
  role. A promotion writes a normal proposal as the
  promoter. See [docs/agentic-reviews.md](docs/agentic-reviews.md).
- **Read Archon Arcana as raw wikitext.** A normal page sends a script to a
  bot challenge. The API is at `/w143/api.php`; the save finds a newer
  `/wNNN` path itself after a MediaWiki upgrade. See
  [docs/archon-arcana.md](docs/archon-arcana.md) for the addresses and the
  bot account.
- **Keep the FAQ of the master rulebook word for word.** A ruling with the
  authority `mbr` gets no wording change.
- **Publish the rulings for the other sites as one JSON file.** Learn writes
  it to the public bucket. See [docs/rulings-feed.md](docs/rulings-feed.md)
  for the format and the rules for readers.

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
- **The frame and the themes come from keyforge-ui and mklv-ui.** Do not
  add a header, a footer, a dialog or a theme file here. `web.Site` gets
  them from `kfui.NewSite`. Change the house themes in keyforge-ui, and the
  components in mklv-ui.
- **Use theme roles for colors.** The CSS uses roles such as
  `var(--surface)`, so each theme works in dark and light mode. Only the
  felt of the play scenes has fixed colors, as a picture.
- **Each chapter has a description.** Its third paragraph is
  `<!-- description: ... -->`, with 120 to 160 characters. A test checks the
  length.
- **The Discord webhook URL is a credential.** It never appears in a log or
  an error.

## Search engines

- **The canonical URL is `web.Origin` plus the routed path.** Use
  `web.Canonical`. Do not use the request host. A Cloud Run host must not
  leak. The canonical URL has no query, because no parameter picks the page
  content. The `og:url` has the same value. An error page has no canonical
  URL.
- **`/sitemap.xml` lists the indexed pages.** These are `/`, each guide
  chapter, `/glossary`, `/local`, `/reference`, and each document page when
  the database is on. A glossary entry is an
  anchor, not a page. The content has no dates, so the sitemap has no `lastmod`. Add a new page
  route to `sitemapURLs` in `internal/server`.
- **A chapter has BreadcrumbList JSON-LD.** `web.Breadcrumbs` writes it in
  `Page.Head`.
- **`robots.txt` comes from mklv-ui `robots`.** It adds the `Sitemap` line.
  Change the shared policy in mklv-ui, not here.

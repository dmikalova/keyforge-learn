# Archon Arcana access

Archon Arcana (AA) is a MediaWiki site that MyWikis hosts. The rulings
export reads the AA pages, and it can save them with the bot account.

## Addresses

| Use | Address |
| --- | --- |
| Page | `https://www.archonarcana.com/wiki/<Title>` |
| Raw wikitext | `https://www.archonarcana.com/wiki/<Title>?action=raw` |
| API | `https://www.archonarcana.com/w143/api.php` |
| Entry points | `https://www.archonarcana.com/wiki/Special:Version` |

- The script path is `/w143`, not the usual `/w`. `/api.php`, `/w/api.php`
  and `/wiki/api.php` do not work.
- MyWikis puts the MediaWiki version in the script path. On 2026-12-20 the
  upgrade to MediaWiki 1.43 moved the API from `/w139` to `/w143`. The old
  path then answered a PHP error page with status 200.
- No address outside the bot challenge names the script path. So the save
  finds it: if the API answers no JSON, it tries `/w144` to `/w163` and keeps
  the first path that signs in. After an upgrade, set `aaVersion` in
  `internal/server/aawiki.go` to the new version.
- `index.php?title=...` goes to the front page and loses the query. Use the
  `/wiki/<Title>` form.

## The bot challenge

MyWikis sends a script that opens a normal page to a browser challenge
(`abcp.mywikis.com/challenge.php`). A script cannot pass it.

- The raw wikitext and the API are outside the challenge. A script reads
  them with any user agent.
- A browser passes the challenge. Use a browser for the normal pages and
  for `Special:Version`.

## Read

The export page (`/export/<page>` on Codex) reads the raw wikitext of the
live page for its diff (`internal/server/aa.go`). It needs no sign-in. The
server keeps each page for 2 minutes.

## Save

Each export page has a "Save to Archon Arcana" button next to "Copy the
wikitext". It asks first, in a dialog that counts the changes and the
text on AA that is not imported.

- An admin saves the rulings pages (FAQ, FFG rulings, commentary).
- An admin or a `rulings-editor-timing-chart` user saves the
  Comprehensive Timing Chart.
- The server signs in with the bot password, reads the page again through
  the API, and saves only if the page is still the one that the reader
  saw. Else it shows the new changes. The edit also sends the time of the
  revision it read, so an edit in between is a conflict.
- The button shows only when the service has `AA_BOT_USERNAME` and
  `AA_BOT_PASSWORD` (from `infrastructure/secrets/archon-arcana.sops.json`).
- The glossary export (one page per rule) has no save button yet.

## Bot account

- The login name has the form `User@BotName`: `Dmikalova@KF_Cards`.
- The name and the password are in `infrastructure/secrets/archon-arcana.sops.json`
  (`BOT_USERNAME`, `BOT_PASSWORD`).
- The login works (2026-12-14). The groups of the account are `user` and
  `autoconfirmed`.
- On 2026-12-14 the bot password had no edit right (`canEdit: false`).
  The rights of a bot password are the grants that
  `Special:BotPasswords` gives it. Give it "Edit existing pages" and
  "Create, edit, and move pages" before a save.

## Test the bot login

Run this from the infrastructure repository. It reads the secret with sops
and your gcloud credentials. It does not print the password.

```bash
cd ~/Code/github.com/dmikalova/infrastructure && \
S=secrets/archon-arcana.sops.json && \
AA_USER=$(sops -d --extract '["BOT_USERNAME"]' "$S") && \
AA_PASS=$(sops -d --extract '["BOT_PASSWORD"]' "$S") && \
J=$(mktemp) && A='https://www.archonarcana.com/w143/api.php' && \
T=$(curl -s -c "$J" -b "$J" "$A?action=query&meta=tokens&type=login&format=json" | jq -r .query.tokens.logintoken) && \
curl -s -c "$J" -b "$J" --data-urlencode "lgname=$AA_USER" --data-urlencode "lgpassword=$AA_PASS" \
  --data-urlencode "lgtoken=$T" "$A?action=login&format=json" | jq -c '.login | {result, reason}' && \
curl -s -b "$J" "$A?action=query&meta=userinfo&uiprop=rights|groups&format=json" | \
  jq -c '.query.userinfo | {name, groups, canEdit: (.rights | index("edit") != null)}'; \
rm -f "$J"; unset AA_PASS
```

- `"result":"Success"` means that the bot password works.
- `canEdit: true` means that the account can save pages.

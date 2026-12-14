# Archon Arcana access

Archon Arcana (AA) is a MediaWiki site that MyWikis hosts. The rulings
export reads the AA pages. A later change can also write them.

## Addresses

| Use | Address |
| --- | --- |
| Page | `https://www.archonarcana.com/wiki/<Title>` |
| Raw wikitext | `https://www.archonarcana.com/wiki/<Title>?action=raw` |
| API | `https://www.archonarcana.com/w139/api.php` |
| Entry points | `https://www.archonarcana.com/wiki/Special:Version` |

- The script path is `/w139`, not the usual `/w`. `/api.php`, `/w/api.php`
  and `/wiki/api.php` do not work.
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

The export page (`/rulings/export/<page>`) reads the raw wikitext of the
live page for its diff (`internal/server/aa.go`). It needs no sign-in. The
server keeps each page for 2 minutes.

## Bot account

- The login name has the form `User@BotName`: `Dmikalova@KF_Cards`.
- The name and the password are in `infrastructure/secrets/archon-arcana.sops.json`
  (`BOT_USERNAME`, `BOT_PASSWORD`).
- The login works (2026-12-14). The groups of the account are `user` and
  `autoconfirmed`.
- The account cannot edit the rulings pages (`canEdit: false`). An AA admin
  must give the edit right before the export can save to AA.

## Test the bot login

Run this from the infrastructure repository. It reads the secret with sops
and your gcloud credentials. It does not print the password.

```bash
cd ~/Code/github.com/dmikalova/infrastructure && \
S=secrets/archon-arcana.sops.json && \
AA_USER=$(sops -d --extract '["BOT_USERNAME"]' "$S") && \
AA_PASS=$(sops -d --extract '["BOT_PASSWORD"]' "$S") && \
J=$(mktemp) && A='https://www.archonarcana.com/w139/api.php' && \
T=$(curl -s -c "$J" -b "$J" "$A?action=query&meta=tokens&type=login&format=json" | jq -r .query.tokens.logintoken) && \
curl -s -c "$J" -b "$J" --data-urlencode "lgname=$AA_USER" --data-urlencode "lgpassword=$AA_PASS" \
  --data-urlencode "lgtoken=$T" "$A?action=login&format=json" | jq -c '.login | {result, reason}' && \
curl -s -b "$J" "$A?action=query&meta=userinfo&uiprop=rights|groups&format=json" | \
  jq -c '.query.userinfo | {name, groups, canEdit: (.rights | index("edit") != null)}'; \
rm -f "$J"; unset AA_PASS
```

- `"result":"Success"` means that the bot password works.
- `canEdit: true` means that the account can save pages.

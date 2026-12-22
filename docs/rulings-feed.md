# Rulings feed

Learn publishes the published rulings as one JSON file in the public bucket.
The other keyforge.cards sites read this file. They do not call learn.

## Address

`https://storage.googleapis.com/mklv-keyforge-cards-public/rulings/latest.json`

The bucket allows GET from all origins (CORS), so a page can read the file
directly. The cache time is 5 minutes.

## When learn writes the file

Learn writes the file when the published rulings change:

- At the start of an instance.
- After a verdict or an import, which can publish or end a ruling.
- Every 10 minutes, for changes from another instance or from
  `cmd/rulings-import`.

Learn writes the file only if the rulings changed. Set `RULINGS_FEED_BUCKET`
to turn the feed on. Without it, as in local work, the feed is off.

## Which rulings it holds

The file holds each ruling that is published now, with its published
revision. A ruling with an edit or a withdrawal in the review keeps its last
published revision in the file. The published revision is the newest
revision that an Archon Arcana import wrote or that 2 judges approved.

The file does not hold:

- Drafts without 2 judge approvals.
- Withdrawn rulings, and rulings that Archon Arcana marks as archived.
- Deleted rulings, and duplicates.

## Format

```json
{
  "version": 1,
  "generated": "2026-12-14T18:00:00Z",
  "rulings": [
    {
      "id": "9fc62905-e3d6-4a47-a3ac-bd5b4ecf8e63",
      "kind": "faq",
      "authority": "mbr",
      "question": "Does Anger ready the creature?",
      "answer": "Yes.",
      "questionWiki": "Does [[Anger]] ready the creature?",
      "answerWiki": "Yes.",
      "cards": ["anger"],
      "date": "2019-01-19",
      "source": "Rulebook",
      "mentions": [{ "id": "anger", "title": "Anger" }]
    }
  ]
}
```

| Field | Meaning |
| --- | --- |
| `version` | The format version. A change that breaks a reader gets a new version. |
| `kind` | `faq` (the FAQ of the master rulebook), `ruling` (an official FFG ruling) or `commentary` (community commentary). |
| `authority` | `mbr`, `gg`, `ffg` or `community`. |
| `question`, `answer` | Plain text. `question` is empty for commentary. |
| `questionWiki`, `answerWiki` | The Archon Arcana wikitext, with `[[links]]` and `{{templates}}`. |
| `cards` | The card IDs of the keyforge-data dataset. The list can be empty. |
| `date` | The day as `YYYY-MM-DD`, or the date text of the source when it is not a day. |
| `source` | The source of the ruling, such as an email or a rulebook. |
| `mentions` | The cards that `question` or `answer` names: the card ID and the title as the plain text has it. Not set when the text names no card. |

## Rules for readers

- Check `version`. Ignore a file with a version that you do not know.
- Ignore fields that you do not know. A new field does not change the version.
- Find the rulings of a card by its ID in `cards`.
- Link a card name in the text with `mentions`. A title can be part of a longer title, so match the longest title first.
- Keep the last good file if a read fails.

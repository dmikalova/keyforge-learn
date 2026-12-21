# Agentic reviews

An agentic review is a set of ruling proposals that an agent writes. Only
the `codex-judge-agentic` role sees them, in the proposal queue of Codex
(`https://codex.keyforge.cards/manage/queue#agentic`).
That role promotes each proposal to the reviewers or discards it.

## Steps

1. Agree on the type of review with the agent, for example "check the
   wording of each glossary rule against the rulebook".
2. The agent writes a review file in the format below.
3. Check the file:

   ```sh
   cd ~/Code/github.com/dmikalova/keyforge-learn && go run ./cmd/agentic-import -file review.json
   ```

4. Import the file into the production database:

   ```sh
   cd ~/Code/github.com/dmikalova/keyforge-learn && LEARN_DATABASE_URL=postgres://... go run ./cmd/agentic-import -file review.json -write
   ```

5. Open the proposal queue on Codex. Promote or discard each proposal.

A promotion needs the judge or the editor role too. The promotion writes the
proposal as a normal proposal of the promoter. The note starts with
"Agentic proposal (batch):".

## File format

```json
{
  "batch": "rulebook v18.5",
  "proposals": [
    {
      "change": "wording",
      "ruling": "mbr:Archon Power",
      "answer": "New wikitext.",
      "note": "The reason for the reviewers."
    },
    {
      "change": "new",
      "kind": "rule",
      "question": "Armor",
      "answer": "Wikitext.",
      "note": "The reason."
    },
    { "change": "flag", "ruling": "aa-faq:12", "note": "The reason." }
  ]
}
```

| Field | Use |
| --- | --- |
| `batch` | The name of the review. The page groups the proposals by it. |
| `change` | `new` (a new ruling), `wording` (new text) or `flag` (a review request with a note). |
| `ruling` | For `wording` and `flag`: the ruling ID, the import key (such as `aa-faq:12`), or `mbr:` and the rulebook heading. |
| `base` | The revision that the agent read. Leave it out for the newest. A newer revision makes the proposal stale. |
| `kind` | For `new`: `faq`, `ruling`, `commentary`, `rule`, `timing` or `quick`. |
| `question`, `answer` | Wikitext. For a `wording`, an empty field keeps the old text. For a rule, the question is the name of the rule. |
| `note` | Required. The reason for the proposal. |
| `cards` | For `new`: dataset card IDs. |

The import refuses the whole file if one proposal has a problem, such as an
unknown field or a ruling that it cannot find.

## Rulebook ingest

`cmd/rulebook-ingest` checks a rulebook Markdown for PDF conversion errors:

- a stray line of one or two characters
- a paragraph that ends mid-sentence, with an extra blank line before the rest
- an Archon Arcana glossary page without a rulebook heading, which often
  means that its text is merged into the entry before it

Check the embedded `rulebook.md`:

```sh
cd ~/Code/github.com/dmikalova/keyforge-learn && go run ./cmd/rulebook-ingest
```

For a new rulebook, convert the PDF to Markdown in the form of
`internal/content/rulebook.md`. Then compare its glossary with
`rulebook.md` and write the review file:

```sh
cd ~/Code/github.com/dmikalova/keyforge-learn && go run ./cmd/rulebook-ingest -new v18.5.md -batch "rulebook v18.5" -out review.json
```

The file has a `wording` proposal for each changed rule, a `new` proposal
for each new rule, and a `flag` for each rule that is gone. Fix the
conversion errors before the comparison.

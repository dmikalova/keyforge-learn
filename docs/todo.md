# Todo

The open work for learn.keyforge.cards. The done work is in the git history.

## Before the share-out

- Do a full review of the guide and the glossary, on phone and desk, in dark
  and light mode.
- Answer the review questions below.
- Add a `uicheck` module with chromedp, as in keyforge-gallery, to check the
  phone layout below 500 px.

## Questions for review

- Is the guide the right length? It has 7 chapters, about 10 minutes.
- Should the guide teach with a sample turn (two starter decks, turn by
  turn)?
- Should the glossary show the Card FAQ by default, or only on a search?
- Should a search also look up cards in the card gallery?

## Site

- Write plain-language summaries for the most common glossary entries, above
  the rulebook text.
- Highlight the matched words in the entry bodies, not only the titles.
- Add a printable one-page cheat sheet.

## Shared UI

- Move to the shared header from keyforge-ui, with the Guide and Glossary
  links and the rules search. Remove the footer. The Master Rulebook credit
  moves to the About dialog.
- Use the mklv-ui packages in place of the local copies: `static`, `robots`,
  `feedback`, and `icons`. Use the shared 404 page.
- Make the pages look right in light mode.
- Make the link preview image with the shared preview generator.

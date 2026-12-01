# Todo

The open work for learn.keyforge.cards. The done work is in the git history.

## Questions for review

- Is the guide the right length? It has 7 chapters, about 10 minutes.
- Should the guide teach with a sample turn (two starter decks, turn by
  turn)?
- Should the glossary show the Card FAQ by default, or only on a search?
- Should a search also look up cards in the card gallery?

## Site

- Replace the text diagram of the play area with a drawing.
- Write plain-language summaries for the most common glossary entries, above
  the rulebook text.
- Highlight the matched words in the entry bodies, not only the titles.
- Add a `uicheck` module with chromedp, as in keyforge-gallery, to check the
  phone layout below 500 px.
- Add a printable one-page cheat sheet.
- Use the shared keyforge-data images on the other keyforge.cards sites:
  the gallery's own `power.svg` and `armor.svg`, and bingo's house images.
- Turn on CORS for the public bucket, so the sites can draw icons as CSS masks
  without the `/icons/` proxies of the gallery and the deck gallery.

# Positions

How positions are stored and translated between formats.

## Intent

- A position is stored in one format-neutral form: a section and a text offset for EPUB-like files, a page for PDFs. The raw Kobo bookmark is kept beside it.
- The server translates between forms, against the files themselves, since a converted KEPUB's text differs slightly from its EPUB. Clients send and store only their own form, so an offline write is translated when it replays.
- A paper page maps to the neutral form, so the Kobo and the web follow it through the existing translation.
- Translation is lazy and cached; a request waits briefly, and a write past that is stored and completed in the background.

## Not

- CFI: EPUB-only and tied to one file's DOM.
- Client-side translation: every client would need both files.
- The paper page as a third stored form: every translator would need it.

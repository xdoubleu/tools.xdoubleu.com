# Reading position

How a book's place follows the reader across devices.

## Intent

- A book is read on a Kobo, in the web reader (EPUB or PDF) and on paper. Opening it anywhere resumes where it was last read.
- The most recently read position wins, even if it is earlier in the book, so rereading a chapter syncs. A device that syncs late never overwrites newer reading done elsewhere.
- A Kobo opening or re-downloading a book never lowers progress.
- Opening a book never saves a position by itself; only reading does. Reading offline syncs later.
- A paper copy's page maps to the EPUB through its print page markers, or by interpolating between the text start, anchors the reader picks and the last page. Entering a page moves the digital position, and digital reading updates the page with the first sentence there.

## Constraints

- The edition's page count is the reader's, not the catalogue's.

## Not

- The furthest position wins: rereading would never sync.
- Server receive time wins: a late sync would overwrite newer reading.
- OCR of a photographed page: not needed for page-level sync.

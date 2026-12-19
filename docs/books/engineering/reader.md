# Web reader

How books render on the web.

## Intent

- EPUBs render with Readium's navigator, fed a manifest the api builds from the book; the browser never unzips a file. PDFs use a thin in-house pager on pdf.js.
- KEPUBs exist only for the Kobo; the web opens the original.

## Not

- foliate-js: unstable on mobile, with blank pages and crashes and no upstream fix.
- Unzipping the EPUB in the browser: no OPF parser, and signed file URLs expire.

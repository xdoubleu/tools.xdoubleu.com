# apps/books/

- Any byte change to a KEPUB pipeline file (listed in `converter_version_check_test.go`), comments included, needs `currentKEPUBConverterVersion` bumped, which re-converts every book.
- Kobo firmware behaviour can't be verified server-side: say so in the PR; the owner's retest is acceptance.

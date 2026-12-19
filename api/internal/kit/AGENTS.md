# internal/kit/ — generic libraries

Code any service could reuse: no knowledge of apps, users or the platform.

- Never import `internal/platform/` or `apps/`.
- Every fetch of a user-supplied URL goes through `safedial` (or `webfetch`, which uses it), never a bare `http.Client`.
- `testhelper` sets up tests (DB, config, mux); prefer it over ad-hoc setup.

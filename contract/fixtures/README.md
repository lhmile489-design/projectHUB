# Contract fixtures

Request/response samples shared by the Go tests (`internal/app/fixtures_test.go`)
and the frontend tests (`src/api/fixtures.test.ts`).

## Format

```json
{
  "name": "health-ok",
  "request": {
    "method": "GET",
    "path": "/api/health",
    "headers": { "Origin": "http://example.com" },
    "body": null
  },
  "response": {
    "status": 200,
    "body": { "status": "ok" }
  },
  "ignore": ["version", "error.traceId"]
}
```

- `headers` and `body` are optional.
- `given` seeds the temporary file database before the request: `empty` (default),
  `initialized`, `admin-session`, `admin-locked`, `admin-disabled`,
  `admin-and-member`, `admin-and-member-disabled`, `admin-project`, `member-session`,
  `member-must-change`, `m4-sample` (fixed overview dataset).
- `now` (optional RFC3339) pins the API and seeding clock so date-derived
  responses are deterministic, e.g. `"2026-12-04T09:00:00+08:00"`.
- `ignore` lists dot-separated response fields that only need to exist; their
  values are not compared. Array element paths such as `items.0.createdAt` are
  supported, and `*` matches every array element (e.g. `items.*.updatedAt`).
  `headers.set-cookie.token` ignores only the cookie token value.
- `$TEST_PASSWORD` in a request body is replaced by the fixture test password;
  do not put real credentials in fixtures.
- Go uses a temp file database, runs migrations and compares status, selected
  headers and the response body after removing ignored paths.
- Vitest reads the same files from `contract/fixtures/*.json`; every fixture
  must have a runtime validator in `src/api/fixtures.test.ts`, or the test fails.

## Current fixtures

- `health-ok.json` — SYS-01 success.
- `unknown-api-404.json` — authenticated unmatched `/api/*` JSON 404.
- `origin-rejected-403.json` — cross-origin POST rejected with 403.
- `setup-201.json`, `setup-replay-200.json`, `setup-409.json` — F01 setup.
- `bootstrap-uninitialized.json`, `bootstrap-guest.json`, `bootstrap-admin.json` — SYS-02.
- `login-200.json`, `login-failed-401.json`, `login-locked-403.json`,
  `login-disabled-403.json` — AUTH-01.
- `session-invalid-401.json` — missing session on a protected route.
- `logout-204.json` — AUTH-02 success and cookie clearing.
- `me-display-200.json`, `me-display-409.json` — AUTH-04 display-name update and version conflict.
- `me-password-400.json`, `me-password-204.json` — AUTH-03 wrong-current validation and success.
- `users-list-200.json`, `user-create-201.json`, `user-create-409.json`,
  `user-update-200.json`, `user-update-409.json`, `user-disable-200.json`,
  `user-reset-204.json`, `directory-200.json` — USR-01–USR-06.
- `groups-list-200.json`, `group-create-201.json`, `group-create-409.json`,
  `group-rename-200.json`, `group-rename-409.json`, `group-order-200.json`,
  `group-delete-204.json`, `group-delete-409.json` — GRP-01–GRP-05.
- `projects-list-200.json` — PRJ-01 project summary with risk.
- `project-detail-200.json`, `project-update-200.json`, `project-create-409.json` — PRJ-03/PRJ-04/PRJ-05.
- `project-members-200.json`, `project-trash-204.json` — PRJ-07/PRJ-08.
- `task-create-201.json` — TSK-01.
- `log-create-201.json` — LOG-02.
- `overview-200.json` — VIEW-01 overview over the `m4-sample` dataset.
- `projects-search-200.json`, `projects-search-400.json` — PRJ-02 keyword search success and empty-query validation.
- `projects-list-m4-sample-200.json` — PRJ-01 over the same `m4-sample` dataset (AC17 cross-check).

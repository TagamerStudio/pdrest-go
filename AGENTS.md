# AGENTS.md — pdrest-go

Typed Go client for the PalDefender REST API.

## Conventions

- **Language:** Go 1.26+
- **Module:** `github.com/TagamerStudio/pdrest-go` (package `pdrest`)
- **Library only:** no CLI, no config loading, no env vars. Constructors take
  everything explicitly (URL, credentials, options). Environment reads are the
  caller's responsibility.
- **Single package:** all helpers are unexported and live with the client
  code — keep the module standalone with no external dependencies.
- PalDefender REST status enrichment is deferred: keep `APIError`
  structured (StatusCode/Method/Path/ResponseBody); consumers sanitize.
- **Typed inputs:** grant methods accept concrete types (`GiveItem`,
  `GivePal`, `GivePalEgg`, `GiveProgressionRequest`); keep request models
  typed instead of reintroducing `any`-based input normalization.
- **64-bit target:** counts are stored as `int`; the coverage gate in
  `make check` runs on the native architecture.

## Engineering Principle

Always choose the simplest solution that fully satisfies the requirement. Keep
the implementation and its operational behavior proportional to the problem;
do not add abstractions, dependencies, compatibility layers, retries or
configuration without a concrete need. When two solutions meet the same
requirements, use the simpler one and fix root causes instead of masking them
with compensating complexity.

## Coding conventions

- Development entirely in English; no code comments unless necessary.
- Prefer `errors.New` over `fmt.Errorf` for static strings; use `%w` when wrapping.
- All public functions/types need Go doc comments.
- Tests: standard `testing` package, table-driven, `*_test.go` alongside source.
- Run `make check` before opening or updating a pull request.

## Commits and Pull Requests

- Use Conventional Commits (`feat:`, `fix:`, `refactor:`, `chore:`, `docs:`,
  `test:`, `ci:`).
- Make one commit per logical change while implementing it, not a single batch
  at the end of the task.
- Include directly affected tests and documentation in the same commit as the
  behavior they describe. Keep unrelated changes out of that commit.
- Avoid temporary commits such as `wip`, `debug` or `fix tests`.
- Run the directly relevant checks before each commit and `make check` before
  opening or updating the pull request.
- Work on a feature branch and merge through a pull request after the required
  checks pass; do not push implementation commits directly to `main`.

## Secret leaks and rotation reminders

- Treat every exposed credential or secret (Gitleaks findings, committed `.env`
  or token files, CI logs, pasted keys, screenshots or third-party alerts) as
  compromised immediately. Alert the user that the credential must be rotated;
  removing it from code or history alone does not revoke it.
- Record every finding in [`docs/security-rotations.md`](docs/security-rotations.md)
  with an ID, credential description/context, detection source and location,
  detection date and status `pending`. Never write the actual secret value in
  the register, commits, logs or messages.
- Read `docs/security-rotations.md` before responding to **every user prompt**.
  If any entry is still `pending`, include a short reminder asking the user to
  rotate that credential, even when working on unrelated tasks. When there are
  no pending entries, do not mention the register or report that it is empty.
- Only change an entry to `rotated` after the user explicitly confirms in the
  conversation that the credential was rotated. Record the confirmation date
  and keep the historical row; never infer rotation from code changes or delete
  past entries.

## Dependency upgrades

- Treat major upgrades of Go, `golangci-lint` or GitHub Actions as dedicated
  changes. Review release notes and transitive changes before merging; a green
  CI is necessary but not sufficient.
- Keep pinned versions in sync across `Makefile`, CI workflows, the release
  workflow and `README.md`.
- When a major upgrade requires a coordinated migration, document the hold in
  Dependabot configuration and remove it when the migration is scheduled.
- Do not add runtime dependencies without a concrete need.

## Versioning

Published with semver tags (currently `v0.3.0`). Breaking changes bump the
minor version while on `v0.x`.

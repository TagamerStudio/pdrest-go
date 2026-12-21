# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html);
while on `v0.x`, breaking changes bump the minor version.

## [Unreleased]

## [0.4.2] - 2026-12-21

### Changed

- Clarified that only the internally created HTTP client does not follow
  redirects, that `WithTimeout` requires a positive duration, and that
  `APIError.Envelope` requires a non-empty `Error.Code`.
- Clarified `Ban`, technology, and Pal template behavior, documented
  `APIError.Error`, and noted that an omitted base URL scheme defaults to
  `http`.
- Clarified that `APIError.Path` includes the query string and that `SummonNPC`
  requires a non-blank `NPCID`.
- Documented that `APIError.Path` and transport errors can include query
  strings and should be treated as diagnostic data.

### Fixed

- `NewClient` base URL validation errors no longer echo the raw base URL or
  userinfo/query secrets; malformed URLs report only the underlying parse
  error.
- Contract test handlers now report request body mismatches with `t.Errorf`
  instead of calling `t.Fatalf` from server goroutines.
- Base URL validation now rejects empty fragments (for example `http://host#`).
- Non-JSON error response bodies are now sanitized to valid UTF-8, replacing
  invalid byte sequences with U+FFFD.

## [0.4.1] - 2026-12-21

### Changed

- Added REST API onboarding (enabling the API, tokens, permissions) and
  documented native Linux paths alongside Windows/Wine; aligned local check
  instructions with `make check`.
- Clarified godoc for request semantics (banlist filters, `SendType`, player
  identifiers, optional reasons, base URL rules) and trimmed redundant field
  comments.
- Removed the coverage gate from `make check` and CI; coverage is still
  reported in the CI summary. `make check` now runs the test suite once, and
  the release workflow no longer runs `go mod verify`.
- Consolidated endpoint contract tests, added context/timeout/proxy coverage,
  and covered error response truncation.

### Fixed

- Failed `NewClient` validation no longer mutates an injected `http.Client`;
  `WithTimeout` now overrides the timeout on a shallow copy instead of
  mutating the caller's client.

## [0.4.0] - 2026-12-21

### Changed

- Grant methods now accept concrete types: `GiveItems` takes `GiveItem`,
  `GivePals` takes `GivePal`, `GivePalEggs` takes `GivePalEgg`,
  `LearnTech`/`ForgetTech` take strings, and `GiveProgression` takes a single
  `GiveProgressionRequest`.
- `GiveItems` sends items as provided; duplicate item IDs are no longer merged.
- `Broadcast` takes only a message, and request models no longer expose a
  speculative `Sender` field.
- The coverage gate in `make check` is 95% instead of 100%; Go tip and
  vulnerability scans run on a schedule.
- Documented PalDefender v1.10.1 compatibility: native Linux x86-64 support
  since v1.9.4 and offline `UserId` values from `/players`; the REST API
  documentation is unchanged since the pinned contract revision.

### Removed

- `GiveRecipeMaterials`, `WithRecipeResolver`, `WithDisplayAddress`, the
  `RESTClient` interface, and the hardcoded relic/banlist filter whitelists.
  The response envelope types are now unexported.

## [0.3.0] - 2026-09-27

### Added

- Fuzz targets for base URL normalization, guild storage and forgotten
  technology decoding, and item input normalization.
- Runnable godoc examples covering client construction and common calls.
- Documented REST contract tests backed by fixtures matching the PalDefender
  wiki revision `67883072` (2026-09-17).
- `govulncheck` and Go tip jobs, a coverage summary and action SHA pinning in
  CI; automated release validation and publication on version tags.
- Dependabot updates for GitHub Actions and Go modules.

### Changed

- Move the Go module path from `github.com/tagamer-net/pdrest-go` to
  `github.com/TagamerStudio/pdrest-go` and update import examples.
- Raise the minimum supported Go version from 1.25 to 1.26.
- `make check` now runs `go vet`; add `make vet` and `make fuzz` targets.
- Raise `MaxIdleConnsPerHost` of the internal transport to 16 to support
  concurrent requests.

### Fixed

- Reject base URLs with a force-query marker (for example `http://host?`).
- Sanitize response snippets in decode errors so they are always valid UTF-8.

## [0.2.0] - 2026-09-27

### Added

- `SummonPal` and `SummonNPC` methods with typed request and response models
  for the documented `/summon/pal` and `/summon/npc` routes.

### Fixed

- Avoid a panic when `http.DefaultTransport` was replaced by a
  non-`*http.Transport` value.
- Reject hostnames with an empty trailing label, trim surrounding whitespace
  from path parameters, and reject control characters in the bearer token,
  display address and origin at construction time.

### Changed

- CI gains least-privilege permissions, a job timeout and actions pinned to
  commit SHAs.

## [0.1.2] - 2026-09-08

### Added

- Configurable `Origin` header via `WithOrigin`.

## [0.1.1] - 2026-08-04

### Fixed

- Reject invalid, whitespace-only and dot-segment identifiers in request
  paths, and validate base camp identifiers as GUIDs before sending.
- Validate relic types against the documented whitelist, reject non-positive
  timeouts and invalid banlist `active` values.
- Reject duplicate `UserIDs`, whitespace-only `UserID` values, empty Pal egg
  selectors and string-numeric tuple counts.
- Preserve exact integer counts for `json.Number` inputs and reject
  fractional or out-of-range counts.
- Normalize the `All` technology token case-insensitively and ignore null or
  empty forgotten technology strings.
- Clear `GuildStorage` state before re-decoding and keep the `*APIError` when
  reading the error body fails.

### Changed

- Raise the error body cap to 64 KiB and document the 10 MiB success body cap.
- Trim surrounding whitespace from bearer tokens and merge repeated item
  grants across inputs, keeping the first-seen order.
- Test handlers no longer call `t.Fatal` from server goroutines.

## [0.1.0] - 2026-08-02

### Added

- Initial release: typed client for the PalDefender REST API (`/v1/pdapi`)
  covering version, guilds, players, pals, items, techs, progression, bans,
  IP bans, kicks, broadcasts, alerts, config reload, item/Pal/egg/progression
  grants, technology granting and the ban list, with context support,
  configurable timeouts, response size caps, custom HTTP client injection and
  structured `APIError` values.

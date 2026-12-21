# Tagamer PalDefender REST Client (Go)

[![CI](https://github.com/TagamerStudio/pdrest-go/actions/workflows/ci.yml/badge.svg)](https://github.com/TagamerStudio/pdrest-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/TagamerStudio/pdrest-go.svg)](https://pkg.go.dev/github.com/TagamerStudio/pdrest-go)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go)](https://go.dev)
[![License: BSD 3-Clause](https://img.shields.io/badge/License-BSD%203--Clause-blue.svg)](LICENSE)

Typed Go client for the
[PalDefender](https://ultimeit.github.io/PalDefender/) REST API
(`/v1/pdapi`): version, guilds, players, pals, items, techs, progression,
bans and IP bans, kicks, broadcasts, alerts, player messages, item/pal grants,
Pal/NPC summons, base camp deletion and configuration reloads.

PalDefender is a server-side validation plugin for Palworld dedicated
servers on Windows and, since v1.9.4, Linux x86-64 (the Windows server build
remains usable through Wine/Proton). It detects and blocks cheats, exploits,
and crashes.

The deprecated `POST /v1/pdapi/give` endpoint is intentionally not supported;
use the split reward endpoints (`GiveItems`, `GivePals`, `GivePalTemplates`,
`GivePalEggs`, `GiveProgression`) instead.

## Install

```bash
go get github.com/TagamerStudio/pdrest-go
```

## Server setup

Enable the REST API by setting `"Enabled": true` in
`Win64/PalDefender/RESTAPI/RESTConfig.json` (Windows, including Wine/Proton)
or `Pal/Binaries/Linux/PalDefender/RESTAPI/RESTConfig.json` (native Linux),
then restart the server. The API listens on port `17993` by default.

Token files live under `RESTAPI/Tokens/` in the same PalDefender directory
(`Win64/PalDefender/RESTAPI/Tokens/` on Windows or
`Pal/Binaries/Linux/PalDefender/RESTAPI/Tokens/` on native Linux), one per
person or service. Each token grants permissions such as `REST.*` or a
narrower permission like `REST.Players.Read`; a valid token without the
required permission receives `403` with code `MISSING_PERMISSION`. See
[Authentication & Setup](https://ultimeit.github.io/PalDefender/RESTAPI/authentication/)
and the [Endpoints](https://ultimeit.github.io/PalDefender/RESTAPI/Endpoints/)
documentation for details.

## Usage

```go
import "context"

client, err := pdrest.NewClient("http://127.0.0.1:17993", "bearer-token")
if err != nil {
    // handle error
}
defer client.Close()

players, err := client.GetPlayers(context.Background())
if err != nil {
    // handle error
}

_, err = client.Alert(context.Background(), "Server restart in 5 minutes")
```

All request methods accept a `context.Context` for cancellation and timeouts.

The base URL scheme defaults to `http` when omitted; use `https://` for TLS.
The port is optional: `http` defaults to `17993` (PalDefender's default) and
`https` to `443`. Hosts must be IP addresses or RFC 1123 DNS hostnames.

### Options

| Option              | Description                                                        |
|---------------------|--------------------------------------------------------------------|
| `WithTimeout(d)`    | HTTP client timeout (default: 30s; must be positive)                |
| `WithOrigin(o)`     | HTTP `Origin` header sent with requests                             |
| `WithHTTPClient(c)` | Inject a custom `http.Client` (`Timeout` is preserved unless `WithTimeout` is set; `Close` becomes a no-op) |

The internally created HTTP client never follows redirects (3xx responses
surface as `*APIError`) and ignores environment proxies (`HTTP_PROXY` /
`HTTPS_PROXY`); a client injected via `WithHTTPClient` keeps its own redirect
and proxy policy. A zero `Timeout` on an injected client disables the default
request timeout unless `WithTimeout` is also set. `WithTimeout` applies the
timeout to a shallow copy, leaving the injected client unchanged.

## Response models

Response models are fully typed against the official REST API documentation.
Two payloads need special attention:

- `ForgetTechResponse.Forgotten` is a `ForgottenTechs` union: the API returns
  a single technology ID, an array of technology IDs, or the string `"All"`
  (exposed via the `All` flag).
- `GuildStorage.Slots` keeps dynamic numeric slot keys as a
  `map[string]GuildSlot`.

`GetPlayers` returns both online and offline players; since PalDefender
v1.10.1, `PlayerInfo.UserId` is populated for offline players as well.

Guild camp pals expose `GuildCampPal.PhysicalHealth`, whose JSON key follows
the official documentation spelling `phisical_health`.

Grant methods accept concrete types and send payloads as provided. With
`ctx` and `playerID` already defined:

```go
_, err = client.GiveItems(ctx, playerID,
    pdrest.GiveItem{ItemID: "Money", Count: 500},
    pdrest.GiveItem{ItemID: "Wood", Count: 100},
)
_, err = client.GivePals(ctx, playerID, pdrest.GivePal{PalID: "Foxparks", Level: 12})
_, err = client.GivePalEggs(ctx, playerID, pdrest.GivePalEgg{
    EggID: "PalEgg_Fire_01", PalID: "Foxparks", Level: 12,
})
_, err = client.GiveProgression(ctx, playerID, pdrest.GiveProgressionRequest{EXP: 1000})
```

`GivePalEgg` requires exactly one of `PalID` or `PalTemplate`.
`GivePalTemplates` accepts one or more template names from `Pals/Templates/`.
`LearnTech` and `ForgetTech` accept one or more technology IDs; the `"All"`
technology token is only valid when passed alone.

`SummonPal` and `SummonNPC` spawn entities at fixed map coordinates. For
`SummonPal` exactly one of `PalID` or `PalTemplate` must be provided;
`SummonNPC` requires a non-blank `NPCID`. Coordinates are always sent, and zero
is a valid coordinate value. The
spawned entity details are returned in `Summoned`. On the response, the
damage meter field follows the official documentation spelling
(`DamageMeter`), while the request field is `DisableDamageMeter`.

## Errors

HTTP errors are returned as `*APIError` with `StatusCode`, `Method`, `Path`
(including any query string) and `ResponseBody`. When a JSON error envelope
with a non-empty `Error.Code` (`{"Error": {"Code": "...", "Message": "...",
"Details": {}}}`) is received, it is additionally exposed through the typed
`Envelope *ErrorEnvelope` field; other bodies leave it nil and remain
available via `ResponseBody`. Non-JSON error bodies are sanitized to valid
UTF-8, replacing invalid byte sequences with U+FFFD. Error bodies are capped
at 64 KiB, so bodies larger than 64 KiB are truncated and `Envelope` can be
nil even when the body follows the envelope shape. Successful response bodies
are capped at 10 MiB; larger responses fail with an error and the limit is not
configurable. The internally created HTTP client does not follow redirects,
so 3xx responses surface as `*APIError`.

## Platform support

The client targets 64-bit platforms. PalDefender supports Windows x64 and,
since v1.9.4, native Linux x86-64; the Windows build also runs under
Wine/Proton. ARM64 Linux servers are not supported by PalDefender. Counts are
stored as `int` on the 64-bit platforms targeted by the client.

## Development

```bash
make check
# or, without Make:
go vet ./...
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run --config .golangci.yml --timeout 5m ./...
go test -count=1 -race -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```

`contract_test.go` verifies the documented request and response shapes using
representative fixtures under `testdata/contract/2026-09-17/`, based on the
PalDefender wiki revision `67883072` (2026-09-17). The REST API documentation
has not changed since that revision through PalDefender v1.10.1 (`1edfd9c`,
2026-12-16), so the fixtures remain current. The fuzz targets in `fuzz_test.go`
cover base URL normalization and the two custom response decoders; run one
with `make fuzz FUZZ_TARGET=FuzzNormalizeBaseURL`.

Project principle: use the simplest solution that fully satisfies the
requirement. Prefer fixing root causes over adding compensating complexity.

## License

BSD 3-Clause — see [LICENSE](LICENSE).

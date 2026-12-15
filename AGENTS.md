# sakumock

## Service Conventions

The repository is a single Go module (`github.com/sacloud/sakumock`); each service is a package under its own subdirectory, and shared building blocks live in `core/`. Services must not import each other; shared code goes through `core`. All services are also aggregated into a single `sakumock` binary (`cmd/sakumock`) exposing each as a subcommand with the same flags as the standalone `sakumock-<service>` binary; only the unified binary is released (GoReleaser), per-service binaries stay `go install`-able.

### Required public API

The contract is type-enforced: `server.go` asserts `var _ core.ServiceConfig = Config{}` and `var _ core.Server = (*Server)(nil)`, so a drifting service fails to build.

- `Config` — kong-tagged struct satisfying `core.ServiceConfig`: `Name()` (short name = subcommand, e.g. `"apprun-dedicated"`), `ListenAddr()` (= `Config.Addr`), `ClientEnv() []core.EnvVar` (the `SAKURA_ENDPOINTS_*` override(s) a client sets to reach this mock — the single source for the env var name, used by startup logs, `sakumock env`, and service link), `Doc()` (= `Doc`), `NewServer(opts core.ServerOptions)` (applies the shared opts, adapts `NewHandler`). Add a field to `core.ServerOptions` to inject a dependency into every service without changing the interface.
- `Command` — embeds `Config`, adds `Routes bool` / `Docs bool` and `Run(ctx) error`; shared by the standalone and unified binaries. `--routes` prints the route table, `--docs` the embedded README, then exit.
- `Doc string` — `README.md` embedded in `doc.go`.
- `NewHandler(cfg Config) (*Server, error)` — handler without listener (return `nil` error when construction cannot fail; keep the signature uniform).
- `NewTestServer(cfg Config) *Server` — starts an `httptest.Server` (panics on error).
- `*Server` satisfies `core.Server`: `http.Handler` + `Routes() []core.Route` + `TestURL()` (`""` when built by `NewHandler`, never panics) + `Close()`.

### File structure

- `store.go` (Store interface, domain types), `store_memory.go`, `new_store.go` (factory)
- `handler.go` — HTTP handlers and JSON types
- `route.go` — `routeTable()` is the single source of truth driving both `buildMux()` and `Routes()`
- `validate_gen.go` + `generate.go` — generated validation tables and their `//go:generate` directive; `validate_overrides.go` for declared spec gaps
- `server.go` — Config, Server, NewHandler, NewTestServer
- `cli.go` — `Command`; `Run` sets up logging/tracing, prints routes/docs, or serves via `core.Serve`, and holds the startup log lines
- `doc.go` — `//go:embed README.md`
- `cmd/sakumock-<service>/` — thin standalone entrypoint (`core.NotifyContext` for signals)
- Makefile, README.md, `openapi/`

There is no per-service version: everything reports `sakumock.Version` from the root `version.go`, kept in sync with the git tag by tagpr.

### Mock-only endpoints (`/_sakumock/`)

Endpoints that do not exist in the real API (inspect state, reset, inject an event, force a fire) follow one convention:

- Path under the reserved `/_sakumock/` prefix; `/_sakumock/<noun>` for state, a verb sub-path for an action (`/_sakumock/alerts/{id}/fire`).
- Route `Kind` is `"inspection"` (real API routes are `"api"`), even for endpoints that drive behavior — do not introduce another kind. `core.PrintRoutes` lists them under `Inspection:`.
- They consume no rate-limit tokens, are never fault-injected, and are never delayed by `--latency`.
- Every `routeTable()` ends with `core.InspectionRoutes(s.respValidator)`: `GET /_sakumock/health` plus the spec-violation routes. The shared `sakumock all` listener also serves `/_sakumock/health` at its root (`core.NewMountHandler`); `sakumock healthcheck` probes it for shell-less container health checks.

### Unified binary & release

- `cmd/sakumock/all.go` defines `serviceConfigs` (every `Config` embedded with a kong `prefix:`, e.g. `--kms-latency`) and `configs()`. `all`, `env`, and `docs` all iterate it through `core.ServiceConfig`, so **registering a new service there is the only change needed** for those commands. `--config PATH` (`config.go`) is a kong resolver splitting each flag on its first `-` into a per-service group, so it needs no change either; CLI flags override the file.
- `sakumock env` prints the client dotenv without starting a server (`--host` rewrites the endpoint host, `--output` writes a file because the image is shell-less). `--profile-dir` moves the endpoints and credentials into an SDK profile (`core.WriteClientProfile`, derived from the same `ClientEnv()` vars), leaving `SAKURA_PROFILE`/`SAKURA_PROFILE_DIR` in the dotenv. `sakumock all --profile-dir` writes that same profile at startup (`serviceConfigs.clientEnv` is shared by both commands, so they cannot drift).
- Release: tagpr maintains the release PR (bare `vX.Y.Z` tags, `version.go`); on merge, `release.yml` tags, creates a draft release, and GoReleaser attaches the binary and the multi-arch images (`ghcr.io/sacloud/sakumock:<version>` and `-dataplane`). The rationale (draft release, same-run GoReleaser, stable `dockers` blocks, COPY-only Dockerfiles) is commented in `.goreleaser.yaml`, `release.yml`, and the Dockerfiles.
- **A new service with a data plane (`--enable-data-plane`) must be enabled in `Dockerfile.dataplane`** (`<SERVICE>_ENABLE_DATA_PLANE=true`, `<SERVICE>_DATA_PLANE_ADDR=0.0.0.0:<port>`, `EXPOSE`), bundling any external binary as versitygw/docker are.
- Library consumers depend on `github.com/sacloud/sakumock` itself; the historical per-service module tags (`kms/v0.1.0`) predate the consolidation.

### Embedded documentation

- The binaries embed the Markdown files as they are (each service its `README.md`; the root package `README.md`, `CHANGELOG.md`, `examples/compose.yaml`, `test/terraform/*`) — the files stay the single source, nothing is generated. `sakumock docs` (`cmd/sakumock/docs.go`) derives its service topics from `serviceConfigs`, its terraform sections and provider-doc links from the `.tf` files, and its `--help` topic list from the registry.
- **Keep it generic**: whatever it shows must follow automatically from the files a new service adds; never add per-service curation or per-query tuning.
- Output is plain Markdown on stdout (no pager, no color) — it is meant to be piped into an LLM's context. Errors list the valid topics/sections so an agent self-corrects in one round trip.
- Files that are embedded are shown to agents as reference material: keep their comments accurate (e.g. no references to removed flags).

### Port allocation

- `sakumock all` serves every control plane on one listener (`--addr`, default `127.0.0.1:18000`), each mounted under `/<Name()>` (`core.NewMountHandler`); `sakumock env` and service link derive the endpoints from `ClientEnv()` via `core.MountedClientEnv`, so a new service needs nothing for this. Real API paths collide across services (`/commonserviceitem`, `/applications`, ...), so never route the shared listener by path alone.
- Each service still has its own control-plane port (`Config.Addr`), used standalone and under the deprecated `sakumock all --per-service-ports` (single-port `sakumock all` is the recommended layout; do not build new features on per-service ports). They are sequential from 18080, one per service; find the next free one with `grep -h 'default:"127.0.0.1:18' */server.go`.
- A data plane gets a **separate listener at control-plane port + 10000** when its protocol or routing is fundamentally different from the control-plane HTTP API (external process such as versitygw, non-JSON wire formats such as remote-write/OTLP, Host-header routing such as the AppRun proxies and the API Gateway). The +10000 offset keeps the bands apart for ~10000 services; a small offset like +100 would collide.
- A data plane that is just more HTTP paths or an in-process engine (simplemq messages, workflows runbooks) serves on the **same port**, with no `DATA_PLANE_ADDR`.

### TLS

- One **common** certificate/key pair (`core.TLSFiles`) serves every listener; it is per suite, not per service. Enabled only when both files are set; exactly one is a startup error (`TLSFiles.Validate` in each `Run`), never silent plain HTTP.
- Control planes serve via `core.Serve(ctx, addr, h, tls)`, in-process data planes via `core.ServeListener`. Embed `TLSFiles` in `Command` with `prefix:"tls-"` / `envprefix:"<SERVICE>_TLS_"`.
- Data planes started inside `NewHandler` get the files through the unexported `Config.tls` field (set by `cli.go`, injected by the unified binary via `core.ServerOptions.TLS`). An external data plane is handed the files (objectstorage passes `--cert`/`--key` to versitygw).
- `ClientEnv()` stays `http://`; `core.WithTLSScheme` upgrades the scheme at the edges (startup log, `sakumock env`).
- `--tls-auto` (`core.TLSAuto`, `sakumock all` and `sakumock env` only) generates that pair: `TLSAuto.Generate` writes the CA and a server certificate and returns a `TLSFiles`, so everything downstream is unchanged. The CA is kept in `--tls-ca-dir`, by default the `tls` subdirectory of `--profile-dir` (`TLSAuto.WithProfileDir`, applied in both `Run`s; regenerated only when its Name Constraints no longer cover the names) and the server certificate is temporary. Clients trust the CA through `SAKURA_CA_CERT_PATH` (`TLSAuto.ClientEnv`, added to `sakumock env`, the profile, and the service link env); the CA is additive on the SDK side, so never suggest `SSL_CERT_FILE`.

### Persistent state (`--state-dir`)

**Purpose and limits**

- It exists so a mock restarted during local work does not come back empty (a Terraform state stays valid, IDs in config files stay valid). It is a convenience, not a storage format.
- Opt-in. Without the flag nothing is written; tests, CI, and library use stay memory-only.
- No compatibility across sakumock versions and no migrations: persisting within one version is all that is promised. `core.StateFile` records the version that wrote each file and warns when another version restores it. A state file that cannot be restored is a startup error telling the user to delete it — never a silent fresh start (the next save would overwrite the file), and never a best-effort partial load.
- Every service supports it, and a new service must: with partial support a restart leaves resources pointing at ones that are gone (a vault whose KMS key vanished).
- One directory per suite, like TLS — not a per-service option.

**Design**

- No storage engine. The store stays in memory and is saved as a whole to `<dir>/<Name()>.json`; the `Store` interface does not change. Do not introduce a database for persistence. The one exception is simplemq, whose existing SQLite store is reused as `<dir>/simplemq.db` because rewriting every message per request would be too slow — a store that grows with traffic takes that route, not debouncing.
- Saved synchronously after every non-safe request, so a killed process loses nothing. State changed outside a request (a scheduler firing, an execution finishing) saves itself; `Close` saves too.
- Restored state wins over startup flags and presets (a `--key` whose ID is already restored is left alone), so a restart never undoes what happened to a resource.
- The file is plain, indented JSON, owner-readable only: it holds secrets (key material, secret values, credentials) in plain text. Say so in the service README.

**What is state**

- Persist everything the control plane created: every map, slice and counter of the store. A forgotten one silently disappears on restart.
- Not state: config-derived values (limits, timeouts), seeded static content (plans, built-in roles, publishers — the code stays their single source, so a restore cannot duplicate them), runtime caches and login sessions, inspection logs kept outside the store, ingested telemetry. List what is not persisted in the service README.
- json tags added to record types for the state file never reach API responses (those go through their own types), but a value computed by marshaling a record changes with them (seg's `SettingsHash`). That is acceptable across sakumock versions, like any other opaque generated value (apigw plan IDs); it must stay stable within a version and across a restart.

**What cannot be restored**

Records come back; goroutines, containers and external processes do not. Bring the two back into agreement at startup instead of saving something as if it were still alive:

- Restart what the mock owns: apprun/apprundedicated start the containers of restored applications again (synchronously, so an application reported healthy is served), objectstorage registers restored buckets and access keys with versitygw.
- End what cannot resume, using the API's existing vocabulary: a workflows execution that was running is restored as `Canceled`.
- Do not catch up on missed time: eventbus schedules resume from the restart.
- Only when the data plane is enabled; without it, restoring the records is all there is to do.

**Implementation**

- The store implements `core.Snapshotter` in `store_snapshot.go`: `Snapshot()` marshals a named snapshot struct (json tags, deterministic output) under the store lock; `Restore()` validates what would otherwise break at request time, replaces the state as a whole or not at all, and `Observe`s every restored ID on the `IDGenerator`. When a record's API-shaped json tags drop fields, use a dedicated snapshot struct instead of changing the API shape (apigw). `json.MarshalIndent` re-indents embedded `json.RawMessage`: compact it in `Restore`, or store it as a string where its bytes are hashed (eventbus).
- `NewHandler` calls `core.OpenState(cfg.stateDir, cfg.Name(), store, logger)` after the ID generator is injected and before startup presets. `Server.ServeHTTP` ends with `s.state.SaveAfter(r)` and `Close` calls `s.state.Save()`. A nil `*core.StateFile` is a no-op, so nothing is guarded. A service whose handlers update stored records in place, outside the store's locks (iam, monitoringsuite), serves through `s.state.Serve(rw, r, s.mux)` instead, which handles state-changing requests one at a time so a snapshot never reads a record mid-update.
- `Command.StateDir` (`env:"<SERVICE>_STATE_DIR"`) is copied to the unexported `Config.stateDir` by `cli.go`; the unified binary injects its `--state-dir` via `core.ServerOptions.StateDir`.
- The store's `Restore` fixes records; the server restarts what it owns after `OpenState` (`restoreContainers`, `syncDataPlane`).
- A data plane with its own on-disk data defaults it to a subdirectory of the state dir (`<dir>/objectstorage-data`) unless set explicitly; images do not pin such a directory.
- Tests: saving, restoring, skipping unchanged writes, broken files, and the version warning are covered once in `core/state_test.go` — do not repeat them per service. A service adds one `state_test.go` round trip through `coretest.StateRestart(t, Config{}, populate, verify)` (SDK client, every kind of resource the store holds), which also catches a missing `SaveAfter` and a lossy `Restore`; add more only for behavior of its own (startup presets, `Restore` validation, reconciliation).

### Latency

- `--latency` (`Config.Latency`) is applied at the top of `Server.ServeHTTP` with `core.APILatency(r, s.latency)`, which exempts `/_sakumock/` paths. Same-port data planes are covered by it.
- A separate-listener in-process data plane adds `DataPlaneLatency time.Duration` (`env:"<SERVICE>_DATA_PLANE_LATENCY"`) and wraps its handler inside the trace wrap: `core.TraceHandler(cfg.Name(), core.LatencyHandler(cfg.DataPlaneLatency, h))` — no path is exempt there, since it serves user paths. External data planes (versitygw) have no such flag.

### Rate limit

- `--rate-limit` / `--rate-limit-window` (`Config.RateLimit`, `Config.RateLimitWindow`) build a `core.RateLimiter` in `NewHandler` with the service's own error writer; `routeTable()` wraps every `"api"` route with it, same-port data planes included. simplemq is the exception: its limiter is per queue (`core.PathValueKey("queueName")`) and wraps only the message routes, not queue management.
- A separate-listener in-process data plane adds `DataPlaneRateLimit float64` / `DataPlaneRateLimitWindow time.Duration` (`env:"<SERVICE>_DATA_PLANE_RATE_LIMIT"`, `..._WINDOW`) next to `DataPlaneLatency` and limits its handler inside the latency wrap: `core.LatencyHandler(cfg.DataPlaneLatency, core.RateLimitHandler(cfg.DataPlaneRateLimit, cfg.DataPlaneRateLimitWindow, errWrite, h))` — one bucket for the listener, no path exempt, 429 in the data plane's own error shape (`core.PlainTextRateLimitError` where it answers with `http.Error`). Wherever `--data-plane-latency` exists, so does `--data-plane-rate-limit`. External data planes (versitygw) have neither.
- Limits the real product publishes for a data plane are a different thing from this test knob: they apply by default with the published values and scope, and `--no-strict` (`Config.NoStrict`, so a zero `Config` is strict for library users too) turns them off (monitoringsuite, `dataplane_limits.go`). Cite the manual page next to the values and say in the service README which parts (status codes, how a storage is identified) are the mock's own choice.
- A rejected request never reaches the wrapped handler, so a data plane that logs its requests keeps the rejection visible itself: apigw applies the limiter inside its request log (`dp.rateLimiter.Middleware` in `ServeHTTP`) instead of wrapping, monitoringsuite wraps the limited handler with a recorder and logs the 429 via `core.RequestLogArgs`.

### Fault injection

- `core.FaultInjector` (`core/fault.go`) is built in `NewHandler` with the service's own error writer (`core.ParseFaultSpecs(cfg.Fault, core.WithFaultErrorWriter(...))`; nil when unconfigured, and `Middleware` on nil is a no-op). A service with two error envelopes builds two injectors (simplemq).
- Config is per-service: `Fault []string` with `env:"<SERVICE>_FAULT"`, specs `CODE:RATE[:PHASE]` (see README).
- Wrap it **outermost** in `routeTable()` — outside auth/rate-limit/validation — so a fault can mask a would-be 401/429/400. Inspection routes stay exempt.
- A separate-listener in-process data plane adds `DataPlaneFault []string` (`env:"<SERVICE>_DATA_PLANE_FAULT"`) next to `DataPlaneRateLimit` and builds its own injector in `startDataPlane`, with the data plane's error shape (`core.PlainTextFaultError` where it answers with `http.Error`). It wraps the rate limiter, inside the latency wrap: `core.LatencyHandler(cfg.DataPlaneLatency, fault.Handler(core.RateLimitHandler(...)))` — no path exempt. Wherever `--data-plane-rate-limit` exists, so does `--data-plane-fault`. External data planes (versitygw) have neither.
- A `before` fault never reaches the wrapped handler, so a data plane that logs its requests keeps it visible the same way as a rate-limit rejection: apigw applies the injector inside its request log, monitoringsuite logs the responses its recorder has marked `Faulted`.
- Control plane only: separate-listener data planes are not fault-injected; same-port data planes are, because their routes go through `routeTable()`.

### OpenTelemetry tracing

- Configured **only through the standard OTEL env vars** (`core.TracingEnabled()`), no sakumock flags; without them every wrap is an identity, so tests are untouched.
- Each `Command.Run` calls `core.SetupTracing(ctx)` after `core.SetupLogger` and defers the shutdown. Wrap the handler at the serve call site: `core.Serve(ctx, addr, core.TraceHandler(c.Name(), h), tls)`; an in-process data plane wraps its `http.Server` handler the same way; external data planes are not instrumented.
- Log correlation (`trace_id`/`span_id`) and fault-injection span attributes are automatic via `core.RequestLogArgs` / `r.Context()`.

### Service link (cross-service forwarding)

Opt-in (`sakumock all --enable-service-link`), `sakumock all`-only: services forward requests to each other over HTTP as the real platform does. Disabled, firings are recorded but not forwarded.

- `core.ServerOptions.ServiceLinkEnv` carries every service's `ClientEnv()` (+ dummy credentials) with `--listen-host`/TLS applied, so the forwarding service never hard-codes another service's env var name. A forwarding service stores it in an unexported `Config.serviceLinkEnv` in `NewServer` and builds a `forwarder` (e.g. `eventbus/forwarder.go`) in `NewHandler` when it is non-empty; `NewTestServerWithServiceLink(cfg, env)` enables it in tests.
- The forwarder talks to the destination with the **official SDK client** configured from those env vars (`saclient.Client.SetEnviron(core.EnvStrings(env))`), never raw `net/http`, so the mock exercises the real wire protocol. Calls take the request `ctx` with a fixed timeout.
- Adding a destination: add the SDK client to `newForwarder()`, a `case` in `forward()` calling a new `forwardTo<Service>()` that parses the Parameters JSON and calls the SDK op, and an integration test in `forwarder_test.go` that starts both test servers (env from the destination's `ClientEnv()` via the `serviceLinkEnv()` helper), fires, and checks arrival.

### Resource ID generation

- Real resource IDs are one global incremental 12-digit counter (currently in the `11xx`–`12xx` band). Mocks generate control-plane IDs with `core.IDGenerator` from `core.DefaultIDBase()` (time-derived, `9…` band) so a leaked mock ID hits nothing real. Data-plane identifiers (message IDs) are not resource IDs.
- `sakumock all` shares one generator via `core.ServerOptions.IDGen` so IDs are unique across services as in the real API; standalone processes and tests generate their own.
- **User-specified IDs** (e.g. kms `--key ID=SECRET`) go through `IDGenerator.Reserve(id, service)`, not `Observe`: it records the owner so two services fixing the same ID fail at startup; return that error from `NewHandler`.

### UUID generation

Use `github.com/google/uuid` (`uuid.NewString()` for v4, `uuid.NewV7()` when time-ordered); never hand-roll with `crypto/rand` + `fmt.Sprintf`. The switch to the standard `uuid` package (Go 1.27+) is planned for when Go 1.26 support is dropped; see `docs/std-uuid-migration.md`.

### SRN (Sakura resource name)

- Use the SDK's `github.com/sacloud/sacloud-sdk-go/srn` package (`srn.SRN`, `srn.Parse`, `SRN.String()`) to parse and build SRNs; never split or concatenate `srnv1:...` strings by hand.
- What the SDK does not provide stays in the service that needs it: the resource type identifiers (`sakura.networking-suite.subnet`, ...) and the mapping between a zone or region code and the SRN location (`sakura-is1c`). networkingsuite is the only service using SRNs so far (`networkingsuite/ipam.go`). When a second service needs them, move the shared part to `core` instead of copying it; if the SDK starts providing it, switch to the SDK and delete ours.
- A reference to another resource is resolved by its full SRN: wrong resource type or malformed is the service's 400, an SRN naming no existing resource (a wrong location included) is its 404.
- A resource owned by a service sakumock does not mock (e.g. `sakura.iaas.interface`) is accepted by its SRN without a lookup; say so in the service README.

### Go version policy

- Support one version behind the latest stable Go release (e.g., if Go 1.27 is the latest, CI tests 1.26 and 1.27 and the other jobs run on 1.26); do not depend on features only in the latest.
- The `go` directive in `go.mod` is **not** bumped along with CI: sakumock is embedded as a library, so raise it only when a dependency or a needed feature requires it. `go fix ./...` (run before every commit) respects the directive, so it introduces no newer syntax until then.

### OpenAPI specs

- Each service keeps the SAKURA Cloud API portal spec under `openapi/`, stored as published (never edit it) and refreshed by `make openapi`. Handlers must conform to it (paths, methods, schemas, status codes). KMS, CloudHSM and SecretManager share the portal's `security-encryption-api.yaml`, so their `make openapi` extracts their paths with `internal/splitspec` (delete it once the portal publishes per-service specs). Portal paths the mock does not implement yet go in the genvalidate mapping's `skipPaths`: genvalidate emits their operations as `unimplementedRoutes`, which every `routeTable()` registers via `core.UnimplementedRoutes(unimplementedRoutes, writeError)` (Kind `"unimplemented"`) to answer 501 in the service's error envelope; a `skipPaths` entry matching no spec path fails generation.
- The SAKURA Cloud API portal spec is the external contract sakumock follows. The scheduled `OpenAPI drift` workflow (`internal/openapidrift`, mapping in its `sources.json`) compares every `openapi/` spec with the portal (ignoring documentation-only keywords) and keeps a single `openapi-drift` issue covering all drifting specs — updated when the differences change, closed when they disappear, never duplicated. Add a new service's spec to `sources.json`. When following the portal breaks the SDK-based tests, never bend the mock toward the SDK: file each incompatibility as its own issue (label `sdk-incompatibility`) and register it as a known SDK gap — in the service's `sdk_gaps_test.go` (`expectSDKGap` asserts the SDK call still fails and falls back to raw HTTP) and, if the Terraform provider is affected, in `knownSDKGaps` of `test/terraform/terraform_test.go`. Both fail once the SDK catches up, so the entry gets removed. Reporting to sacloud-sdk-go is done by hand after review. Exception: where the SDK's published spec deliberately relaxes the portal's (a hand fix, e.g. a field it sends as null), the mock accepts it via `core.WithNullable` in `validate_overrides.go`; each `core.SDKFix` entry must link the SDK change in `Source`, and construction panics once the portal spec makes the field nullable, so the override gets removed.
- When a spec change looks suspicious (an operation or field removed, a breaking constraint added), look for an announcement under https://cloud.sakura.ad.jp/news/ before deciding how to follow it, and cite it in the commit/PR. E.g. KMS `DELETE /kms/keys/{resource_id}` was removed for the abolition of the instant-delete API (https://cloud.sakura.ad.jp/news/2026/10/29/abolition-kms-instant-delete-api/), so the mock dropped the route instead of registering an SDK gap.
- **Spec-expressible request-body constraints are never hand-written in handlers.** `internal/genvalidate` (see its package doc for spec handling, `-mapping`, `-responses`) generates `bodySchemas` and `responseSchemas` into `validate_gen.go`; `NewHandler` wires `core.NewBodyValidator(bodySchemas, writeError)` and `core.NewResponseValidator(responseSchemas, logger)`, and `routeTable()` wraps every route with the request validator inside the rate limiter and the response validator **innermost** (only what the handler writes is checked). Referential checks and domain logic stay in handlers. Follow the monitoringsuite pattern when wiring a service.
- Regeneration: `make openapi` chains `make generate`; the root `make generate` runs `go generate ./...`. CI's `generated-code` job fails on any diff — commit the regenerated file together with the spec. `validate_gen_test.go` asserts every table key matches a `routeTable()` entry so spec/route drift fails tests.
- Empty and syntax-error bodies bypass the validator so `core.ReadJSON` stays authoritative.
- Response violations never alter the client's response: they are logged at Warn and exposed via `Server.SpecViolations()` and `GET`/`DELETE /_sakumock/spec-violations` (`core.SpecViolationRoutes`, appended via `core.InspectionRoutes`). Every service's tests assert zero violations through a `closeAndCheck` (or shared `newServer`) helper — always close test servers through it, since `go test` swallows the WARN logs. Fix handlers rather than weakening schemas.
- The response validator only checks what a test makes a handler write, so every spec route needs a test that gets a successful response from it. Each service's `route_coverage_test.go` runs its tests through `coretest.RouteCoverageMain`, which fails a full `go test` run when a `responseSchemas` route never answered below 400. `untestedRoutes` there lists the exceptions, each with its reason; an entry that is answered after all fails too, so the list only shrinks. A new route comes with its test, not with an entry.
- **Spec gaps** (constraints the real API enforces but the spec omits — typically a required string with no `minLength`) are declared in `validate_overrides.go` (`bodyNonEmptyFields`, dotted paths, `[]` steps into array items) via `core.WithNonEmpty`; an entry that no longer resolves panics at construction. Remove it once the upstream spec catches up. Anything else (cross-field checks, allow-lists, referential lookups) stays hand-written.
- **Real API deviations**: where the real API is confirmed to answer outside the published spec, the mock answers as the real API does and the response constraints it breaks are taken out of the response validator in `validate_overrides.go`, with a panic once the spec stops requiring them (apigw `realAPIResponseSchemas`; the validator and `route_coverage_test.go` share the resulting table). An SDK that enforces the spec then fails on it: register that as a known SDK gap like any other.
- Error responses conform to the spec's error schema when one exists: `commonserviceitem`-based endpoints use the standard `Error` envelope via `core.WriteStandardError`. Without a spec error schema, match the real API's behavior rather than inventing a shape.

### Code style

- Exported API: sakumock is also consumed as a library, so changing an exported function signature or interface forces a minor version bump on every consumer. Before changing one, establish that the change is truly necessary. Do not solve a problem by adding one more parameter: first look for a way inside the existing API (compose at the call site, use an existing hook, keep the concern in the caller). A PR that does change an exported signature carries the `sacloud-minor` label (the tagpr minor-bump label, see `.tagpr`).
- Logging: `log/slog`. Per-request logs MUST be **Info** (the mock's purpose is to show it is handling requests); Debug for internals. Wrap the ResponseWriter with `core.NewResponseRecorder` and log via `core.RequestLogArgs(r, rw, extras...)` so error responses carry their reason.
- CLI: `alecthomas/kong`.
- JSON bodies: a named struct with `json` tags for any fixed shape, even if used once; `map[string]any` only for genuinely dynamic data; share a type when a shape recurs.
- Tests: use the real SAKURA Cloud SDK client against `NewTestServer`.
- End-to-end Terraform test: `test/terraform/` drives the real `sakumock all` binary with the `sacloud/sakura` provider (apply → plan with no diff → destroy), behind the `terraform` build tag (`go test -tags terraform ./test/terraform/`; CI job `terraform-integration`). Add a new service's resource as `test/terraform/<service>.tf` — it also becomes its section in `sakumock docs terraform`. See `test/terraform/doc.go` for how to list the provider's resources and how to recover from a stale `terraform.tfstate`. The provider version is pinned by the committed `test/terraform/.terraform.lock.hcl` and bumped by Dependabot, so a provider change surfaces in its own PR.
- SDK endpoint: `SAKURA_ENDPOINTS_<SERVICE_KEY>` environment variable.

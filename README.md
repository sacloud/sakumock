# sakumock

**Status: Beta.** Ready for day-to-day development and CI use. Flags, behavior, and the Go API may still change before 1.0; changes are recorded in the [CHANGELOG](CHANGELOG.md). Not intended for production use.

A local mock server suite for SAKURA Cloud APIs, inspired by [LocalStack](https://github.com/localstack/localstack). Run SAKURA Cloud services locally for development and testing without connecting to the real API.

## Services

Every service is available as a subcommand of the single `sakumock` binary (e.g. `sakumock simplemq`), and as a Go library for spinning up in-process test servers. See each service's README for details.

Under `sakumock all` every control plane shares one listener (`127.0.0.1:18000` by default) and is served under its **Path** (e.g. `http://127.0.0.1:18000/kms`). This single-port layout is the recommended way to run more than one service. A service run on its own (`sakumock kms`) listens on its **Standalone Port** instead, at the root path (as does every service under the deprecated `sakumock all --per-service-ports`).

| Service | Path | Standalone Port | Module | Description |
|---|---|---|---|---|
| [simplemq](simplemq/) | `/simplemq` | 18080 | `github.com/sacloud/sakumock/simplemq` | SimpleMQ message API |
| [secretmanager](secretmanager/) | `/secretmanager` | 18082 | `github.com/sacloud/sakumock/secretmanager` | SecretManager API |
| [kms](kms/) | `/kms` | 18081 | `github.com/sacloud/sakumock/kms` | KMS key management API |
| [simplenotification](simplenotification/) | `/simplenotification` | 18083 | `github.com/sacloud/sakumock/simplenotification` | Simple Notification message-send API |
| [monitoringsuite](monitoringsuite/) | `/monitoringsuite` | 18084 | `github.com/sacloud/sakumock/monitoringsuite` | Monitoring Suite control-plane API |
| [eventbus](eventbus/) | `/eventbus` | 18085 | `github.com/sacloud/sakumock/eventbus` | EventBus control-plane API |
| [objectstorage](objectstorage/) | `/objectstorage` | 18086 | `github.com/sacloud/sakumock/objectstorage` | Object Storage control-plane API (optional S3 data plane via versitygw) |
| [iam](iam/) | `/iam` | 18087 | `github.com/sacloud/sakumock/iam` | IAM control-plane API |
| [apprun](apprun/) | `/apprun` | 18088 | `github.com/sacloud/sakumock/apprun` | AppRun control-plane API (optional Docker data plane) |
| [apprundedicated](apprundedicated/) | `/apprun-dedicated` | 18089 | `github.com/sacloud/sakumock/apprundedicated` | AppRun Dedicated control-plane API (optional Docker data plane) |
| [workflows](workflows/) | `/workflows` | 18090 | `github.com/sacloud/sakumock/workflows` | Workflows control-plane API (optional Runbook execution engine) |
| [apigw](apigw/) | `/apigw` | 18091 | `github.com/sacloud/sakumock/apigw` | API Gateway control-plane API (optional gateway data plane) |
| [cloudhsm](cloudhsm/) | `/cloudhsm` | 18092 | `github.com/sacloud/sakumock/cloudhsm` | CloudHSM control-plane API |
| [seg](seg/) | `/seg` | 18093 | `github.com/sacloud/sakumock/seg` | Service Endpoint Gateway control-plane API |
| [addon](addon/) | `/addon` | 18094 | `github.com/sacloud/sakumock/addon` | Add-on API (AI / CDN / security / data analytics resources) |
| [securitycontrol](securitycontrol/) | `/security-control` | 18095 | `github.com/sacloud/sakumock/securitycontrol` | Security Control API (activation, evaluation rules, automated actions) |
| [networkingsuite](networkingsuite/) | `/networking-suite` | 18096 | `github.com/sacloud/sakumock/networkingsuite` | Networking Suite API (subnet groups, subnets, interface connections, addresses) and its service endpoint gateway API (gateways, service routes, subnet associations) |
| [simpleai](simpleai/) | `/simpleai` | 18097 | `github.com/sacloud/sakumock/simpleai` | Simple AI control-plane API (plans, workspaces, API keys) |
| [databasesuitemysql](databasesuitemysql/) | `/database-suite-mysql` | 18098 | `github.com/sacloud/sakumock/databasesuitemysql` | Database Suite MySQL control-plane API (catalog, DB services, operations) |

## Quick Start

### Install

Install with [mise](https://mise.jdx.dev/), which fetches the prebuilt binary straight from the GitHub Releases:

```bash
# Install globally (latest release)
mise use -g github:sacloud/sakumock@latest
```

Or pin a version in your project's `mise.toml`:

```toml
[tools]
"github:sacloud/sakumock" = "0.2.1"
```

Alternatively, download a prebuilt binary from the [Releases](https://github.com/sacloud/sakumock/releases) page, or use the container image (see [Docker](#docker)):

```bash
docker pull ghcr.io/sacloud/sakumock:latest
```

### Run

Run every service together in one process. This is the usual way to use sakumock:

```bash
sakumock all
```

Every service's control plane listens on `127.0.0.1:18000`, each under `/<service>` — the paths of the real APIs overlap across services, so the prefix is what tells them apart (e.g. `http://127.0.0.1:18000/kms`, `http://127.0.0.1:18000/simplemq`). Change the address with `--addr`. Data planes, when enabled, keep their own listeners (see each service's README).

Run `sakumock all --help` for flags. Per-service flags are available with a service prefix (e.g. `--kms-latency`, `--simplemq-rate-limit`).

### Connect Your Application

The `sakumock env` subcommand prints the environment variables your client (SAKURA Cloud SDK or the Terraform provider) needs as a dotenv file, so you never hand-copy endpoints. It starts no server, so you can run it before (or independently of) `sakumock all`:

```bash
sakumock env > ./sakumock.env

# In the shell that runs your SDK / Terraform:
set -a; source ./sakumock.env; set +a
terraform apply
```

The file sets each service's `SAKURA_ENDPOINTS_*` override plus dummy
credentials. The dummy credentials also act as a safety net: a request to an API
that sakumock does not mock reaches the real endpoint but fails authentication
instead of touching your account.

Pass `--export` to prefix every line with `export `, so the output can be
sourced directly (e.g. with [direnv](https://direnv.net/) or a plain shell)
without `set -a`:

```bash
sakumock env --export > .envrc   # or: source <(sakumock env --export)
```

By default the endpoints point at `sakumock all`'s listen address (`--addr`, with
each service's path). Pass `sakumock env` the same flags you pass `sakumock all`
(`--addr`, `--config`, ...) and the endpoints match. When the client
reaches sakumock over the network — most importantly from a container — pass
`--host` to substitute the host the client actually uses (the port is kept):

```bash
sakumock env --host localhost > sakumock.env
```

Run `sakumock env` to see the full list of variables, or `sakumock all --help` for each flag's environment variable.

#### SDK profile instead of per-service variables

The dotenv carries one `SAKURA_ENDPOINTS_*` variable per service. Pass
`--profile-dir DIR` to write them, with the dummy credentials, as an SDK
[profile](https://github.com/sacloud/guide/tree/main/profile) instead
(`DIR/sakumock/config.json`); the dotenv then only selects that profile, however
many services there are:

```console
$ sakumock env --profile-dir ./.sakumock
SAKURA_PROFILE=sakumock
SAKURA_PROFILE_DIR=/path/to/.sakumock
```

Variables a profile cannot hold (e.g. the `AWS_*` ones of the object storage
data plane) stay in the dotenv. `SAKURA_PROFILE_DIR` is the directory as
`sakumock env` sees it; when it runs in a container, set the variable to the
path the client sees instead.

`sakumock all --profile-dir DIR` writes the same profile itself at startup,
before it starts listening, so a client on the same host needs no `sakumock
env` run — only the two variables above, which the startup log shows. Use
`sakumock env --profile-dir` when the client reaches sakumock under another
host name (`--host`) or needs the dotenv file.

The directory is separate from your real profiles (`~/.usacloud`), so those
stay out of reach of the client.

## Configuration

`sakumock all` accepts per-service flags, a config file, and environment variables.

### Flags

Per-service flags keep their defaults and are available with a service prefix (e.g. `--kms-latency`, `--simplemq-rate-limit`). Suite-wide flags such as `--addr` have no prefix. Run `sakumock all --help` for a full listing.

### Config File

Instead of passing many flags, `sakumock all` can read a config file (`--config`, YAML or JSON by extension) with options grouped per service:

```yaml
# sakumock.yaml
addr: 127.0.0.1:19000
simplemq:
  database: /var/lib/sakumock/mq.db
  message-expire: 96h
kms:
  latency: 5s
```

```bash
sakumock all --config sakumock.yaml
```

Each per-service flag maps to a key by stripping the service prefix: `--simplemq-message-expire` becomes `message-expire` under `simplemq:`, `--kms-latency` becomes `latency` under `kms:`. Suite-wide flags are top-level keys (`addr`, `listen-host`, ...). Precedence, highest first: command-line flag, then config file, then environment variable, then the flag's default.

### Environment Variables

Every per-service setting also has an environment variable, which is the most convenient way to configure the mock in a container. The names are `<SERVICE>_<SETTING>` (e.g. `KMS_LATENCY`, `SIMPLEMQ_RATE_LIMIT`, `MONITORINGSUITE_DEBUG`); each flag's exact variable is shown in `sakumock all --help` as `($VAR)`. They apply under `sakumock all` just as they do for the standalone subcommands:

```bash
KMS_LATENCY=200ms SIMPLEMQ_RATE_LIMIT=10 sakumock all
```

### Per-Service Ports (Deprecated)

> [!WARNING]
> `--per-service-ports` is deprecated and may be removed in a future release. Use the single shared listener (the default) and point clients at it with `sakumock env`.

Pass `--per-service-ports` (or `SAKUMOCK_PER_SERVICE_PORTS=true`) to serve each control plane on its own port at the root path instead — the **Standalone Port** in the [service table](#services), changed with the prefixed `--<service>-addr` flag (e.g. `--kms-addr`). Pass the flag to `sakumock env` as well so the endpoints match:

```bash
sakumock all --per-service-ports
sakumock env --per-service-ports > sakumock.env
```

### Run a Single Service

When you need just one service, run it on its own as a subcommand (same flags, without the service prefix). It listens on its **Standalone Port** at the root path, e.g. `SAKURA_ENDPOINTS_KMS=http://127.0.0.1:18081`:

```bash
sakumock kms
```

To use several services, run `sakumock all` rather than one subcommand per service: the single listener needs one port, and `sakumock env` derives every endpoint from it.

Run `sakumock --help` to list services, and `sakumock <service> --help` for its flags.

## Embedded Documentation

The binary carries this README, the CHANGELOG, the compose example, the Terraform configuration of the end-to-end test, and every service README, so the documentation can be read without a source checkout — including by an LLM agent driving the CLI. `sakumock docs` prints an index in the [llms.txt](https://llmstxt.org/) convention; topics are named after the service subcommands.

```bash
sakumock docs                              # index of topics
sakumock docs kms                          # a service README (same as `sakumock kms --docs`)
sakumock docs kms --toc                    # headings only
sakumock docs kms --section "Fixed keys"   # one section, by heading text or slug (fixed-keys)
sakumock docs readme --section fault-injection
sakumock docs terraform --section apigw       # known-good sacloud/sakura provider resources for one service
sakumock docs --search fault               # grep every topic: topic:line:section: text
sakumock docs eventbus --search simplemq   # grep one topic; the section slug feeds --section
sakumock docs --all > sakumock-docs.md     # everything concatenated (llms-full.txt style)
```

Each service also accepts `--docs` (`sakumock kms --docs`, `sakumock-kms --docs`) to print its own README, next to `--routes` for its endpoint table.

## Unimplemented Operations

An operation present in a service's OpenAPI spec but not implemented by the mock answers **501 Not Implemented** in that service's error envelope (message `<METHOD> <path> is not implemented by sakumock`), so a client can tell a mock gap from a wrong path. Paths outside the spec still answer 404, and an unsupported method on an implemented path 405. `--routes` lists these operations under `Not implemented:`.

## Latency

To test client timeouts, every service can delay its responses with `--latency DURATION` (e.g. `500ms`, `2s`). It applies to the control-plane API (and to same-port data planes such as simplemq messages); the mock-only `/_sakumock/` inspection endpoints are never delayed.

Services with a separate-listener in-process data plane — Monitoring Suite ingest, AppRun / AppRun Dedicated proxies, API Gateway — delay it independently with `--data-plane-latency DURATION`, so a slow ingest or proxy path can be tested without slowing the control plane (and vice versa). The object storage S3 data plane is served by versitygw, an external process, and has no `--data-plane-latency`.

```bash
# Under sakumock all, use the service prefix
sakumock all --monitoringsuite-latency 200ms --monitoringsuite-data-plane-latency 2s
```

## Rate Limiting

To test how a client handles throttling, every service can limit its control-plane API with `--rate-limit EVENTS` per `--rate-limit-window DURATION` (default `1s`). A request over the limit gets `429 Too Many Requests` with a `Retry-After` header, in the service's own error envelope. simplemq is the exception: its limit is per queue and covers only the message API, not queue management. The mock-only `/_sakumock/` inspection endpoints consume no tokens.

Services with a separate-listener in-process data plane — Monitoring Suite ingest, AppRun / AppRun Dedicated proxies, API Gateway — limit it independently with `--data-plane-rate-limit EVENTS` and `--data-plane-rate-limit-window DURATION`: one bucket shared by every request to that listener. The Monitoring Suite ingest additionally applies the real product's own limits per storage by default (`--no-strict` disables them; see its [README](monitoringsuite/README.md#ingest-limits)). The object storage S3 data plane is served by versitygw, an external process, and has no `--data-plane-rate-limit`.

```bash
# Under sakumock all, use the service prefix
sakumock all --monitoringsuite-rate-limit 10 --monitoringsuite-data-plane-rate-limit 100 --monitoringsuite-data-plane-rate-limit-window 1m
```

## Fault Injection

To test how a client (SDK, Terraform provider, your application) handles server errors and network failures, every service can probabilistically inject faults into its control-plane API with `--fault CODE:RATE[:PHASE]` (repeatable):

- `CODE` — the HTTP status to return (200–599), or `reset` to drop the TCP connection abruptly (the client sees a transport error such as `connection reset by peer`, not an HTTP response).
- `RATE` — the probability in `(0, 1]`. Each request rolls once; the configured rates are exact and mutually exclusive, so they must sum to at most 1.
- `PHASE` — when the fault fires, relative to the mock's own processing:
  - `before` (default): the request is rejected before the handler runs — no state changes, safe to retry.
  - `after`: the handler runs first (state changes **do** happen), then its response is discarded and replaced by the fault — emulates "the server committed but the client got an error/disconnect", which is what exercises retry idempotency in a client.

```bash
# Standalone: 10% HTTP 500, 2% connection reset
sakumock kms --fault 500:0.1 --fault reset:0.02

# Under sakumock all, use the service prefix
sakumock all --kms-fault 500:0.1 --kms-fault 500:0.1:after

# Env var (comma-separated)
KMS_FAULT=500:0.1,reset:0.02 sakumock all
```

Config file (quote the specs — unquoted `500:0.1` in YAML flow style would parse as a mapping):

```yaml
kms:
  fault:
    - "500:0.1"
    - "reset:0.02:after"
```

An injected status is returned in the service's own error envelope with a `fault injection` message, and the request log records it (`reset` logs as status 499). When [tracing](#opentelemetry-tracing) is enabled, the request's span is annotated with `sakumock.fault.code` and `sakumock.fault.phase` (plus `sakumock.fault.replaced_status` for `after` faults), and a `reset` marks the span status as error — so an injected fault is distinguishable from a real one in traces. Faults fire before authentication, rate limiting, and validation — like an infrastructure failure, an injected fault can mask a would-be 401/429/400. They never apply to the mock-only `/_sakumock/` inspection endpoints.

`--fault` covers the control-plane API only. Services with a separate-listener in-process data plane — Monitoring Suite ingest, AppRun / AppRun Dedicated proxies, API Gateway — inject faults into it independently with `--data-plane-fault CODE:RATE[:PHASE]`, which takes the same specs and applies to every request to that listener, in the data plane's own error shape. An `after` fault lets the request through first: the Monitoring Suite ingest accepts the payload, a proxy forwards the request upstream, and the client still gets the fault. The object storage S3 data plane is served by versitygw, an external process, and has no `--data-plane-fault`.

```bash
# 10% of the telemetry writes fail with 503, 5% are accepted but answered with a dropped connection
sakumock monitoringsuite --enable-data-plane --data-plane-fault 503:0.1 --data-plane-fault reset:0.05:after

# Under sakumock all, use the service prefix
sakumock all --monitoringsuite-enable-data-plane --monitoringsuite-data-plane-fault 503:0.1
```

## TLS

Pass a certificate and key (`--tls-cert`/`--tls-key`, or `SAKUMOCK_TLS_CERT`/`SAKUMOCK_TLS_KEY`) to serve **every** listener over HTTPS — all control planes and data planes share the one cert (they run on the same host, only the port differs). TLS is enabled only when both files are set; otherwise everything stays plain HTTP. The object storage data plane is served by versitygw, which is handed the same cert/key (`--cert`/`--key`) so it terminates TLS itself. Standalone subcommands accept the same `--tls-cert`/`--tls-key` (env `<SERVICE>_TLS_CERT` / `<SERVICE>_TLS_KEY`). `sakumock env` emits `https://` endpoints when TLS is set; with a self-signed cert the client must be told to trust it.

### Generated certificate (`--tls-auto`)

`sakumock all --tls-auto` generates the certificate itself: a private CA and a server certificate signed by it, so there is nothing to create by hand. The client trusts the CA through `SAKURA_CA_CERT_PATH`, which `sakumock env` emits when given the same flags. The SDK **adds** that CA to the system roots, so services that are not pointed at the mock still reach the real API. This needs sacloud-sdk-go v0.7.0 or later. The Terraform provider (`sacloud/sakura`) trusts the CA from v3.15.1, and only through an SDK profile (`--profile-dir`, below): it does not pass `SAKURA_CA_CERT_PATH` on to the SDK, so with the variable alone certificate verification fails.

```bash
sakumock all --tls-auto --tls-ca-dir ~/.sakumock/tls
sakumock env --tls-auto --tls-ca-dir ~/.sakumock/tls > sakumock.env
# SAKURA_ENDPOINTS_KMS=https://127.0.0.1:18000/kms
# ...
# SAKURA_CA_CERT_PATH=/home/you/.sakumock/tls/ca.pem
```

With an [SDK profile](#sdk-profile-instead-of-per-service-variables), `--profile-dir` is the only directory to name: the CA is kept in its `tls` subdirectory, and the profile `sakumock all` writes points at it.

```bash
sakumock all --tls-auto --profile-dir ./.sakumock
export SAKURA_PROFILE=sakumock SAKURA_PROFILE_DIR=$PWD/.sakumock
```

| Flag | Env | Description |
|---|---|---|
| `--tls-auto` | `SAKUMOCK_TLS_AUTO` | Serve HTTPS with a generated certificate instead of `--tls-cert`/`--tls-key`. Needs `--profile-dir`, `--tls-ca-dir` or `--tls-ca-out` |
| `--tls-ca-dir DIR` | `SAKUMOCK_TLS_CA_DIR` | Keep the CA here (`ca.pem` and its key `ca-key.pem`), so a restart keeps the CA clients already trust. Defaults to `tls` under `--profile-dir`; without either, the CA is regenerated on every start |
| `--tls-ca-out PATH` | `SAKUMOCK_TLS_CA_OUT` | Write the CA certificate (public, no key) to this file, e.g. in a volume shared with clients |
| `--tls-san NAME` | `SAKUMOCK_TLS_SAN` | Extra host name or IP address the certificate is valid for (repeatable) |

- The certificate covers `localhost`, `*.localhost`, `127.0.0.1`, `::1`, the `--listen-host`, the hosts of the listen addresses (`--addr`, `--<service>-addr`) and every `--tls-san`. A client reaching sakumock by another name (`sakumock env --host NAME`, e.g. the compose service name) needs that name as a `--tls-san`.
- `SAKURA_CA_CERT_PATH` is the `--tls-ca-out` path when set, otherwise `ca.pem` in `--tls-ca-dir`. Give `sakumock env` the path **as the client sees it**. With `--profile-dir` it goes into the profile instead of the dotenv.
- The CA carries Name Constraints permitting only those names, so a client that keeps `SAKURA_CA_CERT_PATH` set cannot be served a certificate for any other host by it. Adding a name the kept CA does not permit generates a new CA.
- The CA and the server certificate use ECDSA P-384 keys. A CA kept by an older sakumock with a P-256 key is replaced by a new one on the next start; a client that copied the old `ca.pem` instead of reading it in place needs the new file.
- The CA key is what signs certificates: where clients mount a directory (containers), keep `--tls-ca-dir` to sakumock and share only the `--tls-ca-out` file with them. The server certificate is regenerated on every start and never leaves a temporary directory.
- Only the SAKURA Cloud SDK is configured this way. Other clients of a data plane (e.g. the AWS CLI against the object storage data plane) must be given the CA file through their own setting.
- `--tls-auto` is an option of `sakumock all` and `sakumock env`; the standalone subcommands take `--tls-cert`/`--tls-key` only.

In containers, write the CA certificate into the volume the client already mounts for the dotenv:

```yaml
services:
  sakumock:
    image: ghcr.io/sacloud/sakumock:latest
    command: ["all", "--listen-host", "0.0.0.0", "--tls-auto", "--tls-san", "sakumock", "--tls-ca-out", "/env/ca.pem"]
    volumes:
      - sakumock-env:/env
    healthcheck:
      test: ["CMD", "/sakumock", "healthcheck", "--url", "https://127.0.0.1:18000/_sakumock/health", "--ca-cert", "/env/ca.pem"]
  sakumock-env:
    image: ghcr.io/sacloud/sakumock:latest
    command: ["env", "--host", "sakumock", "--tls-auto", "--tls-ca-out", "/env/ca.pem", "--output", "/env/sakumock.env"]
    volumes:
      - sakumock-env:/env
```

## Persistent State

Services keep their resources in memory, so a restarted mock comes back empty. Pass `--state-dir DIR` (or `SAKUMOCK_STATE_DIR`) to save every service's state under `DIR` and load it at the next start — useful while developing against the mock, e.g. to keep a Terraform state valid across restarts. Without the flag nothing is written, which is what tests and CI want.

- Each service saves `DIR/<service>.json` (`{"version": ..., "state": ...}`), rewritten after every request that changes its state, so a killed process loses nothing. The files are plain JSON, readable by the owner only (on Unix) since they hold secrets (key material, secret values, credentials) in plain text.
- Delete a service's file to start that service empty, or the whole directory to start over. A file that cannot be loaded is a startup error rather than a silent fresh start.
- The state is a convenience for local work, not a storage format: it is not kept compatible across sakumock versions. Each file records the version that wrote it; a state saved by another version is loaded with a warning, and when it is rejected or the mock misbehaves, delete it. (`simplemq.db` and the object storage data carry no such record.)
- What has no substance to restore is brought back to a consistent state instead: AppRun containers are started again, a Workflows execution that was running is recorded as canceled, EventBus schedules resume from the restart (boundaries missed while stopped are not fired). Each service's README says what it does not persist (e.g. delivery logs, login sessions, ingested telemetry).
- Two services use more than the JSON file: SimpleMQ keeps queues and messages in `DIR/simplemq.db` (its SQLite store; an explicit `--simplemq-database` wins), and the object storage data plane keeps objects in `DIR/objectstorage-data` unless `--objectstorage-data-plane-dir` is set.
- Standalone subcommands accept the same `--state-dir` (env `<SERVICE>_STATE_DIR`) and use the same files, so `sakumock kms` and `sakumock all` can share a directory (not at the same time).

## Service Link

Pass `--enable-service-link` (or `SAKUMOCK_ENABLE_SERVICE_LINK=true`) to let services forward requests to each other, just as the real SAKURA Cloud platform does. Currently EventBus forwards fired jobs to their destination service:

| Source | Destination | What happens |
|---|---|---|
| EventBus | SimpleMQ | Sends a message to the configured queue |
| EventBus | SimpleNotification | Sends a notification to the configured group |

Without `--enable-service-link` (the default), firings are recorded but not forwarded — each service works in isolation.

Service link requires the source service's data plane to be enabled as well — EventBus needs `--eventbus-enable-data-plane` to fire events:

```bash
sakumock all --enable-service-link --eventbus-enable-data-plane
```

Service link is only available with `sakumock all`; standalone services cannot discover each other's addresses.

## OpenTelemetry Tracing

sakumock can emit OpenTelemetry traces for every request it handles — one server span per request, continuing the client's trace when the request carries a W3C `traceparent` header. Configuration uses the standard OTEL environment variables only; there are no sakumock flags:

```bash
# Export spans to any OTLP/HTTP endpoint (a collector, Jaeger, ...):
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 sakumock all
```

Tracing is enabled when `OTEL_EXPORTER_OTLP_ENDPOINT` or `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` is set (and `OTEL_SDK_DISABLED` is not `true`); otherwise it is completely off. Spans are exported over OTLP http/protobuf by default; set `OTEL_EXPORTER_OTLP_PROTOCOL=grpc` (or `OTEL_EXPORTER_OTLP_TRACES_PROTOCOL=grpc`) to export over gRPC instead (e.g. `OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4317`).

- Spans are named after the matched route (e.g. `GET /cloud/zone/is1a/api/kms/1.0/keys/{id}`) and carry `http.route` plus a `sakumock.service` attribute identifying the service; the resource is `service.name=sakumock` (override with `OTEL_SERVICE_NAME`).
- Every `request` log line gains `trace_id` and `span_id` attributes, so logs and traces correlate.
- All listeners are instrumented: every control plane and the in-process data planes (monitoring suite ingest, AppRun proxies, API gateway). The object storage S3 data plane (versitygw, an external process) is not.
- The SDK's other standard env vars work as usual: `OTEL_RESOURCE_ATTRIBUTES`, `OTEL_TRACES_SAMPLER`, `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_BSP_*`, ...

sakumock can even export to its own Monitoring Suite mock ingest:

```bash
MONITORINGSUITE_ENABLE_DATA_PLANE=true \
MONITORINGSUITE_DATA_PLANE_DUMP_DIR=/tmp/telemetry \
OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:28084 sakumock all
```

Note that in this loopback setup each export POST is itself traced, so an idle sakumock emits one heartbeat span per batch interval — harmless, but visible in the dumps.

## Inspection

Every service exposes mock-only `/_sakumock/` endpoints for observing or driving the mock — listing accepted messages, inspecting fired deliveries, injecting events, and resetting state. These endpoints do not exist in the real SAKURA Cloud API.

See each service's README for available endpoints and response shapes:

- [eventbus — Inspection endpoints](eventbus/README.md#api-endpoints) (`/_sakumock/events`, `/_sakumock/tick`, `/_sakumock/deliveries`)
- [simplenotification — Inspection endpoints](simplenotification/README.md#inspection-endpoints) (`/_sakumock/messages`)

### Health Check

`GET /_sakumock/health` answers `200 {"status":"ok"}` once a listener is serving. Under `sakumock all` it is served at the root of the shared listener and lists the mounted services; every service also serves it under its own path (`/kms/_sakumock/health`, or `/_sakumock/health` on a standalone or per-service port):

```bash
curl http://127.0.0.1:18000/_sakumock/health
# {"status":"ok","services":["simplemq","kms",...]}
```

The image has no shell or `curl`, so `sakumock healthcheck` probes the endpoint and exits non-zero unless it answers 200 — use it as a container health check (`--url` defaults to `http://127.0.0.1:18000/_sakumock/health`; add `--insecure` for a self-signed `--tls-cert`, or `--ca-cert PATH` to trust the CA of `--tls-auto`):

```yaml
healthcheck:
  test: ["CMD", "/sakumock", "healthcheck"]
```

### Inspection API (Go)

Each service with inspection endpoints provides an `InspectionClient` — an HTTP client that wraps the `/_sakumock/` calls and returns typed domain objects. Use it from integration tests that run against a sakumock process or container (not just in-process test servers):

```go
import "github.com/sacloud/sakumock/eventbus"

ic := eventbus.NewInspectionClient("http://localhost:18000/eventbus")
ds, _ := ic.InjectEvent(ctx, eventbus.Event{Source: "//monitoringsuite..."})
ds, _ = ic.Deliveries(ctx)
_ = ic.ClearDeliveries(ctx)
```

### Inspection CLI

The `sakumock inspect` subcommand calls inspection endpoints from the command line:

```bash
# List recorded firings
sakumock inspect eventbus deliveries

# Inject an event and see which triggers fired
sakumock inspect eventbus inject-event --source "//monitoringsuite..."

# Force schedule evaluation at a specific time
sakumock inspect eventbus tick --at 2024-01-01T09:00:00+09:00

# List accepted notification messages
sakumock inspect simplenotification messages

# Clear state between test runs
sakumock inspect eventbus clear-deliveries
sakumock inspect simplenotification clear-messages
```

Each service subcommand accepts `--addr` to override the server address. The address resolves in order of precedence (highest first): `--addr` flag, then `SAKURA_ENDPOINTS_*` environment variable (so `sakumock env` output works as-is), then the built-in default.

## Docker

A multi-platform image (`linux/amd64`, `linux/arm64`) is published to GitHub Container Registry.

### Basic Usage

The default command runs every service bound to `0.0.0.0`, so the published port is reachable from the host. Every control plane shares port 18000, each under `/<service>`:

```bash
docker run --rm \
  -p 18000:18000 \
  ghcr.io/sacloud/sakumock:latest
```

### Data Plane Image

A second tag, `:latest-dataplane` (and `:<version>-dataplane`), enables every service's data plane by default: the Object Storage S3 data plane (bundling the [versitygw](https://github.com/versity/versitygw) S3 gateway; `OBJECT_STORAGE_ENABLE_DATA_PLANE=true`, listening on `0.0.0.0:28086`), the Monitoring Suite telemetry ingest data plane (`MONITORINGSUITE_ENABLE_DATA_PLANE=true`, listening on `0.0.0.0:28084`), the AppRun / AppRun Dedicated Docker data planes (`APPRUN_ENABLE_DATA_PLANE=true` on `0.0.0.0:28088`, `APPRUN_DEDICATED_ENABLE_DATA_PLANE=true` on `0.0.0.0:28089`), and the API Gateway data plane (`APIGW_ENABLE_DATA_PLANE=true` on `0.0.0.0:28091`). The default image includes none of these, so use this tag when you need a data plane:

```bash
docker run --rm \
  -p 18000:18000 \
  -p 28084:28084 -p 28086:28086 -p 28091:28091 \
  ghcr.io/sacloud/sakumock:latest-dataplane
```

Objects, like every service's state, are gone when the container stops. To keep them, mount a volume and point [`--state-dir`](#persistent-state) at it (objects go to its `objectstorage-data` subdirectory):

```bash
docker run --rm \
  -v sakumock-home:/home/nonroot -e SAKUMOCK_STATE_DIR=/home/nonroot/state \
  -p 18000:18000 -p 28086:28086 \
  ghcr.io/sacloud/sakumock:latest-dataplane
```

The image runs as a non-root user (uid 65532). A **named volume** mounted at `/home/nonroot` itself inherits that ownership; one mounted at a path the image does not have (e.g. `/home/nonroot/state`) is created root-owned and startup fails, as it does with a bind-mounted host directory that uid 65532 cannot write.

### AppRun Data Planes

The AppRun and AppRun Dedicated data planes start Docker containers for each deployed application and reverse-proxy traffic to them. This requires the host Docker socket and `--network host`:

```bash
docker run --rm --network host \
  -v /var/run/docker.sock:/var/run/docker.sock \
  ghcr.io/sacloud/sakumock:latest-dataplane
```

- **`-v /var/run/docker.sock:/var/run/docker.sock`** — lets the mock start and stop sibling containers on the host Docker daemon.
- **`--network host`** — the reverse proxy connects to containers via `127.0.0.1:<port>`, so the mock must share the host's network namespace to reach the published ports. With `--network host` the `-p` flags are unnecessary (all ports are directly accessible).
- The host Docker socket must be readable by the container's user. Add the host's docker group GID with `--group-add $(stat -c '%g' /var/run/docker.sock)` (or `chmod 666 /var/run/docker.sock` on the host as a less secure alternative).

If you do not need the AppRun data planes, disable them with environment variables to skip the Docker dependency:

```bash
docker run --rm \
  -e APPRUN_ENABLE_DATA_PLANE=false \
  -e APPRUN_DEDICATED_ENABLE_DATA_PLANE=false \
  -p 18000:18000 \
  -p 28084:28084 -p 28086:28086 -p 28091:28091 \
  ghcr.io/sacloud/sakumock:latest-dataplane
```

### Configuration and Client Env

Configure the mock's behavior with the per-service environment variables (see [Environment Variables](#environment-variables)) — handier than flags in a container:

```bash
docker run --rm -p 18000:18000 \
  -e KMS_LATENCY=200ms -e KMS_RATE_LIMIT=10 \
  ghcr.io/sacloud/sakumock:latest
```

Writing an env file *inside* the container is not useful: a file there is invisible to a client on the host, and the in-container listen host is not how the client reaches the service. Instead, generate the client env with the `env` subcommand, telling it the host the client uses (the host shell does the redirection):

```bash
docker run --rm ghcr.io/sacloud/sakumock:latest env --host localhost > sakumock.env
set -a; source ./sakumock.env; set +a
terraform apply
```

For docker compose, run `env` as a oneshot that writes the file into a shared volume (the image has no shell, so use `--output` rather than `>`) and have your app load it. To wait until the mock is serving, give it a `sakumock healthcheck` [health check](#health-check) and depend on `service_healthy`. See [`examples/compose.yaml`](examples/compose.yaml) for a complete example.

## Use as a Library

Each service can also be used as a Go library to spin up in-process test servers:

```go
import "github.com/sacloud/sakumock/secretmanager"

srv := secretmanager.NewTestServer(secretmanager.Config{})
defer srv.Close()
// srv.TestURL() returns http://127.0.0.1:<random-port>
```

## Contributing

See [AGENTS.md](AGENTS.md) for module conventions, file structure, public API contracts, port allocation, and the architectural guidelines each service must follow.

## License

This project is published under [Apache 2.0 License](LICENSE).

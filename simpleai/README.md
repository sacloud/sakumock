# sakumock/simpleai

A Simple AI compatible mock server for local development and testing. It
implements the control-plane API (plans, workspaces, API keys) with in-memory
storage. The inference API (`https://simpleai.is1.api.sacloud.jp`) is not
mocked.

## Install

```bash
go install github.com/sacloud/sakumock/simpleai/cmd/sakumock-simpleai@latest
```

Or use the unified [`sakumock`](../README.md#install) binary: `sakumock simpleai` accepts the same flags as `sakumock-simpleai`.

## Usage

```bash
sakumock-simpleai
```

### Options

| Flag | Env | Default | Description |
|------|-----|---------|-------------|
| `--addr` | `SIMPLEAI_LOCALSERVER_ADDR` | `127.0.0.1:18097` | Listen address |
| `--latency` | `SIMPLEAI_LATENCY` | `0` | Artificial latency added to every API response (e.g. `500ms`, `2s`) |
| `--rate-limit` | `SIMPLEAI_RATE_LIMIT` | `0` | HTTP rate limit shared across all API endpoints (events per `--rate-limit-window`, `0` disables). Excess requests get `429 Too Many Requests` with a `Retry-After` header |
| `--rate-limit-window` | `SIMPLEAI_RATE_LIMIT_WINDOW` | `1s` | Window for `--rate-limit` (e.g. `1s`, `1m`) |
| `--state-dir` | `SIMPLEAI_STATE_DIR` | (none) | Directory to persist workspaces and API keys in (`simpleai.json`), so they survive a restart (see [Persistent State](../README.md#persistent-state)) |
| `--fault` | `SIMPLEAI_FAULT` | (none) | Inject faults: `CODE:RATE[:PHASE]`, repeatable (see [Fault Injection](../README.md#fault-injection)) |
| `--debug` | `SIMPLEAI_DEBUG` | `false` | Enable debug mode |
| `--tls-cert` | `SIMPLEAI_TLS_CERT` | (none) | TLS certificate file; with `--tls-key`, the server serves HTTPS instead of plain HTTP |
| `--tls-key` | `SIMPLEAI_TLS_KEY` | (none) | TLS key file (see `--tls-cert`) |

## Use with sacloud-sdk-go

The [sacloud-sdk-go](https://github.com/sacloud/sacloud-sdk-go) `api/simple-ai` client reads the `SAKURA_ENDPOINTS_SIMPLE_AI` override and uses it as the whole API root URL:

```bash
export SAKURA_ENDPOINTS_SIMPLE_AI=http://localhost:18097
export SAKURA_ACCESS_TOKEN=dummy
export SAKURA_ACCESS_TOKEN_SECRET=dummy
```

## Library usage

```go
import "github.com/sacloud/sakumock/simpleai"

// As http.Handler (for custom servers)
handler, err := simpleai.NewHandler(simpleai.Config{})
if err != nil {
	log.Fatal(err)
}
defer handler.Close()

// As test server (for integration tests)
srv := simpleai.NewTestServer(simpleai.Config{})
defer srv.Close()
fmt.Println(srv.TestURL()) // http://127.0.0.1:<random-port>
```

## API endpoints

| Method | Path | Description |
|--------|------|-------------|
| GET | `/plans` | List plans |
| GET | `/plans/{plan_id}` | Get a plan |
| GET | `/workspaces` | List workspaces |
| POST | `/workspaces` | Create a workspace |
| GET | `/workspaces/{workspace_id}` | Get a workspace |
| PUT | `/workspaces/{workspace_id}` | Rename a workspace |
| DELETE | `/workspaces/{workspace_id}` | Delete a workspace |
| PUT | `/workspaces/{workspace_id}/plan` | Change the plan of a workspace |
| GET | `/workspaces/{workspace_id}/api-keys` | List the API keys of a workspace |
| POST | `/workspaces/{workspace_id}/api-keys` | Issue an API key in a workspace |
| GET | `/api-keys/{api_key_id}` | Get an API key |
| PUT | `/api-keys/{api_key_id}` | Update an API key |
| DELETE | `/api-keys/{api_key_id}` | Delete an API key |

Mock-only endpoints (`/_sakumock/health`, `/_sakumock/spec-violations`) are listed by `--routes`.

## Behavior

- **Plans**: one plan, `ライト`, as the real service offers, with the credit
  window from its manual (1,000,000 credits per 5 hours). Its ID is the mock's
  own (`00000000-0000-4000-8000-000000000001`), so look a plan up by name, as
  the Terraform `sakura_simple_ai_plan` data source does. That the `chat` and
  `embedding` categories share the limit is the mock's choice.
- **Default workspace**: a workspace named `default` exists from the start, on
  the `ライト` plan, and cannot be deleted — as in the real service.
- **Workspace deletion**: refused while the workspace still has API keys.
- **API keys**: the secret (`sakura_simpleai_...`) is returned once, at
  creation, and is not stored: nothing in the mock verifies it.
- **Validation**: request bodies are checked against the OpenAPI spec (name
  lengths, at most 10 tags of at most 32 characters, UUID formats).
- **Errors** use the standard SAKURA Cloud error envelope (`is_fatal`,
  `error_code`, `error_msg`). The spec does not define status codes, so these
  are the mock's choice: `404` for an unknown plan, workspace or API key,
  `400` for a workspace created with or changed to an unknown plan, and `409`
  for deleting the default workspace or one that still has API keys.

## Persistent state

With `--state-dir`, workspaces (the default one included, so its ID is kept)
and API keys are saved to `simpleai.json` and restored at the next start.
Plans are not persisted: they are built in. The file holds no secrets, since
API key secrets are never stored.

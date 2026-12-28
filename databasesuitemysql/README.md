# sakumock/databasesuitemysql

A Database Suite (CR) MySQL compatible mock server for local development and
testing. It implements the control-plane API (catalog, DB services,
operations, notifications, announcements) with in-memory storage. No MySQL
server is run: a DB service is a record, and nothing listens on its port.

## Install

```bash
go install github.com/sacloud/sakumock/databasesuitemysql/cmd/sakumock-database-suite-mysql@latest
```

Or use the unified [`sakumock`](../README.md#install) binary: `sakumock database-suite-mysql` accepts the same flags as `sakumock-database-suite-mysql`.

## Usage

```bash
sakumock-database-suite-mysql
```

### Options

| Flag | Env | Default | Description |
|------|-----|---------|-------------|
| `--addr` | `DATABASE_SUITE_MYSQL_LOCALSERVER_ADDR` | `127.0.0.1:18098` | Listen address |
| `--latency` | `DATABASE_SUITE_MYSQL_LATENCY` | `0` | Artificial latency added to every API response (e.g. `500ms`, `2s`) |
| `--rate-limit` | `DATABASE_SUITE_MYSQL_RATE_LIMIT` | `0` | HTTP rate limit shared across all API endpoints (events per `--rate-limit-window`, `0` disables). Excess requests get `429 Too Many Requests` with a `Retry-After` header |
| `--rate-limit-window` | `DATABASE_SUITE_MYSQL_RATE_LIMIT_WINDOW` | `1s` | Window for `--rate-limit` (e.g. `1s`, `1m`) |
| `--state-dir` | `DATABASE_SUITE_MYSQL_STATE_DIR` | (none) | Directory to persist DB services and operations in (`database-suite-mysql.json`), so they survive a restart (see [Persistent State](../README.md#persistent-state)) |
| `--fault` | `DATABASE_SUITE_MYSQL_FAULT` | (none) | Inject faults: `CODE:RATE[:PHASE]`, repeatable (see [Fault Injection](../README.md#fault-injection)) |
| `--debug` | `DATABASE_SUITE_MYSQL_DEBUG` | `false` | Enable debug mode |
| `--tls-cert` | `DATABASE_SUITE_MYSQL_TLS_CERT` | (none) | TLS certificate file; with `--tls-key`, the server serves HTTPS instead of plain HTTP |
| `--tls-key` | `DATABASE_SUITE_MYSQL_TLS_KEY` | (none) | TLS key file (see `--tls-cert`) |

## Use with sacloud-sdk-go

The [sacloud-sdk-go](https://github.com/sacloud/sacloud-sdk-go) `api/database-suite-mysql` client reads the `SAKURA_ENDPOINTS_DATABASE_SUITE_MYSQL` override and uses it as the whole API root URL:

```bash
export SAKURA_ENDPOINTS_DATABASE_SUITE_MYSQL=http://localhost:18098
export SAKURA_ACCESS_TOKEN=dummy
export SAKURA_ACCESS_TOKEN_SECRET=dummy
```

## Library usage

```go
import "github.com/sacloud/sakumock/databasesuitemysql"

// As http.Handler (for custom servers)
handler, err := databasesuitemysql.NewHandler(databasesuitemysql.Config{})
if err != nil {
	log.Fatal(err)
}
defer handler.Close()

// As test server (for integration tests)
srv := databasesuitemysql.NewTestServer(databasesuitemysql.Config{})
defer srv.Close()
fmt.Println(srv.TestURL()) // http://127.0.0.1:<random-port>
```

## API endpoints

| Method | Path | Description |
|--------|------|-------------|
| GET | `/catalog/db-versions` | List the MySQL versions of the catalog |
| GET | `/catalog/instance-types` | List the instance types of the catalog |
| GET | `/database-services` | List DB services |
| POST | `/database-services` | Create a DB service |
| GET | `/database-services/{resource_id}` | Get a DB service |
| DELETE | `/database-services/{resource_id}` | Delete a DB service |
| PATCH | `/database-services/{resource_id}/config` | Change the settings of a DB service |
| PUT | `/database-services/{resource_id}/password` | Change the DB user password |
| POST | `/database-services/{resource_id}/start` | Start a DB service |
| POST | `/database-services/{resource_id}/stop` | Stop a DB service |
| GET | `/database-services/{resource_id}/operations` | List the operations of a DB service |
| GET | `/operations/{resource_id}` | Get an operation |
| GET | `/database-services/{resource_id}/notifications` | List the notifications of a DB service |
| GET | `/announcements` | List announcements |

Mock-only endpoints (`/_sakumock/health`, `/_sakumock/spec-violations`) are listed by `--routes`.

## Behavior

- **Catalog**: one MySQL version (`9.7.4`) and one instance type
  (`4core_8gb_100gb`), the values the published spec uses in its examples.
  What the real service offers is not published, so read the catalog instead
  of hard-coding a value. Creating a DB service with another version or
  instance type is a `400`.
- **Operations complete at once**: the real API accepts a create, start, stop,
  delete or password change with `202` and works on it in the background. The
  mock answers `202` with the operation's SRN in the same way, but the work is
  already done: the operation is `succeeded` and the DB service is in its new
  state by the time the response is sent. The `operating` state and a failed
  operation are never seen.
- **State rules**, as the spec describes them: a new DB service is `running`;
  start needs `stopped`, stop needs `running`; a settings or password change
  needs `running`; delete needs `stopped` (or `failed`) and deletion
  protection off. Anything else is a `409`.
- **Settings change** (`PATCH .../config`) creates no operation and answers
  with an empty `operation_srn`, as in the real API.
- **Deleted DB services** are gone from the list and answer `404`, and so do
  their operations — except the delete operation itself, which stays readable
  through `GET /operations/{resource_id}`.
- **DB user and password** are validated and then dropped: no response returns
  them and there is no database to apply them to.
- **Backup and monitoring** can only be disabled through the API, so every DB
  service reports them as disabled.
- **Notifications and announcements** are always empty lists: nothing in the
  mock raises one. `limit` is still checked (1 to 1000).
- **Identifiers** are UUID v7, and SRNs use the `sakura-is1` location
  (`srnv1:sakura-is1:sakura.database-suite.mysql.database-service:<UUID>`).
  Paths take the UUID, not the whole SRN.
- **Validation**: request bodies are checked against the OpenAPI spec (name
  and password lengths, the DB user pattern, the maintenance window, at least
  one field in a settings change). `additionalProperties: false` is not
  enforced: unknown fields are ignored.
- **Errors** use the spec's shape (`serial`, `error_code`, `error_msg`).
  `serial` is a random value. `error_msg` of a validation failure names the
  offending field, where the real API answers with a generic message.

## Persistent state

With `--state-dir`, DB services and their operations are saved to
`database-suite-mysql.json` and restored at the next start. The catalog is not
persisted: it is built in. The file holds no secrets, since the DB user and
password are never stored.

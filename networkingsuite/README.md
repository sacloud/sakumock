# sakumock/networkingsuite

A Networking Suite (ネットワークスイート) compatible mock server for local
development and testing. It implements the subnet group, subnet, interface
connection and address APIs with in-memory storage, including the address
management rules the service publishes, and the Networking Suite's service
endpoint gateway (SEG) API: gateways, service routes and subnet associations.
No network exists behind it: nothing is routed, no DHCP or DNS forwarder runs,
and a gateway forwards no traffic.

## Install

```bash
go install github.com/sacloud/sakumock/networkingsuite/cmd/sakumock-networkingsuite@latest
```

Or use the unified [`sakumock`](../README.md#install) binary: `sakumock networking-suite` accepts the same flags as `sakumock-networkingsuite`.

## Usage

```bash
sakumock-networkingsuite
```

### Options

| Flag | Env | Default | Description |
|------|-----|---------|-------------|
| `--addr` | `NETWORKING_SUITE_LOCALSERVER_ADDR` | `127.0.0.1:18096` | Listen address |
| `--latency` | `NETWORKING_SUITE_LATENCY` | `0` | Artificial latency added to every API response (e.g. `500ms`, `2s`) |
| `--rate-limit` | `NETWORKING_SUITE_RATE_LIMIT` | `0` | HTTP rate limit (events per `--rate-limit-window`, `0` disables), counted separately for the Networking Suite API and the SEG API. Excess requests get `429 Too Many Requests` with a `Retry-After` header |
| `--rate-limit-window` | `NETWORKING_SUITE_RATE_LIMIT_WINDOW` | `1s` | Window for `--rate-limit` (e.g. `1s`, `1m`) |
| `--state-dir` | `NETWORKING_SUITE_STATE_DIR` | (none) | Directory to persist the subnet groups, subnets, interface connections, addresses, gateways, service routes and subnet associations in (`networking-suite.json`), so they survive a restart (see [Persistent State](../README.md#persistent-state)). Everything the mock holds is saved; the file contains no secrets |
| `--fault` | `NETWORKING_SUITE_FAULT` | (none) | Inject faults: `CODE:RATE[:PHASE]`, repeatable (see [Fault Injection](../README.md#fault-injection)) |
| `--debug` | `NETWORKING_SUITE_DEBUG` | `false` | Enable debug mode |
| `--tls-cert` | `NETWORKING_SUITE_TLS_CERT` | (none) | TLS certificate file; with `--tls-key`, the server serves HTTPS instead of plain HTTP |
| `--tls-key` | `NETWORKING_SUITE_TLS_KEY` | (none) | TLS key file (see `--tls-cert`) |

## Use with sacloud-sdk-go

The [sacloud-sdk-go](https://github.com/sacloud/sacloud-sdk-go) `api/networking-suite` client reads the `SAKURA_ENDPOINTS_NETWORKING_SUITE` override and calls the spec's paths (`/networking-suite/subnet-groups`, ...) on it:

```bash
export SAKURA_ENDPOINTS_NETWORKING_SUITE=http://localhost:18096
export SAKURA_ACCESS_TOKEN=dummy
export SAKURA_ACCESS_TOKEN_SECRET=dummy
```

The real endpoint carries the zone in its URL (`.../cloud/zone/is1c/api/cloud/1.1/`); with the override set the client sends no zone at all, so the mock takes regions and zones from the request bodies (`Region.Code`, `Zone.Code`) and serves every zone from one endpoint.

The service endpoint gateway API is a separate API with a client of its own, `api/networking-suite-seg`, which reads `SAKURA_ENDPOINTS_NETWORKING_SUITE_SEG`. The mock serves both APIs on the same address, since a gateway refers to the subnet groups, subnets and addresses of the other:

```bash
export SAKURA_ENDPOINTS_NETWORKING_SUITE_SEG=http://localhost:18096
```

The Terraform provider (`sakura_networking_suite_subnet_group`, `sakura_networking_suite_subnet`, `sakura_networking_suite_interface_connection`, `sakura_networking_suite_address`, and `sakura_networking_suite_seg_gateway`, `sakura_networking_suite_seg_service_route`, `sakura_networking_suite_seg_subnet_association` with the `sakura_networking_suite_seg_service_access_profile` data source) uses the same clients and overrides. `sakura_networking_suite_seg_subnet_association` sends the provider's default zone unless its `zone` is set to the subnet's.

## Library usage

```go
import "github.com/sacloud/sakumock/networkingsuite"

// As http.Handler (for custom servers)
handler, err := networkingsuite.NewHandler(networkingsuite.Config{})
if err != nil {
	log.Fatal(err)
}
defer handler.Close()

// As test server (for integration tests)
srv := networkingsuite.NewTestServer(networkingsuite.Config{})
defer srv.Close()
fmt.Println(srv.TestURL()) // http://127.0.0.1:<random-port>
```

## API endpoints

| Method | Path | Description |
|--------|------|-------------|
| POST | `/networking-suite/subnet-groups` | Create a subnet group |
| GET | `/networking-suite/subnet-groups` | List subnet groups |
| GET | `/networking-suite/subnet-groups/{subnetgroupid}` | Get a subnet group |
| PUT | `/networking-suite/subnet-groups/{subnetgroupid}` | Update a subnet group's name and description |
| DELETE | `/networking-suite/subnet-groups/{subnetgroupid}` | Delete a subnet group |
| POST | `/networking-suite/subnets` | Create a subnet in a subnet group |
| GET | `/networking-suite/subnets` | List the subnets of a subnet group (`?subnetGroupSRN=`) |
| GET | `/networking-suite/subnets/{subnetid}` | Get a subnet |
| PUT | `/networking-suite/subnets/{subnetid}` | Update a subnet's name and description |
| DELETE | `/networking-suite/subnets/{subnetid}` | Delete a subnet |
| POST | `/networking-suite/interface-connections` | Connect a server NIC to a subnet |
| DELETE | `/networking-suite/interface-connections/{interfaceconnectionid}` | Disconnect a server NIC from its subnet |
| POST | `/networking-suite/addresses` | Create a service endpoint gateway address in a subnet |
| GET | `/networking-suite/addresses` | List the addresses assigned in a subnet (`?subnetSRN=`, `?interfaceConnectionSRN=`) |
| GET | `/networking-suite/addresses/{addressid}` | Get an address |
| DELETE | `/networking-suite/addresses/{addressid}` | Delete a service endpoint gateway address |

Service endpoint gateway API (`SAKURA_ENDPOINTS_NETWORKING_SUITE_SEG`):

| Method | Path | Description |
|--------|------|-------------|
| POST | `/service-endpoint-gateway/gateways` | Create a service endpoint gateway in a subnet group |
| GET | `/service-endpoint-gateway/gateways` | List gateways |
| GET | `/service-endpoint-gateway/gateways/{gateway_id}` | Get a gateway |
| PUT | `/service-endpoint-gateway/gateways/{gateway_id}` | Update a gateway's name and description |
| DELETE | `/service-endpoint-gateway/gateways/{gateway_id}` | Delete a gateway |
| GET | `/service-endpoint-gateway/service-access-profiles` | List the services a gateway can route to |
| POST | `/service-endpoint-gateway/service-routes` | Create a service route on a gateway |
| GET | `/service-endpoint-gateway/service-routes` | List service routes (`?gateway_srn=`) |
| GET | `/service-endpoint-gateway/service-routes/{service_route_id}` | Get a service route |
| PUT | `/service-endpoint-gateway/service-routes/{service_route_id}` | Update a service route's rule |
| DELETE | `/service-endpoint-gateway/service-routes/{service_route_id}` | Delete a service route |
| POST | `/service-endpoint-gateway/subnet-associations` | Associate a gateway with a subnet |
| GET | `/service-endpoint-gateway/subnet-associations` | List subnet associations (`?gateway_srn=`) |
| GET | `/service-endpoint-gateway/subnet-associations/{subnet_association_id}` | Get a subnet association |
| DELETE | `/service-endpoint-gateway/subnet-associations/{subnet_association_id}` | Delete a subnet association |

Resources are named by their SRN, `srnv1:sakura-<zone or region>:<resource type>:<id>`
(e.g. `srnv1:sakura-is1c:sakura.networking-suite.subnet:912345678901`); the
`{...id}` path parameters take the last field. A reference to another resource
must be its full SRN: a malformed one, or one of another resource type,
answers `400`, and one naming no existing resource (a wrong location
included) answers `404`. (The SEG API differs; see below.)

The address rules are those of the
[manual](https://manual.sakura.ad.jp/cloud/network/networking-suite/about.html):

- **Subnet groups** are region-scoped. `IPv4AddressRangeCIDR` must be a
  network address, between `/16` and `/28`, within `10.0.0.0/8`,
  `172.16.0.0/12`, `192.168.0.0/16` or `100.64.0.0/10` (`400` otherwise). Two
  subnet groups may use the same range: each is a network of its own. A subnet
  group that still has subnets cannot be deleted (`409`).
- **Subnets** are zone-scoped. The range must be between `/16` and `/28` and
  lie within the subnet group's (`400`), and must not overlap another subnet
  of the same group (`409`). The zone must belong to the group's region
  (`400`). A subnet with a NIC connected cannot be deleted (`409`).
- **Interface connections** connect a server NIC (`sakura.iaas.interface`) to
  a subnet of the same zone (`400` otherwise) and assign it an ephemeral
  address: `EphemeralIPv4Address` when given, the lowest free address
  otherwise. A NIC connects once (`409` for a second connection). Deleting the
  connection releases the address.
- **Addresses** are the ephemeral addresses of the interface connections
  (`EPHEMERAL_ADDRESS`) and the ones created through the API
  (`SERVICE_ENDPOINT_GATEWAY_ADDRESS`). The first four addresses and the last
  one of a subnet are reserved (`400`); an address already assigned, or a
  subnet with no free address left, answers `409`. Only a
  `SERVICE_ENDPOINT_GATEWAY_ADDRESS` can be deleted (`409` for an ephemeral
  one).

Where the mock differs from the real service, by its own choice:

- **Zones and regions are not checked against the ones the service is offered
  in.** Any code is accepted, as long as a subnet's zone is its group's region
  plus one letter (`is1c` in `is1`), so the mock keeps working as zones are
  added.
- **The published limits are not applied** (3 subnet groups per region, 10
  subnets per subnet group, 120 NICs per subnet): they can be raised on
  request in the real service.
- **NICs are not looked up.** The mock has no IaaS API, so any interface SRN
  is accepted, and a connection can be deleted at any time (the real service
  requires the server to be stopped).
- **Deleting a subnet removes the service endpoint gateway addresses created
  in it**; the spec only says that no NIC may be connected.
- **Lists are not paginated**: the spec declares no paging parameter, so every
  item is returned with `From: 0` and `Total` equal to `Count`.
- **Error statuses and codes.** The spec declares the error body
  (`{"serial", "error_code", "error_msg"}`) but neither the statuses nor the
  codes. The mock answers `400`, `404` and `409` as described above;
  `error_code` is the status text in snake case (`bad_request`, `not_found`,
  `conflict`), `serial` a random identifier, and the reason is in `error_msg`.

Request bodies are validated against the spec (required fields, the
`AddressType` and `IPVersion` enums).

### Service endpoint gateway (SEG)

The limits are those of the
[manual](https://manual.sakura.ad.jp/cloud/network/nws-seg/spec.html) and the
API spec:

- **Gateways** are region-scoped and belong to a subnet group of the same
  region; a subnet group has at most 3 (`409`, `Gateway limit exceeded`). A
  gateway that still has a service route or a subnet association cannot be
  deleted (`409`, `Resource in use`).
- **Service access profiles** are the services a gateway can route to. The
  real service registers one for every Database Suite instance of the
  account; the mock lists one fixed profile, the example of the API spec
  (`db-suite-987654321098-ssjpuqju`, region `is1`, TCP 3306 and 13306). It is
  not connected to the Database Suite MySQL mock.
- **Service routes** route a gateway to a service access profile of the same
  region and gateway class. A gateway has at most 1 (`409`, `Service route
  limit exceeded`).
- **Subnet associations** create the gateway's endpoint in a subnet of its
  subnet group, at a `SERVICE_ENDPOINT_GATEWAY_ADDRESS` of that subnet;
  `zone` must be the subnet's. A gateway has at most 4, at most 2 per zone
  (`409`, `Subnet association limit exceeded`), and a subnet at most 1 (`409`,
  `Subnet association subnet limit exceeded`). `active_service_routes` lists
  the gateway's service routes.
- **The Networking Suite API protects what a gateway uses**: a subnet group
  with a gateway, a subnet with a subnet association, and the address of a
  subnet association cannot be deleted (`409`).
- **Lists** are paged by `limit` (1 to 100) and `cursor` (the previous
  page's `next_cursor`), oldest first.
- **Errors** are RFC 7807 problem details (`application/problem+json`) with
  the `code` and `title` of the spec's error table; a `400` for a wrong field
  names it in `errors`.

Where the mock differs from the real service, by its own choice:

- **Creation and deletion complete within the request.** A gateway and a
  subnet association are `..._STATUS_CREATED` at once, and a deleted one is
  gone at once; the `CREATING`, `DELETING` and `FAILED` statuses never appear.
- **A reference to a missing resource answers `400`, not `404`**: the spec
  declares no `404` for the operations that take references in their body.
  The `gateway_srn` list filter naming no gateway matches nothing.
- **Zones are not checked** against the ones the service is offered in
  (Ishikari zone 1 only, for now) or against a profile's
  `available_zone_codes`.
- **`PUT` on a gateway replaces the description**: omitting it clears it.
- **The page size without `limit` is 100**; the spec leaves the default open.
- **Statuses the spec's error table does not list** (`429` from
  `--rate-limit`, `501`, an injected fault) follow its pattern: code
  `NWSSEG-<status>-0001` and the status text as the title.

## Mock-only endpoints

Endpoints under `/_sakumock/` do not exist in the real SAKURA Cloud API; they observe the mock itself. They are never rate-limited, fault-injected, or delayed by `--latency`.

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/_sakumock/interface-connections` | List every interface connection with its NIC and subnet (`{"InterfaceConnections":[{"SRN","EphemeralIPv4Address","Interface":{"SRN"},"Subnet":{"SRN"}}]}`); the real API can create and delete a connection but not list or read one |
| `GET` | `/_sakumock/health` | Liveness check (`{"status":"ok"}`) |
| `GET` | `/_sakumock/spec-violations` | List responses that diverged from the OpenAPI spec |
| `DELETE` | `/_sakumock/spec-violations` | Clear the recorded violations |

Every handler response is validated against the OpenAPI spec (status code declared, JSON body matching the response schema). A violation never alters the response the client receives: it is logged at `WARN` level and recorded — deduplicated with a count — for inspection. An empty list after exercising the endpoints you care about means the mock's responses conform to the spec.

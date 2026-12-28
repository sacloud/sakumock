# Changelog

## [v0.18.0](https://github.com/sacloud/sakumock/compare/v0.17.0...v0.18.0) - 2026-12-28

### 🚀 New Features
- Update sacloud-sdk-go to v0.11.0 and follow the API Gateway spec 2.2.0 by @fujiwara in https://github.com/sacloud/sakumock/pull/316
### Other Changes
- Generate P-384 keys for --tls-auto by @fujiwara in https://github.com/sacloud/sakumock/pull/300
- apigw: answer route authorization as the real API does by @fujiwara in https://github.com/sacloud/sakumock/pull/309
- Add the Simple AI mock service by @fujiwara in https://github.com/sacloud/sakumock/pull/310
- Add the Database Suite MySQL mock by @fujiwara in https://github.com/sacloud/sakumock/pull/322
- networkingsuite: add the service endpoint gateway (SEG) API by @fujiwara in https://github.com/sacloud/sakumock/pull/323

## [v0.17.0](https://github.com/sacloud/sakumock/compare/v0.16.1...v0.17.0) - 2026-12-07

### 🚀 New Features
- Add the Networking Suite mock (networkingsuite) by @fujiwara in https://github.com/sacloud/sakumock/pull/290
### Other Changes
- Reject log records without any timestamp on the ingest data plane by @fujiwara in https://github.com/sacloud/sakumock/pull/291
- Update dependencies by @fujiwara in https://github.com/sacloud/sakumock/pull/299

## [v0.16.1](https://github.com/sacloud/sakumock/compare/v0.16.0...v0.16.1) - 2026-12-02

### Other Changes
- Add --data-plane-fault for in-process data planes by @fujiwara in https://github.com/sacloud/sakumock/pull/288

## [v0.16.0](https://github.com/sacloud/sakumock/compare/v0.15.1...v0.16.0) - 2026-12-01

### 🚀 New Features
- deps: update sacloud-sdk-go to v0.8.0 by @fujiwara in https://github.com/sacloud/sakumock/pull/276
- monitoringsuite: apply the product's ingest limits to the data plane by @fujiwara in https://github.com/sacloud/sakumock/pull/286
### Other Changes
- Follow terraform-provider-sakura v3.16.0 by @fujiwara in https://github.com/sacloud/sakumock/pull/278
- eventbus: follow portal OpenAPI 1.1.1 by @fujiwara in https://github.com/sacloud/sakumock/pull/280
- build(deps): Bump Go modules and GitHub Actions by @fujiwara in https://github.com/sacloud/sakumock/pull/287

## [v0.15.1](https://github.com/sacloud/sakumock/compare/v0.15.0...v0.15.1) - 2026-11-24

### Other Changes
- Add --data-plane-rate-limit for in-process data planes by @fujiwara in https://github.com/sacloud/sakumock/pull/274

## [v0.15.0](https://github.com/sacloud/sakumock/compare/v0.14.0...v0.15.0) - 2026-11-19

### 🚀 New Features
- Answer 501 for spec operations the mock does not implement by @fujiwara in https://github.com/sacloud/sakumock/pull/246
- apprundedicated: provide reserved environment variables to data-plane containers by @fujiwara in https://github.com/sacloud/sakumock/pull/249
- Persist service state across restarts with --state-dir by @fujiwara in https://github.com/sacloud/sakumock/pull/251
- env: write the client settings as an SDK profile with --profile-dir by @fujiwara in https://github.com/sacloud/sakumock/pull/253
- Serve HTTPS with a generated certificate (--tls-auto) by @fujiwara in https://github.com/sacloud/sakumock/pull/262
- all: write the SDK profile at startup with --profile-dir by @fujiwara in https://github.com/sacloud/sakumock/pull/263
### Other Changes
- docs: move to beta and deprecate --per-service-ports by @fujiwara in https://github.com/sacloud/sakumock/pull/248
- docs: add tasklist for migrating to the standard uuid package by @fujiwara in https://github.com/sacloud/sakumock/pull/250
- build(deps): Combine pending Dependabot updates by @fujiwara in https://github.com/sacloud/sakumock/pull/252
- deps: update sacloud-sdk-go to v0.7.0 by @fujiwara in https://github.com/sacloud/sakumock/pull/261
- test/terraform: bump sacloud/sakura to 3.15.2 by @fujiwara in https://github.com/sacloud/sakumock/pull/264
- workflows: return Name and Count from /workflows/suggest by @fujiwara in https://github.com/sacloud/sakumock/pull/266
- Fail the tests when a spec route is never answered successfully by @fujiwara in https://github.com/sacloud/sakumock/pull/268
- apprundedicated: accept a cluster without ports by @fujiwara in https://github.com/sacloud/sakumock/pull/269

## [v0.14.0](https://github.com/sacloud/sakumock/compare/v0.13.0...v0.14.0) - 2026-11-07

### 🚀 New Features
- Add /_sakumock/health and sakumock healthcheck by @fujiwara in https://github.com/sacloud/sakumock/pull/216
- Follow the portal OpenAPI specs in every service by @fujiwara in https://github.com/sacloud/sakumock/pull/221
- Bump sacloud-sdk-go to v0.5.0 by @fujiwara in https://github.com/sacloud/sakumock/pull/226
- Add the Security Control API mock service by @fujiwara in https://github.com/sacloud/sakumock/pull/234
- Follow portal OpenAPI spec updates (KMS instant-delete abolition) by @fujiwara in https://github.com/sacloud/sakumock/pull/239
### 📦 Dependency Updates
- build(deps): Bump docker/login-action from 4.6.0 to 4.7.0 by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/224
- build(deps): Bump modernc.org/sqlite from 1.48.1 to 1.61.0 by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/225
### Other Changes
- Track OpenAPI drift from the SAKURA Cloud API portal by @fujiwara in https://github.com/sacloud/sakumock/pull/218
- Fetch KMS, CloudHSM and SecretManager specs from the portal by @fujiwara in https://github.com/sacloud/sakumock/pull/219
- Bump dependencies by @fujiwara in https://github.com/sacloud/sakumock/pull/222
- Bump sacloud-sdk-go to v0.4.0 by @fujiwara in https://github.com/sacloud/sakumock/pull/223
- genvalidate: validate discriminated oneOf by @fujiwara in https://github.com/sacloud/sakumock/pull/235
- Bump dependencies (2026-11-06) by @fujiwara in https://github.com/sacloud/sakumock/pull/237

## [v0.13.0](https://github.com/sacloud/sakumock/compare/v0.12.0...v0.13.0) - 2026-10-06

### 🚀 New Features
- Serve every control plane on one port by default by @fujiwara in https://github.com/sacloud/sakumock/pull/201
- Add --data-plane-latency and exempt /_sakumock/ from --latency by @fujiwara in https://github.com/sacloud/sakumock/pull/213

## [v0.12.0](https://github.com/sacloud/sakumock/compare/v0.11.0...v0.12.0) - 2026-09-30

### 🚀 New Features
- Update sacloud-sdk-go to v0.3.0 by @fujiwara in https://github.com/sacloud/sakumock/pull/189
### 📦 Dependency Updates
- build(deps): Bump google.golang.org/grpc from 1.83.1 to 1.83.2 by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/182
- build(deps): update OpenTelemetry trace exporters to v1.45.0 by @fujiwara in https://github.com/sacloud/sakumock/pull/187
- build(deps): Bump actions/checkout from 6.0.2 to 7.0.1 by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/195
- build(deps): Bump Songmu/tagpr from 1.19.0 to 1.21.0 by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/194
- build(deps): Bump hashicorp/setup-terraform from 3.1.2 to 4.0.1 by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/193
- build(deps): Bump docker/setup-buildx-action from 4.1.0 to 4.4.1 by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/192
- build(deps): Bump docker/setup-qemu-action from 4.1.0 to 4.4.0 by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/191
- build(deps): Bump the opentelemetry group with 6 updates by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/196
- build(deps): Bump github.com/aws/aws-sdk-go-v2/service/s3 from 1.103.3 to 1.113.4 by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/197
- build(deps): Bump google.golang.org/grpc from 1.83.2 to 1.84.0 by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/200
- build(deps): Bump github.com/alecthomas/kong from 1.15.0 to 1.16.1 by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/199
- build(deps): Bump github.com/coreos/go-oidc/v3 from 3.19.0 to 3.21.0 by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/198
### Other Changes
- Rename CLAUDE.md to AGENTS.md by @fujiwara in https://github.com/sacloud/sakumock/pull/188
- Pin the Terraform provider and enable Dependabot version updates by @fujiwara in https://github.com/sacloud/sakumock/pull/190

## [v0.11.0](https://github.com/sacloud/sakumock/compare/v0.10.0...v0.11.0) - 2026-09-07
### 🚀 New Features
- apprun: follow OpenAPI v1.5.0 (component secrets) on sacloud-sdk-go v0.2.0 by @fujiwara in https://github.com/sacloud/sakumock/pull/180

## [v0.10.0](https://github.com/sacloud/sakumock/compare/v0.9.1...v0.10.0) - 2026-09-03
### 🚀 New Features
- Embed documentation in the binary and add a docs subcommand by @fujiwara in https://github.com/sacloud/sakumock/pull/175
### 📦 Dependency Updates
- build(deps): Bump google.golang.org/grpc from 1.82.1 to 1.83.1 by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/176
### Other Changes
- ci: test on Go 1.26 and 1.27 by @fujiwara in https://github.com/sacloud/sakumock/pull/178
- Slim down CLAUDE.md by @fujiwara in https://github.com/sacloud/sakumock/pull/179

## [v0.9.1](https://github.com/sacloud/sakumock/compare/v0.9.0...v0.9.1) - 2026-08-25
### Other Changes
- kms: deterministic key rotation and --key ID=SECRET@N by @fujiwara in https://github.com/sacloud/sakumock/pull/173

## [v0.9.0](https://github.com/sacloud/sakumock/compare/v0.8.0...v0.9.0) - 2026-08-22
### 🚀 New Features
- Add seg (Service Endpoint Gateway) mock service by @tokuhirom in https://github.com/sacloud/sakumock/pull/166
- addon: add the Add-on API mock service by @tokuhirom in https://github.com/sacloud/sakumock/pull/167
- kms: add --key to pre-create keys with fixed ID and key material by @fujiwara in https://github.com/sacloud/sakumock/pull/171
### 📦 Dependency Updates
- Bump sacloud-sdk-go to v0.1.0 by @fujiwara in https://github.com/sacloud/sakumock/pull/170
### Other Changes
- Review comments: drop the redundant ones, document the public API by @fujiwara in https://github.com/sacloud/sakumock/pull/163
- objectstorage: enforce access key quotas (root and permission) by @fujiwara in https://github.com/sacloud/sakumock/pull/165
- CLAUDE.md: how to check what the Terraform provider exposes by @tokuhirom in https://github.com/sacloud/sakumock/pull/168
- Return "" from TestURL on a listener-less server instead of panicking by @fujiwara in https://github.com/sacloud/sakumock/pull/169
- Categorize auto-generated release notes by label by @fujiwara in https://github.com/sacloud/sakumock/pull/172

## [v0.8.0](https://github.com/sacloud/sakumock/compare/v0.7.2...v0.8.0) - 2026-08-13
- objectstorage: authenticate control-plane access keys on the S3 data plane by @fujiwara in https://github.com/sacloud/sakumock/pull/153
- iam: validate responses against the OpenAPI spec and fix service policy endpoints by @fujiwara in https://github.com/sacloud/sakumock/pull/155
- core: share spec-violation inspection routes; roll response validation out to kms by @fujiwara in https://github.com/sacloud/sakumock/pull/156
- Roll response validation out to all remaining services by @fujiwara in https://github.com/sacloud/sakumock/pull/157
- simplenotification: implement history, sources, status, and routing reorder by @fujiwara in https://github.com/sacloud/sakumock/pull/159
- Add CloudHSM mock service by @tokuhirom in https://github.com/sacloud/sakumock/pull/158
- workflows: omit MonthAppliedPlan when unsubscribed by @fujiwara in https://github.com/sacloud/sakumock/pull/160
- apprun: order listings by creation sequence, not timestamp alone by @fujiwara in https://github.com/sacloud/sakumock/pull/161
- iam: back the two-factor endpoints with real state by @fujiwara in https://github.com/sacloud/sakumock/pull/162

## [v0.7.2](https://github.com/sacloud/sakumock/compare/v0.7.1...v0.7.2) - 2026-08-04
- Update sacloud-sdk-go to v0.0.1 by @fujiwara in https://github.com/sacloud/sakumock/pull/149
- build(deps): Bump google.golang.org/grpc from 1.81.1 to 1.82.1 by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/150

## [v0.7.1](https://github.com/sacloud/sakumock/compare/v0.7.0...v0.7.1) - 2026-07-20
- Fix Windows compatibility issues by @fujiwara in https://github.com/sacloud/sakumock/pull/146
- feat: fault injection by @fujiwara in https://github.com/sacloud/sakumock/pull/148

## [v0.7.0](https://github.com/sacloud/sakumock/compare/v0.6.0...v0.7.0) - 2026-07-04
- Generate request-body validation from OpenAPI specs by @fujiwara in https://github.com/sacloud/sakumock/pull/128
- Roll out generated spec-derived validation to six services by @fujiwara in https://github.com/sacloud/sakumock/pull/130
- Roll out generated spec-derived validation to the remaining four services by @fujiwara in https://github.com/sacloud/sakumock/pull/131
- Keep empty-string guards for identifiers the spec gives no minLength by @fujiwara in https://github.com/sacloud/sakumock/pull/132
- Declare no-minLength spec gaps via core.WithNonEmpty overrides by @fujiwara in https://github.com/sacloud/sakumock/pull/133
- feat(apigw): add API Gateway mock service (control plane) by @fujiwara in https://github.com/sacloud/sakumock/pull/134
- feat(apigw): add the gateway data plane by @fujiwara in https://github.com/sacloud/sakumock/pull/136
- build(deps): Bump golang.org/x/net from 0.54.0 to 0.55.0 by @dependabot[bot] in https://github.com/sacloud/sakumock/pull/135
- feat(apigw): enforce data-plane authentication, group ACL, and IP restriction by @fujiwara in https://github.com/sacloud/sakumock/pull/137
- feat(core): log the error reason on 4xx/5xx responses in every service by @fujiwara in https://github.com/sacloud/sakumock/pull/138
- feat(apigw): validate OIDC Bearer tokens on the data plane by @fujiwara in https://github.com/sacloud/sakumock/pull/139
- feat(apigw): support the OIDC authorization code flow with sessions by @fujiwara in https://github.com/sacloud/sakumock/pull/140
- feat(apigw): apply request/response transformations on the data plane by @fujiwara in https://github.com/sacloud/sakumock/pull/141
- feat(apigw): serve object storage backends on the data plane by @fujiwara in https://github.com/sacloud/sakumock/pull/142
- feat(apigw): enforce corsConfig on the data plane by @fujiwara in https://github.com/sacloud/sakumock/pull/143
- chore: drop what-only comments and fix two stale ones by @fujiwara in https://github.com/sacloud/sakumock/pull/144
- feat: OpenTelemetry trace support by @fujiwara in https://github.com/sacloud/sakumock/pull/145

## [v0.6.0](https://github.com/sacloud/sakumock/compare/v0.5.2...v0.6.0) - 2026-06-28
- feat: add Workflows service mock (control plane) by @fujiwara in https://github.com/sacloud/sakumock/pull/119
- feat: add Workflows data plane (Runbook execution engine) by @fujiwara in https://github.com/sacloud/sakumock/pull/121
- docs: add workflows service to root README by @fujiwara in https://github.com/sacloud/sakumock/pull/122
- feat: add service link (EventBus → SimpleMQ / SimpleNotification) by @fujiwara in https://github.com/sacloud/sakumock/pull/123
- docs(eventbus): add service link section by @fujiwara in https://github.com/sacloud/sakumock/pull/125
- feat: add InspectionClient for mock-only endpoints by @fujiwara in https://github.com/sacloud/sakumock/pull/126
- docs: update READMEs to match implemented endpoints by @fujiwara in https://github.com/sacloud/sakumock/pull/127

## [v0.5.2](https://github.com/sacloud/sakumock/compare/v0.5.1...v0.5.2) - 2026-06-20
- fix(apprun): use correct status enum value UnHealthy by @fujiwara in https://github.com/sacloud/sakumock/pull/117

## [v0.5.1](https://github.com/sacloud/sakumock/compare/v0.5.0...v0.5.1) - 2026-06-20
- fix(apprundedicated): pass cmd to docker run by @fujiwara in https://github.com/sacloud/sakumock/pull/115
- fix(dataplane): bundle Docker CLI for AppRun data planes by @fujiwara in https://github.com/sacloud/sakumock/pull/114

## [v0.5.0](https://github.com/sacloud/sakumock/compare/v0.4.0...v0.5.0) - 2026-06-20
- feat(iam): add IAM mock service by @fujiwara in https://github.com/sacloud/sakumock/pull/105
- refactor: consolidate JSON/time helpers into core by @fujiwara in https://github.com/sacloud/sakumock/pull/107
- add .gitignore by @fujiwara in https://github.com/sacloud/sakumock/pull/108
- feat: add AppRun mock service by @fujiwara in https://github.com/sacloud/sakumock/pull/109
- docs(iam): add README by @fujiwara in https://github.com/sacloud/sakumock/pull/110
- feat(apprundedicated): add AppRun Dedicated mock service by @fujiwara in https://github.com/sacloud/sakumock/pull/111
- refactor(terraform): split main.tf into per-service files by @fujiwara in https://github.com/sacloud/sakumock/pull/112
- refactor(core): use time-based IDGenerator default base by @fujiwara in https://github.com/sacloud/sakumock/pull/113

## [v0.4.0](https://github.com/sacloud/sakumock/compare/v0.3.0...v0.4.0) - 2026-06-14
- Add eventbus mock service by @fujiwara in https://github.com/sacloud/sakumock/pull/96
- Add object storage mock service by @fujiwara in https://github.com/sacloud/sakumock/pull/98
- Add `sakumock env --export` by @fujiwara in https://github.com/sacloud/sakumock/pull/99
- Add a versitygw-bundled image with the data plane enabled by @fujiwara in https://github.com/sacloud/sakumock/pull/100
- Add an optional telemetry data plane to monitoringsuite by @fujiwara in https://github.com/sacloud/sakumock/pull/101
- Add a common TLS option for all control planes and data planes by @fujiwara in https://github.com/sacloud/sakumock/pull/102
- Enable the Monitoring Suite data plane in the dataplane image by @fujiwara in https://github.com/sacloud/sakumock/pull/103
- feat(eventbus): fire schedules and triggers via a data plane by @fujiwara in https://github.com/sacloud/sakumock/pull/104

## [v0.3.0](https://github.com/sacloud/sakumock/compare/v0.2.1...v0.3.0) - 2026-06-12
- Add Monitoring Suite mock service by @fujiwara in https://github.com/sacloud/sakumock/pull/82
- Tag every log line with the originating service name by @fujiwara in https://github.com/sacloud/sakumock/pull/85
- Add root/test-terraform Makefiles and refresh README by @fujiwara in https://github.com/sacloud/sakumock/pull/91
- Consolidate into a single Go module by @fujiwara in https://github.com/sacloud/sakumock/pull/94
- Migrate to sacloud-sdk-go and consolidate into a single Go module by @fujiwara in https://github.com/sacloud/sakumock/pull/93
- Provide a multi-platform container image on ghcr.io by @fujiwara in https://github.com/sacloud/sakumock/pull/95

## [v0.2.1](https://github.com/sacloud/sakumock/compare/v0.2.0...v0.2.1) - 2026-06-06
- ci: publish releases via a draft so assets attach under immutable releases by @fujiwara in https://github.com/sacloud/sakumock/pull/80

## [v0.2.0](https://github.com/sacloud/sakumock/compare/v0.1.0...v0.2.0) - 2026-06-06
- Update GitHub Actions to latest pinned versions by @fujiwara in https://github.com/sacloud/sakumock/pull/64
- Let tagpr create the GitHub Release with generated notes by @fujiwara in https://github.com/sacloud/sakumock/pull/66
- simplemq: implement control plane API by @fujiwara in https://github.com/sacloud/sakumock/pull/67
- core: add shared IDGenerator for control-plane resource IDs by @fujiwara in https://github.com/sacloud/sakumock/pull/69
- Add "sakumock all" with one-process startup and config file by @fujiwara in https://github.com/sacloud/sakumock/pull/72
- Verify the suite works with Terraform end-to-end (all 4 services) by @fujiwara in https://github.com/sacloud/sakumock/pull/75
- Share the SAKURA standard error envelope as core.StandardError by @fujiwara in https://github.com/sacloud/sakumock/pull/76
- all: share one ID generator across services for globally-unique IDs by @fujiwara in https://github.com/sacloud/sakumock/pull/77
- chore: bump core dependency to v0.0.4 in all services by @fujiwara in https://github.com/sacloud/sakumock/pull/78
- chore: bump service dependencies to their latest releases by @fujiwara in https://github.com/sacloud/sakumock/pull/79

## [v0.0.5](https://github.com/sacloud/sakumock/compare/simplenotification/v0.0.4...simplenotification/v0.0.5) - 2026-06-06
- Pin root module to released service versions by @fujiwara in https://github.com/sacloud/sakumock/pull/61
- Run tagpr only for modules changed in the push by @fujiwara in https://github.com/sacloud/sakumock/pull/63
- Update GitHub Actions to latest pinned versions by @fujiwara in https://github.com/sacloud/sakumock/pull/64
- Let tagpr create the GitHub Release with generated notes by @fujiwara in https://github.com/sacloud/sakumock/pull/66
- simplemq: implement control plane API by @fujiwara in https://github.com/sacloud/sakumock/pull/67
- core: add shared IDGenerator for control-plane resource IDs by @fujiwara in https://github.com/sacloud/sakumock/pull/69
- Add "sakumock all" with one-process startup and config file by @fujiwara in https://github.com/sacloud/sakumock/pull/72
- Verify the suite works with Terraform end-to-end (all 4 services) by @fujiwara in https://github.com/sacloud/sakumock/pull/75
- Share the SAKURA standard error envelope as core.StandardError by @fujiwara in https://github.com/sacloud/sakumock/pull/76
- all: share one ID generator across services for globally-unique IDs by @fujiwara in https://github.com/sacloud/sakumock/pull/77
- chore: bump core dependency to v0.0.4 in all services by @fujiwara in https://github.com/sacloud/sakumock/pull/78

## [v0.0.4](https://github.com/sacloud/sakumock/compare/core/v0.0.3...core/v0.0.4) - 2026-06-06
- Pin root module to released service versions by @fujiwara in https://github.com/sacloud/sakumock/pull/61
- Run tagpr only for modules changed in the push by @fujiwara in https://github.com/sacloud/sakumock/pull/63
- Update GitHub Actions to latest pinned versions by @fujiwara in https://github.com/sacloud/sakumock/pull/64
- Let tagpr create the GitHub Release with generated notes by @fujiwara in https://github.com/sacloud/sakumock/pull/66
- simplemq: implement control plane API by @fujiwara in https://github.com/sacloud/sakumock/pull/67
- core: add shared IDGenerator for control-plane resource IDs by @fujiwara in https://github.com/sacloud/sakumock/pull/69
- Add "sakumock all" with one-process startup and config file by @fujiwara in https://github.com/sacloud/sakumock/pull/72
- Verify the suite works with Terraform end-to-end (all 4 services) by @fujiwara in https://github.com/sacloud/sakumock/pull/75
- Share the SAKURA standard error envelope as core.StandardError by @fujiwara in https://github.com/sacloud/sakumock/pull/76
- all: share one ID generator across services for globally-unique IDs by @fujiwara in https://github.com/sacloud/sakumock/pull/77

## [v0.1.0](https://github.com/sacloud/sakumock/compare/v0.0.1...v0.1.0) - 2026-05-29
- Add --routes flag to list supported HTTP endpoints by @fujiwara in https://github.com/sacloud/sakumock/pull/27
- Move per-module tagpr configs into each subdirectory by @fujiwara in https://github.com/sacloud/sakumock/pull/29
- Pin services to released core v0.0.1 by @fujiwara in https://github.com/sacloud/sakumock/pull/32
- [kms] Release for v0.0.3 by @github-actions[bot] in https://github.com/sacloud/sakumock/pull/20
- Add HTTP rate limit option to all services by @fujiwara in https://github.com/sacloud/sakumock/pull/38
- bump core to v0.0.2 by @fujiwara in https://github.com/sacloud/sakumock/pull/45
- Add unified sakumock binary with per-service subcommands by @fujiwara in https://github.com/sacloud/sakumock/pull/52
- Pin root module to released service versions by @fujiwara in https://github.com/sacloud/sakumock/pull/61
- Run tagpr only for modules changed in the push by @fujiwara in https://github.com/sacloud/sakumock/pull/63

## [v0.0.4](https://github.com/sacloud/sakumock/compare/simplenotification/v0.0.3...simplenotification/v0.0.4) - 2026-05-29
- Add unified sakumock binary with per-service subcommands by @fujiwara in https://github.com/sacloud/sakumock/pull/52

## [v0.0.3](https://github.com/sacloud/sakumock/compare/core/v0.0.2...core/v0.0.3) - 2026-05-29
- bump core to v0.0.2 by @fujiwara in https://github.com/sacloud/sakumock/pull/45
- Add unified sakumock binary with per-service subcommands by @fujiwara in https://github.com/sacloud/sakumock/pull/52

## [v0.0.3](https://github.com/sacloud/sakumock/compare/simplenotification/v0.0.2...simplenotification/v0.0.3) - 2026-05-20
- bump core to v0.0.2 by @fujiwara in https://github.com/sacloud/sakumock/pull/45

## [v0.0.2](https://github.com/sacloud/sakumock/compare/simplenotification/v0.0.1...simplenotification/v0.0.2) - 2026-05-02
- [kms] Release for v0.0.3 by @github-actions[bot] in https://github.com/sacloud/sakumock/pull/20
- Add HTTP rate limit option to all services by @fujiwara in https://github.com/sacloud/sakumock/pull/38

## [v0.0.2](https://github.com/sacloud/sakumock/compare/core/v0.0.1...core/v0.0.2) - 2026-05-02
- Pin services to released core v0.0.1 by @fujiwara in https://github.com/sacloud/sakumock/pull/32
- [kms] Release for v0.0.3 by @github-actions[bot] in https://github.com/sacloud/sakumock/pull/20
- Add HTTP rate limit option to all services by @fujiwara in https://github.com/sacloud/sakumock/pull/38

## [v0.0.1](https://github.com/sacloud/sakumock/compare/core/v0.0.1...simplenotification/v0.0.1) - 2026-05-01
- Pin services to released core v0.0.1 by @fujiwara in https://github.com/sacloud/sakumock/pull/32

## [v0.0.1](https://github.com/sacloud/sakumock/compare/v0.0.1...core/v0.0.1) - 2026-05-01
- Add --routes flag to list supported HTTP endpoints by @fujiwara in https://github.com/sacloud/sakumock/pull/27
- Move per-module tagpr configs into each subdirectory by @fujiwara in https://github.com/sacloud/sakumock/pull/29

## [v0.0.1](https://github.com/sacloud/sakumock/compare/simplemq/v0.0.2...v0.0.1) - 2026-05-01
- Split changelog into per-service files by @fujiwara in https://github.com/sacloud/sakumock/pull/21
- Fix tagpr config: use changelogFile instead of changelog by @fujiwara in https://github.com/sacloud/sakumock/pull/23
- Add simplenotification mock service by @fujiwara in https://github.com/sacloud/sakumock/pull/24
- Clarify CLAUDE.md error-schema rule for endpoints without a spec definition by @fujiwara in https://github.com/sacloud/sakumock/pull/26

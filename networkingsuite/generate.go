package networkingsuite

// Regenerate validate_gen.go after updating openapi/ (make openapi). CI
// verifies the generated file is up to date. Both specs feed one table: the
// Networking Suite API (openapi.yaml) and its service endpoint gateway API
// (seg.yaml) share the route table on different path families. No -mapping is
// needed: every route is served at its bare spec path (see route.go).
//go:generate go run github.com/sacloud/sakumock/internal/genvalidate -spec openapi/openapi.yaml -spec openapi/seg.yaml -responses -out validate_gen.go

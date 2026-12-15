package simpleai

// Regenerate validate_gen.go after updating openapi/ (make openapi). CI
// verifies the generated file is up to date. The mock serves the spec paths
// as-is: the simple-ai SDK client uses SAKURA_ENDPOINTS_SIMPLE_AI as the whole
// API root URL.
//go:generate go run github.com/sacloud/sakumock/internal/genvalidate -spec openapi/openapi.yaml -responses -out validate_gen.go

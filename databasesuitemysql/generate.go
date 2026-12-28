package databasesuitemysql

// Regenerate validate_gen.go after updating openapi/ (make openapi). CI
// verifies the generated file is up to date. The mock serves the spec paths
// as-is: the database-suite-mysql SDK client uses
// SAKURA_ENDPOINTS_DATABASE_SUITE_MYSQL as the whole API root URL.
//go:generate go run github.com/sacloud/sakumock/internal/genvalidate -spec openapi/openapi.yaml -responses -out validate_gen.go

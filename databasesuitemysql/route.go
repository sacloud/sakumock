package databasesuitemysql

import (
	"net/http"

	"github.com/sacloud/sakumock/core"
)

// routeTable is the single source of truth for the server's routes. Paths
// match the OpenAPI spec exactly: the database-suite-mysql SDK client uses
// SAKURA_ENDPOINTS_DATABASE_SUITE_MYSQL as the whole API root URL.
func (s *Server) routeTable() []core.RegisteredRoute {
	rl := func(h http.HandlerFunc) http.HandlerFunc {
		return s.rateLimiter.Middleware(core.GlobalKey(), h)
	}
	route := func(method, path, desc string, h http.HandlerFunc) core.RegisteredRoute {
		return core.RegisteredRoute{
			Route: core.Route{Method: method, Path: path, Description: desc, Kind: "api"},
			// Fault injection outermost (it may mask a would-be 429/400), then
			// rate limit, then spec-derived body validation, then the handler,
			// with response validation innermost.
			Handler: s.fault.Middleware(rl(s.validator.Middleware(method, path, s.respValidator.Middleware(method, path, h)))),
		}
	}

	table := []core.RegisteredRoute{
		route("GET", "/catalog/db-versions", "List the MySQL versions of the catalog", s.handleListDBVersions),
		route("GET", "/catalog/instance-types", "List the instance types of the catalog", s.handleListInstanceTypes),

		route("GET", "/database-services", "List DB services", s.handleListServices),
		route("POST", "/database-services", "Create a DB service", s.handleCreateService),
		route("GET", "/database-services/{resource_id}", "Get a DB service", s.handleGetService),
		route("DELETE", "/database-services/{resource_id}", "Delete a DB service", s.handleDeleteService),
		route("PATCH", "/database-services/{resource_id}/config", "Change the settings of a DB service", s.handleUpdateConfig),
		route("PUT", "/database-services/{resource_id}/password", "Change the DB user password", s.handleChangePassword),
		route("POST", "/database-services/{resource_id}/start", "Start a DB service", s.handleStartService),
		route("POST", "/database-services/{resource_id}/stop", "Stop a DB service", s.handleStopService),

		route("GET", "/database-services/{resource_id}/operations", "List the operations of a DB service", s.handleListOperations),
		route("GET", "/operations/{resource_id}", "Get an operation", s.handleGetOperation),

		route("GET", "/database-services/{resource_id}/notifications", "List the notifications of a DB service", s.handleListNotifications),
		route("GET", "/announcements", "List announcements", s.handleListAnnouncements),
	}
	table = append(table, core.UnimplementedRoutes(unimplementedRoutes, writeError)...)
	return append(table, core.InspectionRoutes(s.respValidator)...)
}

// Routes describes every HTTP endpoint the server registers.
func (s *Server) Routes() []core.Route {
	return core.RoutesOf(s.routeTable())
}

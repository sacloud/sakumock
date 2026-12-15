package simpleai

import (
	"net/http"

	"github.com/sacloud/sakumock/core"
)

// routeTable is the single source of truth for the server's routes. Paths
// match the OpenAPI spec exactly: the simple-ai SDK client uses
// SAKURA_ENDPOINTS_SIMPLE_AI as the whole API root URL.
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
		route("GET", "/plans", "List plans", s.handleListPlans),
		route("GET", "/plans/{plan_id}", "Get a plan", s.handleGetPlan),

		route("GET", "/workspaces", "List workspaces", s.handleListWorkspaces),
		route("POST", "/workspaces", "Create a workspace", s.handleCreateWorkspace),
		route("GET", "/workspaces/{workspace_id}", "Get a workspace", s.handleGetWorkspace),
		route("PUT", "/workspaces/{workspace_id}", "Rename a workspace", s.handleUpdateWorkspace),
		route("DELETE", "/workspaces/{workspace_id}", "Delete a workspace", s.handleDeleteWorkspace),
		route("PUT", "/workspaces/{workspace_id}/plan", "Change the plan of a workspace", s.handleUpdateWorkspacePlan),

		route("GET", "/workspaces/{workspace_id}/api-keys", "List the API keys of a workspace", s.handleListAPIKeys),
		route("POST", "/workspaces/{workspace_id}/api-keys", "Issue an API key in a workspace", s.handleCreateAPIKey),
		route("GET", "/api-keys/{api_key_id}", "Get an API key", s.handleGetAPIKey),
		route("PUT", "/api-keys/{api_key_id}", "Update an API key", s.handleUpdateAPIKey),
		route("DELETE", "/api-keys/{api_key_id}", "Delete an API key", s.handleDeleteAPIKey),
	}
	table = append(table, core.UnimplementedRoutes(unimplementedRoutes, writeError)...)
	return append(table, core.InspectionRoutes(s.respValidator)...)
}

// Routes describes every HTTP endpoint the server registers.
func (s *Server) Routes() []core.Route {
	return core.RoutesOf(s.routeTable())
}

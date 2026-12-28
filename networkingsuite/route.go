package networkingsuite

import (
	"net/http"
	"strings"

	"github.com/sacloud/sakumock/core"
)

// segPrefix is the path family of the service endpoint gateway API.
const segPrefix = "/service-endpoint-gateway"

func (s *Server) routeTable() []core.RegisteredRoute {
	rl := func(h http.HandlerFunc) http.HandlerFunc {
		return s.rateLimiter.Middleware(core.GlobalKey(), h)
	}
	route := func(method, path, desc string, h http.HandlerFunc) core.RegisteredRoute {
		return core.RegisteredRoute{
			Route: core.Route{Method: method, Path: path, Description: desc, Kind: "api"},
			// Fault injection outermost (an injected fault is an
			// infrastructure-level failure, so it may mask a would-be 429/400),
			// then rate limit, then spec-derived body validation, then the
			// handler. Response validation sits innermost so only what the
			// handler itself produces is checked against the spec.
			Handler: s.fault.Middleware(rl(s.validator.Middleware(method, path, s.respValidator.Middleware(method, path, h)))),
		}
	}
	// The service endpoint gateway (SEG) API is a separate API on the same
	// listener: the same chain, with its own rate-limit bucket and its errors
	// as problem details.
	segRL := func(h http.HandlerFunc) http.HandlerFunc {
		return s.segRateLimiter.Middleware(core.GlobalKey(), h)
	}
	seg := func(method, path, desc string, h http.HandlerFunc) core.RegisteredRoute {
		return core.RegisteredRoute{
			Route:   core.Route{Method: method, Path: path, Description: desc, Kind: "api"},
			Handler: s.segFault.Middleware(segRL(s.segValidator.Middleware(method, path, s.respValidator.Middleware(method, path, h)))),
		}
	}
	inspect := func(method, path, desc string, h http.HandlerFunc) core.RegisteredRoute {
		return core.RegisteredRoute{
			Route:   core.Route{Method: method, Path: path, Description: desc, Kind: "inspection"},
			Handler: h,
		}
	}
	table := []core.RegisteredRoute{
		route("POST", "/networking-suite/subnet-groups", "Create a subnet group", s.handleCreateSubnetGroup),
		route("GET", "/networking-suite/subnet-groups", "List subnet groups", s.handleListSubnetGroups),
		route("GET", "/networking-suite/subnet-groups/{subnetgroupid}", "Get a subnet group", s.handleReadSubnetGroup),
		route("PUT", "/networking-suite/subnet-groups/{subnetgroupid}", "Update a subnet group's name and description", s.handleUpdateSubnetGroup),
		route("DELETE", "/networking-suite/subnet-groups/{subnetgroupid}", "Delete a subnet group", s.handleDeleteSubnetGroup),
		route("POST", "/networking-suite/subnets", "Create a subnet in a subnet group", s.handleCreateSubnet),
		route("GET", "/networking-suite/subnets", "List the subnets of a subnet group (?subnetGroupSRN=)", s.handleListSubnets),
		route("GET", "/networking-suite/subnets/{subnetid}", "Get a subnet", s.handleReadSubnet),
		route("PUT", "/networking-suite/subnets/{subnetid}", "Update a subnet's name and description", s.handleUpdateSubnet),
		route("DELETE", "/networking-suite/subnets/{subnetid}", "Delete a subnet", s.handleDeleteSubnet),
		route("POST", "/networking-suite/interface-connections", "Connect a server NIC to a subnet", s.handleCreateInterfaceConnection),
		route("DELETE", "/networking-suite/interface-connections/{interfaceconnectionid}", "Disconnect a server NIC from its subnet", s.handleDeleteInterfaceConnection),
		route("POST", "/networking-suite/addresses", "Create a service endpoint gateway address in a subnet", s.handleCreateAddress),
		route("GET", "/networking-suite/addresses", "List the addresses assigned in a subnet (?subnetSRN=, ?interfaceConnectionSRN=)", s.handleListAddresses),
		route("GET", "/networking-suite/addresses/{addressid}", "Get an address", s.handleReadAddress),
		route("DELETE", "/networking-suite/addresses/{addressid}", "Delete a service endpoint gateway address", s.handleDeleteAddress),
		seg("POST", segPrefix+"/gateways", "Create a service endpoint gateway in a subnet group", s.handleCreateGateway),
		seg("GET", segPrefix+"/gateways", "List gateways", s.handleListGateways),
		seg("GET", segPrefix+"/gateways/{gateway_id}", "Get a gateway", s.handleReadGateway),
		seg("PUT", segPrefix+"/gateways/{gateway_id}", "Update a gateway's name and description", s.handleUpdateGateway),
		seg("DELETE", segPrefix+"/gateways/{gateway_id}", "Delete a gateway", s.handleDeleteGateway),
		seg("GET", segPrefix+"/service-access-profiles", "List the services a gateway can route to", s.handleListServiceAccessProfiles),
		seg("POST", segPrefix+"/service-routes", "Create a service route on a gateway", s.handleCreateServiceRoute),
		seg("GET", segPrefix+"/service-routes", "List service routes (?gateway_srn=)", s.handleListServiceRoutes),
		seg("GET", segPrefix+"/service-routes/{service_route_id}", "Get a service route", s.handleReadServiceRoute),
		seg("PUT", segPrefix+"/service-routes/{service_route_id}", "Update a service route's rule", s.handleUpdateServiceRoute),
		seg("DELETE", segPrefix+"/service-routes/{service_route_id}", "Delete a service route", s.handleDeleteServiceRoute),
		seg("POST", segPrefix+"/subnet-associations", "Associate a gateway with a subnet", s.handleCreateSubnetAssociation),
		seg("GET", segPrefix+"/subnet-associations", "List subnet associations (?gateway_srn=)", s.handleListSubnetAssociations),
		seg("GET", segPrefix+"/subnet-associations/{subnet_association_id}", "Get a subnet association", s.handleReadSubnetAssociation),
		seg("DELETE", segPrefix+"/subnet-associations/{subnet_association_id}", "Delete a subnet association", s.handleDeleteSubnetAssociation),
		inspect("GET", "/_sakumock/interface-connections", "List interface connections with their NIC and subnet", s.handleInspectInterfaceConnections),
	}
	// Unimplemented operations answer in the envelope of their API.
	var keys, segKeys []string
	for _, key := range unimplementedRoutes {
		if _, path, _ := strings.Cut(key, " "); strings.HasPrefix(path, segPrefix) {
			segKeys = append(segKeys, key)
		} else {
			keys = append(keys, key)
		}
	}
	table = append(table, core.UnimplementedRoutes(keys, writeError)...)
	table = append(table, core.UnimplementedRoutes(segKeys, writeProblem)...)
	return append(table, core.InspectionRoutes(s.respValidator)...)
}

// Routes describes every HTTP endpoint the server registers.
func (s *Server) Routes() []core.Route {
	return core.RoutesOf(s.routeTable())
}

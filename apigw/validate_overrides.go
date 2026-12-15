package apigw

import (
	"maps"
	"net/http"

	"github.com/sacloud/sakumock/core"
)

// bodyNonEmptyFields declares spec gaps: string fields the spec marks
// required (or that the real API rejects when empty) but gives no minLength.
// core.WithNonEmpty overlays MinLength 1 onto these paths at construction.
// Remove an entry once the upstream spec gains the minLength.
var bodyNonEmptyFields = map[string][]string{
	"POST /services":                      {"subscription.id"},
	"POST /oidc":                          {"issuer", "clientId", "clientSecret"},
	"PUT /oidc/{oidcId}":                  {"issuer", "clientId", "clientSecret"},
	"POST /subscriptions":                 {"planId", "name"},
	"PUT /subscriptions/{subscriptionId}": {"name"},
	"PUT /users/{userId}/authentication": {
		"basicAuth.userName", "basicAuth.password",
		"jwt.key", "jwt.secret",
		"hmacAuth.userName", "hmacAuth.secret",
	},
}

// routeAuthorizationRoute is the route whose 200 response the real API
// answers outside the published spec.
const routeAuthorizationRoute = "GET /services/{serviceId}/routes/{routeId}/authorization"

// effectiveResponseSchemas is what the response validator checks: the
// generated responseSchemas with the real API's known deviations applied.
var effectiveResponseSchemas = realAPIResponseSchemas()

// realAPIResponseSchemas returns responseSchemas with the constraints the real
// API is known to break taken out, so the mock can answer as the real API does
// without recording a spec violation.
//
// The spec gives routeAuthorization only its enabled shape (isACLEnabled
// enum [true], groups minItems 1), but a route with no ACL reads as
// {"groups":[],"isACLEnabled":false}. It panics once the spec drops either
// constraint, so the override gets removed.
func realAPIResponseSchemas() map[string]map[int]*core.BodySchema {
	out := maps.Clone(responseSchemas)
	byStatus := maps.Clone(out[routeAuthorizationRoute])
	out[routeAuthorizationRoute] = byStatus

	root := cloneSchema(byStatus[http.StatusOK])
	byStatus[http.StatusOK] = root
	auth := cloneProperty(cloneProperty(root, "apigw"), "routeAuthorization")
	enabled := cloneProperty(auth, "isACLEnabled")
	groups := cloneProperty(auth, "groups")
	if len(enabled.Enum) == 0 || groups.MinItems == nil {
		panic("apigw: the spec now allows a disabled routeAuthorization; remove realAPIResponseSchemas")
	}
	enabled.Enum = nil
	groups.MinItems = nil
	return out
}

// cloneProperty replaces the named property of parent with a copy and returns
// the copy, so the generated table is left untouched.
func cloneProperty(parent *core.BodySchema, name string) *core.BodySchema {
	parent.Properties = maps.Clone(parent.Properties)
	c := cloneSchema(parent.Properties[name])
	parent.Properties[name] = c
	return c
}

func cloneSchema(s *core.BodySchema) *core.BodySchema {
	if s == nil {
		panic("apigw: " + routeAuthorizationRoute + " no longer has the overridden response schema")
	}
	c := *s
	return &c
}

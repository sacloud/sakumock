package apigw_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// knownSDKGaps lists incompatibilities between the mock, which answers as the
// real API does, and the SDK client the tests use, each with the sakumock
// issue tracking it. Tests hitting one call expectSDKGap, which fails once the
// SDK catches up, so the entry and its fallbacks get removed.
var knownSDKGaps = map[string]struct{ issue, marker string }{
	// A route with no group ACL reads as {"groups":[],"isACLEnabled":false};
	// the SDK validates groups against the spec's minItems 1 and rejects it.
	"read-disabled-authorization": {
		issue:  "https://github.com/sacloud/sakumock/issues/308",
		marker: "groups (array: len 0 less than minimum 1)",
	},
}

// expectSDKGap reports whether err is the known SDK gap, so the caller can
// fall back to raw HTTP. It fails the test when the call succeeded (the gap is
// resolved) and aborts it when the call failed for another reason.
func expectSDKGap(t *testing.T, gap string, err error) bool {
	t.Helper()
	g, ok := knownSDKGaps[gap]
	if !ok {
		t.Fatalf("unknown SDK gap %q", gap)
	}
	if err == nil {
		t.Errorf("SDK gap %q (%s) no longer reproduces: remove it from knownSDKGaps along with its fallbacks", gap, g.issue)
		return false
	}
	if !strings.Contains(err.Error(), g.marker) {
		t.Fatal(err)
	}
	t.Logf("known SDK gap %q (%s): %v", gap, g.issue, err)
	return true
}

// rawRouteAuthorization is the routeAuthorization object as the API returns
// it, for when the SDK cannot decode the response.
type rawRouteAuthorization struct {
	IsACLEnabled bool              `json:"isACLEnabled"`
	Groups       []json.RawMessage `json:"groups"`
}

// rawReadAuthorization fetches a route's authorization the way the SDK's
// ReadAuthorization does.
func rawReadAuthorization(t *testing.T, baseURL, serviceID, routeID string) rawRouteAuthorization {
	t.Helper()
	url := baseURL + "/services/" + serviceID + "/routes/" + routeID + "/authorization"
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status %d", url, res.StatusCode)
	}
	var body struct {
		Apigw struct {
			RouteAuthorization *rawRouteAuthorization `json:"routeAuthorization"`
		} `json:"apigw"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Apigw.RouteAuthorization == nil {
		t.Fatalf("GET %s: response has no routeAuthorization", url)
	}
	return *body.Apigw.RouteAuthorization
}

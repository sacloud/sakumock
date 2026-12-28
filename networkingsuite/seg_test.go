package networkingsuite_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	networkingsuite "github.com/sacloud/sacloud-sdk-go/api/networking-suite"
	seg "github.com/sacloud/sacloud-sdk-go/api/networking-suite-seg"
	segv1 "github.com/sacloud/sacloud-sdk-go/api/networking-suite-seg/apis/v1"
	v1 "github.com/sacloud/sacloud-sdk-go/api/networking-suite/apis/v1"
	"github.com/sacloud/sacloud-sdk-go/common/saclient"
	"github.com/sacloud/sacloud-sdk-go/srn"

	ns "github.com/sacloud/sakumock/networkingsuite"
)

const segClass = segv1.GatewayClassGATEWAYCLASSSEGPRIVATEACCESSP2P

func newSEGClient(t *testing.T, serverURL string) *segv1.Client {
	t.Helper()
	var sa saclient.Client
	if err := sa.SetEnviron([]string{
		"SAKURA_ENDPOINTS_NETWORKING_SUITE_SEG=" + serverURL,
		"SAKURA_ACCESS_TOKEN=dummy",
		"SAKURA_ACCESS_TOKEN_SECRET=dummy",
	}); err != nil {
		t.Fatal(err)
	}
	client, err := seg.NewClient(&sa)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// wantProblem fails unless err is the SEG API's problem details with the
// given code and title.
func wantProblem(t *testing.T, what string, err error, code, title string) {
	t.Helper()
	p, ok := errors.AsType[*seg.ProblemError](err)
	if !ok {
		t.Errorf("%s: want problem %s, got %v", what, code, err)
		return
	}
	if p.Code != code || p.Title != title {
		t.Errorf("%s: problem = %s %q (%s), want %s %q", what, p.Code, p.Title, p.Detail, code, title)
	}
}

// wantInvalid fails unless err is a 400 naming the given request field.
func wantInvalid(t *testing.T, what string, err error, field string) {
	t.Helper()
	wantProblem(t, what, err, "NWSSEG-400-0001", "Invalid request")
	if p, ok := errors.AsType[*seg.ProblemError](err); ok && (len(p.Errors) != 1 || p.Errors[0].Field != field) {
		t.Errorf("%s: errors = %+v, want one on %s", what, p.Errors, field)
	}
}

func ref(s string) segv1.SakuraResourceNameRef { return segv1.SakuraResourceNameRef{Srn: s} }

func createGateway(t *testing.T, client *segv1.Client, groupSRN string) *segv1.ReadGateway {
	t.Helper()
	g, err := seg.NewGatewayOp(client).Create(t.Context(), segv1.CreateGateway{
		Name: "gateway", Description: segv1.NewOptString("a gateway"),
		Region: segv1.RegionRef{Code: "is1"}, SubnetGroup: ref(groupSRN), GatewayClassName: segClass,
	})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func createAddress(t *testing.T, client *v1.Client, subnetSRN string) *v1.Address {
	t.Helper()
	a, err := networkingsuite.NewAddressesOp(client).Create(t.Context(),
		networkingsuite.AddressCreateParams{SubnetSRN: srn.MustParse(subnetSRN)})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// firstProfile returns the mock's seeded service access profile.
func firstProfile(t *testing.T, client *segv1.Client) segv1.ReadServiceAccessProfile {
	t.Helper()
	list, err := seg.NewServiceRouteOp(client).ListServiceAccessProfiles(t.Context(), segv1.ListServiceAccessProfilesParams{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) == 0 {
		t.Fatal("no service access profile")
	}
	return list.Items[0]
}

func ruleFor(profileSRN string) segv1.ServiceRouteRule {
	return segv1.ServiceRouteRule{Backend: segv1.ServiceRouteBackend{ServiceAccessProfile: ref(profileSRN)}}
}

func TestSEGLifecycle(t *testing.T) {
	srv, client := newServer(t, ns.Config{})
	segClient := newSEGClient(t, srv.TestURL())
	ctx := t.Context()
	gateways, routes, associations := seg.NewGatewayOp(segClient), seg.NewServiceRouteOp(segClient), seg.NewSubnetAssociationOp(segClient)

	profile := firstProfile(t, segClient)
	if profile.Region.Code != "is1" || profile.GatewayClassName != segClass || len(profile.Listeners) == 0 {
		t.Errorf("unexpected service access profile: %+v", profile)
	}

	group := createGroup(t, client, "10.0.0.0/20")
	subnet := createSubnet(t, client, group.SRN, "10.0.0.0/28", "is1c")
	address := createAddress(t, client, subnet.SRN)

	gateway := createGateway(t, segClient, group.SRN)
	gatewaySRN := srn.MustParse(gateway.Srn)
	if gatewaySRN.Location != "sakura-is1" || gatewaySRN.Resource != ns.KindGateway {
		t.Errorf("unexpected gateway SRN %s", gateway.Srn)
	}
	if gateway.Name != "gateway" || gateway.Description.Value != "a gateway" || gateway.SubnetGroup.Srn != group.SRN ||
		gateway.Status != segv1.GatewayStatusGATEWAYSTATUSCREATED {
		t.Errorf("unexpected gateway: %+v", gateway)
	}
	if read, err := gateways.Read(ctx, gatewaySRN); err != nil || *read != *gateway {
		t.Errorf("read gateway = %+v, %v, want %+v", read, err, gateway)
	}
	updated, err := gateways.Update(ctx, gatewaySRN, segv1.UpdateGateway{Name: "renamed"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "renamed" || updated.Description.Set {
		t.Errorf("unexpected updated gateway: %+v", updated)
	}
	if list, err := gateways.List(ctx, segv1.ListGatewaysParams{}); err != nil || len(list.Items) != 1 || list.Items[0] != *updated {
		t.Errorf("list gateways = %+v, %v", list, err)
	}

	route, err := routes.Create(ctx, segv1.CreateServiceRoute{
		Name: "route", Gateway: ref(gateway.Srn), Region: segv1.RegionRef{Code: "is1"}, Rule: ruleFor(profile.Srn),
	})
	if err != nil {
		t.Fatal(err)
	}
	routeSRN := srn.MustParse(route.Srn)
	if routeSRN.Resource != ns.KindServiceRoute || route.Gateway.Srn != gateway.Srn || route.Rule != ruleFor(profile.Srn) {
		t.Errorf("unexpected service route: %+v", route)
	}
	if read, err := routes.Read(ctx, routeSRN); err != nil || *read != *route {
		t.Errorf("read service route = %+v, %v, want %+v", read, err, route)
	}
	if same, err := routes.Update(ctx, routeSRN, segv1.UpdateServiceRoute{Rule: ruleFor(profile.Srn)}); err != nil || *same != *route {
		t.Errorf("update service route = %+v, %v, want %+v", same, err, route)
	}
	if list, err := routes.List(ctx, segv1.ListServiceRoutesParams{GatewaySrn: segv1.NewOptString(gateway.Srn)}); err != nil || len(list.Items) != 1 {
		t.Errorf("list service routes = %+v, %v", list, err)
	}

	association, err := associations.Create(ctx, segv1.CreateSubnetAssociation{
		Name: "association", Gateway: ref(gateway.Srn), Zone: segv1.ZoneRef{Code: "is1c"},
		Subnet: ref(subnet.SRN), Address: ref(address.SRN),
	})
	if err != nil {
		t.Fatal(err)
	}
	associationSRN := srn.MustParse(association.Srn)
	if associationSRN.Location != "sakura-is1" || associationSRN.Resource != ns.KindSubnetAssociation {
		t.Errorf("unexpected subnet association SRN %s", association.Srn)
	}
	if association.Subnet.Srn != subnet.SRN || association.Address.Srn != address.SRN || association.Zone.Code != "is1c" ||
		association.Status != segv1.SubnetAssociationStatusSUBNETASSOCIATIONSTATUSCREATED ||
		len(association.ActiveServiceRoutes) != 1 || association.ActiveServiceRoutes[0] != *route {
		t.Errorf("unexpected subnet association: %+v", association)
	}
	if read, err := associations.Read(ctx, associationSRN); err != nil || read.Srn != association.Srn || len(read.ActiveServiceRoutes) != 1 {
		t.Errorf("read subnet association = %+v, %v", read, err)
	}
	if list, err := associations.List(ctx, segv1.ListSubnetAssociationsParams{GatewaySrn: segv1.NewOptString(gateway.Srn)}); err != nil || len(list.Items) != 1 {
		t.Errorf("list subnet associations = %+v, %v", list, err)
	}

	// What the gateway uses cannot be deleted from under it.
	wantProblem(t, "delete a gateway in use", gateways.Delete(ctx, gatewaySRN), "NWSSEG-409-0003", "Resource in use")
	wantStatus(t, "delete an associated address", networkingsuite.NewAddressesOp(client).Delete(ctx, srn.MustParse(address.SRN)), 409)
	wantStatus(t, "delete an associated subnet", networkingsuite.NewSubnetsOp(client).Delete(ctx, srn.MustParse(subnet.SRN)), 409)

	if err := associations.Delete(ctx, associationSRN); err != nil {
		t.Fatal(err)
	}
	if _, err := associations.Read(ctx, associationSRN); !saclient.IsNotFoundError(err) {
		t.Errorf("read a deleted subnet association: %v", err)
	}
	if err := routes.Delete(ctx, routeSRN); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, "delete a subnet group with a gateway", networkingsuite.NewSubnetGroupsOp(client).Delete(ctx, srn.MustParse(group.SRN)), 409)
	if err := gateways.Delete(ctx, gatewaySRN); err != nil {
		t.Fatal(err)
	}
	_, err = gateways.Read(ctx, gatewaySRN)
	wantProblem(t, "read a deleted gateway", err, "NWSSEG-404-0001", "Resource not found")
}

func TestSEGReferencesAndLimits(t *testing.T) {
	srv, client := newServer(t, ns.Config{})
	segClient := newSEGClient(t, srv.TestURL())
	ctx := t.Context()
	gateways, routes, associations := seg.NewGatewayOp(segClient), seg.NewServiceRouteOp(segClient), seg.NewSubnetAssociationOp(segClient)
	profile := firstProfile(t, segClient)
	is1 := segv1.RegionRef{Code: "is1"}

	group := createGroup(t, client, "10.0.0.0/20")
	other := createGroup(t, client, "10.1.0.0/20")
	missingGroup := strings.Replace(group.SRN, ":"+srn.MustParse(group.SRN).ID, ":1", 1)

	_, err := gateways.Create(ctx, segv1.CreateGateway{Name: "g", Region: is1, SubnetGroup: ref(missingGroup), GatewayClassName: segClass})
	wantInvalid(t, "gateway in a missing subnet group", err, "subnet_group.srn")
	_, err = gateways.Create(ctx, segv1.CreateGateway{Name: "g", Region: is1, SubnetGroup: ref("not-an-srn"), GatewayClassName: segClass})
	wantInvalid(t, "gateway with a malformed subnet group SRN", err, "subnet_group.srn")
	_, err = gateways.Create(ctx, segv1.CreateGateway{Name: "g", Region: segv1.RegionRef{Code: "tk1"}, SubnetGroup: ref(group.SRN), GatewayClassName: segClass})
	wantInvalid(t, "gateway in another region than its subnet group", err, "region.code")
	// The SDK refuses a name too long before sending it, so this one is raw.
	body := fmt.Sprintf(`{"name":%q,"region":{"code":"is1"},"subnet_group":{"srn":%q},"gateway_class_name":%q}`,
		strings.Repeat("x", 65), group.SRN, segClass)
	resp, err := http.Post(srv.TestURL()+"/service-endpoint-gateway/gateways", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || resp.Header.Get("Content-Type") != "application/problem+json" {
		t.Errorf("gateway with a name too long: status %d, content type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	gateway := createGateway(t, segClient, group.SRN)
	createGateway(t, segClient, group.SRN)
	createGateway(t, segClient, group.SRN)
	_, err = gateways.Create(ctx, segv1.CreateGateway{Name: "g", Region: is1, SubnetGroup: ref(group.SRN), GatewayClassName: segClass})
	wantProblem(t, "fourth gateway in a subnet group", err, "NWSSEG-409-0002", "Gateway limit exceeded")

	newRoute := segv1.CreateServiceRoute{Name: "r", Gateway: ref(gateway.Srn), Region: is1, Rule: ruleFor(profile.Srn)}
	unknownProfile := newRoute
	unknownProfile.Rule = ruleFor(profile.Srn + "9")
	_, err = routes.Create(ctx, unknownProfile)
	wantInvalid(t, "route to an unknown profile", err, "rule.backend.service_access_profile.srn")
	wrongKind := newRoute
	wrongKind.Rule = ruleFor(gateway.Srn)
	_, err = routes.Create(ctx, wrongKind)
	wantInvalid(t, "route to something that is no profile", err, "rule.backend.service_access_profile.srn")
	missingGateway := newRoute
	missingGateway.Gateway = ref(gateway.Srn + "9")
	_, err = routes.Create(ctx, missingGateway)
	wantInvalid(t, "route on a missing gateway", err, "gateway.srn")
	route, err := routes.Create(ctx, newRoute)
	if err != nil {
		t.Fatal(err)
	}
	_, err = routes.Create(ctx, newRoute)
	wantProblem(t, "second route on a gateway", err, "NWSSEG-409-0002", "Service route limit exceeded")
	_, err = routes.Update(ctx, srn.MustParse(route.Srn), segv1.UpdateServiceRoute{Rule: ruleFor(profile.Srn + "9")})
	wantInvalid(t, "update a route to an unknown profile", err, "rule.backend.service_access_profile.srn")

	// Five subnets: three in is1c, two in is1b, plus one of the other group.
	type endpoint struct{ subnet, address, zone string }
	var endpoints []endpoint
	for i, zone := range []string{"is1c", "is1c", "is1c", "is1b", "is1b"} {
		sn := createSubnet(t, client, group.SRN, fmt.Sprintf("10.0.%d.0/28", i), zone)
		endpoints = append(endpoints, endpoint{sn.SRN, createAddress(t, client, sn.SRN).SRN, zone})
	}
	associate := func(gatewaySRN string, e endpoint) error {
		_, err := associations.Create(ctx, segv1.CreateSubnetAssociation{
			Name: "a", Gateway: ref(gatewaySRN), Zone: segv1.ZoneRef{Code: e.zone}, Subnet: ref(e.subnet), Address: ref(e.address),
		})
		return err
	}
	foreign := createSubnet(t, client, other.SRN, "10.1.0.0/28", "is1c")
	wantInvalid(t, "subnet of another subnet group",
		associate(gateway.Srn, endpoint{foreign.SRN, createAddress(t, client, foreign.SRN).SRN, "is1c"}), "subnet.srn")
	wantInvalid(t, "zone other than the subnet's",
		associate(gateway.Srn, endpoint{endpoints[0].subnet, endpoints[0].address, "is1b"}), "zone.code")
	wantInvalid(t, "address of another subnet",
		associate(gateway.Srn, endpoint{endpoints[0].subnet, endpoints[1].address, "is1c"}), "address.srn")

	// An ephemeral address is not an endpoint address.
	conn, err := networkingsuite.NewInterfaceConnectionOp(client).Create(ctx, networkingsuite.CreateInterfaceConnectionParams{
		InterfaceSRN: srn.MustParse("srnv1:sakura-is1c:" + ns.KindInterface + ":1"), SubnetSRN: srn.MustParse(endpoints[0].subnet),
	})
	if err != nil {
		t.Fatal(err)
	}
	connSRN := srn.MustParse(conn.SRN)
	ephemeral, err := networkingsuite.NewAddressesOp(client).List(ctx,
		networkingsuite.AddressesListParams{SubnetSRN: srn.MustParse(endpoints[0].subnet), InterfaceConnectionSRN: &connSRN})
	if err != nil || len(ephemeral) != 1 {
		t.Fatalf("ephemeral address: %+v, %v", ephemeral, err)
	}
	wantInvalid(t, "ephemeral address as the endpoint",
		associate(gateway.Srn, endpoint{endpoints[0].subnet, ephemeral[0].SRN, "is1c"}), "address.srn")

	for _, i := range []int{0, 1} {
		if err := associate(gateway.Srn, endpoints[i]); err != nil {
			t.Fatal(err)
		}
	}
	wantProblem(t, "second association of a subnet", associate(gateway.Srn, endpoints[0]),
		"NWSSEG-409-0002", "Subnet association subnet limit exceeded")
	wantProblem(t, "third association in a zone", associate(gateway.Srn, endpoints[2]),
		"NWSSEG-409-0002", "Subnet association limit exceeded")
	for _, i := range []int{3, 4} {
		if err := associate(gateway.Srn, endpoints[i]); err != nil {
			t.Fatal(err)
		}
	}
	sixth := createSubnet(t, client, group.SRN, "10.0.5.0/28", "is1a")
	wantProblem(t, "fifth association of a gateway",
		associate(gateway.Srn, endpoint{sixth.SRN, createAddress(t, client, sixth.SRN).SRN, "is1a"}),
		"NWSSEG-409-0002", "Subnet association limit exceeded")

	// The gateway_srn filter: a gateway without associations, and a
	// malformed SRN.
	list, err := associations.List(ctx, segv1.ListSubnetAssociationsParams{GatewaySrn: segv1.NewOptString(gateway.Srn + "9")})
	if err != nil || len(list.Items) != 0 {
		t.Errorf("associations of a missing gateway = %+v, %v", list, err)
	}
	_, err = associations.List(ctx, segv1.ListSubnetAssociationsParams{GatewaySrn: segv1.NewOptString("not-an-srn")})
	wantInvalid(t, "list by a malformed gateway SRN", err, "gateway_srn")
	_, err = routes.List(ctx, segv1.ListServiceRoutesParams{GatewaySrn: segv1.NewOptString(group.SRN)})
	wantInvalid(t, "list by an SRN that is no gateway", err, "gateway_srn")
}

func TestSEGPagination(t *testing.T) {
	srv, client := newServer(t, ns.Config{})
	segClient := newSEGClient(t, srv.TestURL())
	ctx := t.Context()
	gateways := seg.NewGatewayOp(segClient)

	var want []string
	for i := range 2 {
		group := createGroup(t, client, fmt.Sprintf("10.%d.0.0/20", i))
		for range 3 {
			want = append(want, createGateway(t, segClient, group.SRN).Srn)
		}
	}
	var got []string
	params := segv1.ListGatewaysParams{Limit: segv1.NewOptInt32(4)}
	for pages := 1; ; pages++ {
		page, err := gateways.List(ctx, params)
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range page.Items {
			got = append(got, g.Srn)
		}
		if !page.NextCursor.Set {
			if pages != 2 {
				t.Errorf("listed in %d pages, want 2", pages)
			}
			break
		}
		params.Cursor = page.NextCursor
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("paged gateways = %v, want %v", got, want)
	}

	// A page that ends exactly at the last item has no next cursor.
	page, err := gateways.List(ctx, segv1.ListGatewaysParams{Limit: segv1.NewOptInt32(6)})
	if err != nil || len(page.Items) != 6 || page.NextCursor.Set {
		t.Errorf("full page = %d items, cursor %+v, %v", len(page.Items), page.NextCursor, err)
	}

	_, err = gateways.List(ctx, segv1.ListGatewaysParams{Cursor: segv1.NewOptString("garbage!")})
	wantInvalid(t, "list with a cursor of another origin", err, "cursor")
	for _, limit := range []string{"0", "101", "x"} {
		resp, err := http.Get(srv.TestURL() + "/service-endpoint-gateway/gateways?limit=" + limit)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest || resp.Header.Get("Content-Type") != "application/problem+json" {
			t.Errorf("limit=%s: status %d, content type %q", limit, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
	}
}

// The SEG routes answer rate limiting and injected faults as problem details,
// from a bucket separate from the Networking Suite API's.
func TestSEGErrorEnvelope(t *testing.T) {
	srv, client := newServer(t, ns.Config{RateLimit: 1, RateLimitWindow: 3600e9})
	createGroup(t, client, "10.0.0.0/20") // takes the Networking Suite API's only token

	get := func() *http.Response {
		t.Helper()
		resp, err := http.Get(srv.TestURL() + "/service-endpoint-gateway/gateways")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp
	}
	if resp := get(); resp.StatusCode != http.StatusOK {
		t.Errorf("first SEG request: status %d, want 200", resp.StatusCode)
	}
	if resp := get(); resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Content-Type") != "application/problem+json" {
		t.Errorf("second SEG request: status %d, content type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}

package networkingsuite_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	networkingsuite "github.com/sacloud/sacloud-sdk-go/api/networking-suite"
	v1 "github.com/sacloud/sacloud-sdk-go/api/networking-suite/apis/v1"
	"github.com/sacloud/sacloud-sdk-go/common/saclient"
	"github.com/sacloud/sacloud-sdk-go/srn"

	ns "github.com/sacloud/sakumock/networkingsuite"
)

func newTestClient(t *testing.T, serverURL string) *v1.Client {
	t.Helper()
	var sa saclient.Client
	if err := sa.SetEnviron([]string{
		"SAKURA_ENDPOINTS_NETWORKING_SUITE=" + serverURL,
		"SAKURA_ACCESS_TOKEN=dummy",
		"SAKURA_ACCESS_TOKEN_SECRET=dummy",
	}); err != nil {
		t.Fatal(err)
	}
	client, err := networkingsuite.NewClient(&sa)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func newServer(t *testing.T, cfg ns.Config) (*ns.Server, *v1.Client) {
	t.Helper()
	srv := ns.NewTestServer(cfg)
	t.Cleanup(func() {
		srv.Close()
		if v := srv.SpecViolations(); len(v) != 0 {
			t.Errorf("spec violations recorded: %+v", v)
		}
	})
	return srv, newTestClient(t, srv.TestURL())
}

// wantStatus fails unless err is an SDK error carrying the given HTTP status.
func wantStatus(t *testing.T, what string, err error, status int) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("API Error %d", status)) {
		t.Errorf("%s: want %d, got %v", what, status, err)
	}
}

func createGroup(t *testing.T, client *v1.Client, cidr string) *v1.ReadSubnetGroup {
	t.Helper()
	g, err := networkingsuite.NewSubnetGroupsOp(client).Create(t.Context(), v1.CreateSubnetGroup{
		Name: "group", Description: "a subnet group", IPv4AddressRangeCIDR: cidr, Region: v1.Region{Code: "is1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func createSubnet(t *testing.T, client *v1.Client, groupSRN, cidr, zone string) *v1.ReadSubnet {
	t.Helper()
	s, err := networkingsuite.NewSubnetsOp(client).Create(t.Context(), v1.CreateSubnet{
		Name: "subnet", Description: "a subnet", IPv4AddressRangeCIDR: cidr,
		Zone: v1.Zone{Code: zone}, SubnetGroup: v1.SakuraResourceNameRef{SRN: groupSRN},
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSubnetGroupLifecycle(t *testing.T) {
	_, client := newServer(t, ns.Config{})
	ctx := t.Context()
	op := networkingsuite.NewSubnetGroupsOp(client)

	g := createGroup(t, client, "10.0.0.0/20")
	parsed, err := srn.Parse(g.SRN)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Location != "sakura-is1" || parsed.Resource != ns.KindSubnetGroup {
		t.Errorf("unexpected SRN %s", g.SRN)
	}
	if g.Name != "group" || g.IPv4AddressRangeCIDR != "10.0.0.0/20" || g.Region.Code != "is1" {
		t.Errorf("unexpected subnet group: %+v", g)
	}

	read, err := op.Read(ctx, parsed)
	if err != nil {
		t.Fatal(err)
	}
	if *read != *g {
		t.Errorf("read = %+v, want %+v", read, g)
	}
	updated, err := op.Update(ctx, parsed, v1.UpdateSubnetGroup{Name: "renamed", Description: "changed"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "renamed" || updated.Description != "changed" || updated.IPv4AddressRangeCIDR != "10.0.0.0/20" {
		t.Errorf("unexpected updated subnet group: %+v", updated)
	}
	list, err := op.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].SRN != g.SRN {
		t.Errorf("unexpected list: %+v", list)
	}

	sn := createSubnet(t, client, g.SRN, "10.0.0.0/24", "is1c")
	wantStatus(t, "delete a group with a subnet", op.Delete(ctx, parsed), http.StatusConflict)
	if err := networkingsuite.NewSubnetsOp(client).Delete(ctx, srn.MustParse(sn.SRN)); err != nil {
		t.Fatal(err)
	}
	if err := op.Delete(ctx, parsed); err != nil {
		t.Fatal(err)
	}
	_, err = op.Read(ctx, parsed)
	wantStatus(t, "read a deleted group", err, http.StatusNotFound)
	wantStatus(t, "delete a deleted group", op.Delete(ctx, parsed), http.StatusNotFound)
	_, err = op.Update(ctx, parsed, v1.UpdateSubnetGroup{Name: "x", Description: "y"})
	wantStatus(t, "update a deleted group", err, http.StatusNotFound)
}

func TestSubnetGroupRange(t *testing.T) {
	_, client := newServer(t, ns.Config{})
	op := networkingsuite.NewSubnetGroupsOp(client)
	for _, cidr := range []string{
		"10.0.0.0/15",    // wider than /16
		"10.0.0.0/29",    // narrower than /28
		"8.8.0.0/16",     // outside the private ranges
		"172.32.0.0/16",  // just outside 172.16.0.0/12
		"10.0.0.1/24",    // not a network address
		"fd00::/64",      // not IPv4
		"not-a-cidr",     //
		"100.128.0.0/16", // just outside 100.64.0.0/10
	} {
		_, err := op.Create(t.Context(), v1.CreateSubnetGroup{
			Name: "g", Description: "d", IPv4AddressRangeCIDR: cidr, Region: v1.Region{Code: "is1"},
		})
		wantStatus(t, "create group "+cidr, err, http.StatusBadRequest)
	}
	for _, cidr := range []string{"10.0.0.0/16", "172.31.255.240/28", "192.168.0.0/16", "100.64.0.0/20"} {
		createGroup(t, client, cidr)
	}
	// A region code that could not be part of an SRN is refused.
	for _, region := range []string{"", "is1:bad", strings.Repeat("x", 30)} {
		_, err := op.Create(t.Context(), v1.CreateSubnetGroup{
			Name: "g", Description: "d", IPv4AddressRangeCIDR: "10.0.0.0/16", Region: v1.Region{Code: region},
		})
		wantStatus(t, fmt.Sprintf("create group in region %q", region), err, http.StatusBadRequest)
	}
}

func TestSubnetLifecycle(t *testing.T) {
	_, client := newServer(t, ns.Config{})
	ctx := t.Context()
	op := networkingsuite.NewSubnetsOp(client)
	g := createGroup(t, client, "10.0.0.0/20")
	groupSRN := srn.MustParse(g.SRN)

	sn := createSubnet(t, client, g.SRN, "10.0.0.0/24", "is1c")
	parsed := srn.MustParse(sn.SRN)
	if parsed.Location != "sakura-is1c" || parsed.Resource != ns.KindSubnet {
		t.Errorf("unexpected SRN %s", sn.SRN)
	}
	if sn.Zone.Code != "is1c" || sn.SubnetGroup.SRN != g.SRN || sn.IPv4AddressRangeCIDR != "10.0.0.0/24" {
		t.Errorf("unexpected subnet: %+v", sn)
	}
	// A subnet group spans the zones of its region.
	other := createSubnet(t, client, g.SRN, "10.0.1.0/24", "is1a")

	read, err := op.Read(ctx, parsed)
	if err != nil {
		t.Fatal(err)
	}
	if *read != *sn {
		t.Errorf("read = %+v, want %+v", read, sn)
	}
	updated, err := op.Update(ctx, parsed, v1.UpdateSubnet{Name: "renamed", Description: "changed"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "renamed" || updated.Description != "changed" {
		t.Errorf("unexpected updated subnet: %+v", updated)
	}
	list, err := op.List(ctx, groupSRN)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].SRN != sn.SRN || list[1].SRN != other.SRN {
		t.Errorf("unexpected list: %+v", list)
	}
	// Subnets of another group are not listed.
	g2 := createGroup(t, client, "192.168.0.0/16")
	list, err = op.List(ctx, srn.MustParse(g2.SRN))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Errorf("unexpected list for an empty group: %+v", list)
	}

	create := func(cidr, zone, group string) error {
		_, err := op.Create(ctx, v1.CreateSubnet{
			Name: "s", Description: "d", IPv4AddressRangeCIDR: cidr,
			Zone: v1.Zone{Code: zone}, SubnetGroup: v1.SakuraResourceNameRef{SRN: group},
		})
		return err
	}
	wantStatus(t, "overlapping subnet", create("10.0.0.128/25", "is1c", g.SRN), http.StatusConflict)
	wantStatus(t, "subnet outside the group", create("10.1.0.0/24", "is1c", g.SRN), http.StatusBadRequest)
	wantStatus(t, "subnet wider than the group", create("10.0.0.0/16", "is1c", g.SRN), http.StatusBadRequest)
	wantStatus(t, "subnet narrower than /28", create("10.0.2.0/29", "is1c", g.SRN), http.StatusBadRequest)
	wantStatus(t, "zone of another region", create("10.0.2.0/24", "tk1b", g.SRN), http.StatusBadRequest)
	wantStatus(t, "zone suffix that is not a letter", create("10.0.2.0/24", "is1:", g.SRN), http.StatusBadRequest)
	wantStatus(t, "region as a zone", create("10.0.2.0/24", "is1", g.SRN), http.StatusBadRequest)
	wantStatus(t, "unknown group", create("10.0.2.0/24", "is1c", "srnv1:sakura-is1:"+ns.KindSubnetGroup+":1"), http.StatusNotFound)
	wantStatus(t, "group SRN of another region", create("10.0.2.0/24", "is1c", strings.Replace(g.SRN, "sakura-is1", "sakura-tk1", 1)), http.StatusNotFound)
	wantStatus(t, "SRN of another kind", create("10.0.2.0/24", "is1c", sn.SRN), http.StatusBadRequest)
	wantStatus(t, "malformed SRN", create("10.0.2.0/24", "is1c", "nope"), http.StatusBadRequest)
	// The same range is free in another group.
	if err := create("10.0.0.0/24", "is1c", createGroup(t, client, "10.0.0.0/16").SRN); err != nil {
		t.Errorf("same range in another group: %v", err)
	}

	if err := op.Delete(ctx, parsed); err != nil {
		t.Fatal(err)
	}
	_, err = op.Read(ctx, parsed)
	wantStatus(t, "read a deleted subnet", err, http.StatusNotFound)
	wantStatus(t, "delete a deleted subnet", op.Delete(ctx, parsed), http.StatusNotFound)
	_, err = op.Update(ctx, parsed, v1.UpdateSubnet{Name: "x", Description: "y"})
	wantStatus(t, "update a deleted subnet", err, http.StatusNotFound)
}

func TestInterfaceConnection(t *testing.T) {
	srv, client := newServer(t, ns.Config{})
	ctx := t.Context()
	op := networkingsuite.NewInterfaceConnectionOp(client)
	addrOp := networkingsuite.NewAddressesOp(client)
	g := createGroup(t, client, "10.0.0.0/20")
	sn := createSubnet(t, client, g.SRN, "10.0.0.0/28", "is1c")
	subnetSRN := srn.MustParse(sn.SRN)
	nic := func(id string) srn.SRN { return srn.MustParse("srnv1:sakura-is1c:" + ns.KindInterface + ":" + id) }

	// The first four addresses of a subnet are reserved.
	c1, err := op.Create(ctx, networkingsuite.CreateInterfaceConnectionParams{InterfaceSRN: nic("1"), SubnetSRN: subnetSRN})
	if err != nil {
		t.Fatal(err)
	}
	if c1.EphemeralIPv4Address.Value != "10.0.0.4" {
		t.Errorf("first automatic address = %q, want 10.0.0.4", c1.EphemeralIPv4Address.Value)
	}
	if p := srn.MustParse(c1.SRN); p.Location != "sakura-is1c" || p.Resource != ns.KindInterfaceConnection {
		t.Errorf("unexpected SRN %s", c1.SRN)
	}
	manual := "10.0.0.5"
	c2, err := op.Create(ctx, networkingsuite.CreateInterfaceConnectionParams{InterfaceSRN: nic("2"), SubnetSRN: subnetSRN, IPAddress: &manual})
	if err != nil {
		t.Fatal(err)
	}
	if c2.EphemeralIPv4Address.Value != manual {
		t.Errorf("manual address = %q, want %s", c2.EphemeralIPv4Address.Value, manual)
	}
	c3, err := op.Create(ctx, networkingsuite.CreateInterfaceConnectionParams{InterfaceSRN: nic("3"), SubnetSRN: subnetSRN})
	if err != nil {
		t.Fatal(err)
	}
	if c3.EphemeralIPv4Address.Value != "10.0.0.6" {
		t.Errorf("automatic address after a manual one = %q, want 10.0.0.6", c3.EphemeralIPv4Address.Value)
	}

	create := func(iface srn.SRN, subnet srn.SRN, ip string) error {
		p := networkingsuite.CreateInterfaceConnectionParams{InterfaceSRN: iface, SubnetSRN: subnet}
		if ip != "" {
			p.IPAddress = &ip
		}
		_, err := op.Create(ctx, p)
		return err
	}
	wantStatus(t, "NIC already connected", create(nic("1"), subnetSRN, ""), http.StatusConflict)
	wantStatus(t, "address in use", create(nic("4"), subnetSRN, manual), http.StatusConflict)
	wantStatus(t, "reserved head address", create(nic("4"), subnetSRN, "10.0.0.3"), http.StatusBadRequest)
	wantStatus(t, "reserved last address", create(nic("4"), subnetSRN, "10.0.0.15"), http.StatusBadRequest)
	wantStatus(t, "address outside the subnet", create(nic("4"), subnetSRN, "10.0.0.16"), http.StatusBadRequest)
	wantStatus(t, "malformed address", create(nic("4"), subnetSRN, "nope"), http.StatusBadRequest)
	wantStatus(t, "NIC of another zone", create(srn.MustParse("srnv1:sakura-is1a:"+ns.KindInterface+":4"), subnetSRN, ""), http.StatusBadRequest)
	wantStatus(t, "not an interface SRN", create(subnetSRN, subnetSRN, ""), http.StatusBadRequest)
	wantStatus(t, "unknown subnet", create(nic("4"), srn.MustParse("srnv1:sakura-is1c:"+ns.KindSubnet+":1"), ""), http.StatusNotFound)

	// Each connection holds an ephemeral address, listed with the subnet's.
	all, err := addrOp.List(ctx, networkingsuite.AddressesListParams{SubnetSRN: subnetSRN})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("got %d addresses, want 3: %+v", len(all), all)
	}
	c2SRN := srn.MustParse(c2.SRN)
	own, err := addrOp.List(ctx, networkingsuite.AddressesListParams{SubnetSRN: subnetSRN, InterfaceConnectionSRN: &c2SRN})
	if err != nil {
		t.Fatal(err)
	}
	if len(own) != 1 || own[0].IPAddress != manual || own[0].AddressType != ns.AddressTypeEphemeral ||
		own[0].IPVersion != "IPv4" || own[0].Subnet.SRN != sn.SRN {
		t.Fatalf("unexpected addresses of the connection: %+v", own)
	}
	wantStatus(t, "delete an ephemeral address", addrOp.Delete(ctx, srn.MustParse(own[0].SRN)), http.StatusConflict)

	// The mock-only listing shows what the API's response leaves out.
	resp, err := http.Get(srv.TestURL() + "/_sakumock/interface-connections")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var inspected struct {
		InterfaceConnections []struct {
			SRN                  string
			EphemeralIPv4Address string
			Interface, Subnet    struct{ SRN string }
		}
	}
	if err := json.NewDecoder(resp.Body).Decode(&inspected); err != nil {
		t.Fatal(err)
	}
	if got := inspected.InterfaceConnections; len(got) != 3 || got[1].SRN != c2.SRN || got[1].EphemeralIPv4Address != manual ||
		got[1].Interface.SRN != nic("2").String() || got[1].Subnet.SRN != sn.SRN {
		t.Errorf("unexpected inspection: %+v", got)
	}

	// A subnet cannot go while a NIC is connected; disconnecting releases
	// the address for the next connection.
	subnetOp := networkingsuite.NewSubnetsOp(client)
	wantStatus(t, "delete a subnet with NICs", subnetOp.Delete(ctx, subnetSRN), http.StatusConflict)
	if err := op.Delete(ctx, srn.MustParse(c1.SRN)); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, "delete a deleted connection", op.Delete(ctx, srn.MustParse(c1.SRN)), http.StatusNotFound)
	c4, err := op.Create(ctx, networkingsuite.CreateInterfaceConnectionParams{InterfaceSRN: nic("1"), SubnetSRN: subnetSRN})
	if err != nil {
		t.Fatal(err)
	}
	if c4.EphemeralIPv4Address.Value != "10.0.0.4" {
		t.Errorf("address after a release = %q, want 10.0.0.4", c4.EphemeralIPv4Address.Value)
	}
	for _, c := range []string{c2.SRN, c3.SRN, c4.SRN} {
		if err := op.Delete(ctx, srn.MustParse(c)); err != nil {
			t.Fatal(err)
		}
	}
	if err := subnetOp.Delete(ctx, subnetSRN); err != nil {
		t.Fatal(err)
	}
}

func TestAddress(t *testing.T) {
	_, client := newServer(t, ns.Config{})
	ctx := t.Context()
	op := networkingsuite.NewAddressesOp(client)
	g := createGroup(t, client, "10.0.0.0/20")
	sn := createSubnet(t, client, g.SRN, "10.0.0.0/28", "is1c")
	subnetSRN := srn.MustParse(sn.SRN)

	a, err := op.Create(ctx, networkingsuite.AddressCreateParams{SubnetSRN: subnetSRN})
	if err != nil {
		t.Fatal(err)
	}
	if a.IPAddress != "10.0.0.4" || a.AddressType != ns.AddressTypeServiceEndpointGateway || a.IPVersion != "IPv4" || a.Subnet.SRN != sn.SRN {
		t.Errorf("unexpected address: %+v", a)
	}
	parsed := srn.MustParse(a.SRN)
	if parsed.Location != "sakura-is1c" || parsed.Resource != ns.KindAddress {
		t.Errorf("unexpected SRN %s", a.SRN)
	}
	read, err := op.Read(ctx, parsed)
	if err != nil {
		t.Fatal(err)
	}
	if *read != *a {
		t.Errorf("read = %+v, want %+v", read, a)
	}
	manual := "10.0.0.10"
	if _, err := op.Create(ctx, networkingsuite.AddressCreateParams{SubnetSRN: subnetSRN, IPAddress: &manual}); err != nil {
		t.Fatal(err)
	}
	_, err = op.Create(ctx, networkingsuite.AddressCreateParams{SubnetSRN: subnetSRN, IPAddress: &manual})
	wantStatus(t, "address in use", err, http.StatusConflict)

	// A /28 has 11 assignable addresses: 16 minus the five reserved ones.
	for range 9 {
		if _, err := op.Create(ctx, networkingsuite.AddressCreateParams{SubnetSRN: subnetSRN}); err != nil {
			t.Fatal(err)
		}
	}
	_, err = op.Create(ctx, networkingsuite.AddressCreateParams{SubnetSRN: subnetSRN})
	wantStatus(t, "subnet exhausted", err, http.StatusConflict)
	list, err := op.List(ctx, networkingsuite.AddressesListParams{SubnetSRN: subnetSRN})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 11 {
		t.Errorf("got %d addresses, want 11", len(list))
	}

	if err := op.Delete(ctx, parsed); err != nil {
		t.Fatal(err)
	}
	_, err = op.Read(ctx, parsed)
	wantStatus(t, "read a deleted address", err, http.StatusNotFound)
	wantStatus(t, "delete a deleted address", op.Delete(ctx, parsed), http.StatusNotFound)

	// Deleting a subnet removes the addresses created in it.
	if err := networkingsuite.NewSubnetsOp(client).Delete(ctx, subnetSRN); err != nil {
		t.Fatal(err)
	}
	if err := networkingsuite.NewSubnetGroupsOp(client).Delete(ctx, srn.MustParse(g.SRN)); err != nil {
		t.Fatal(err)
	}
}

// The spec declares no error response for the list operations, so the SDK
// reports their failures without a status; check them over plain HTTP.
func TestListErrors(t *testing.T) {
	srv, client := newServer(t, ns.Config{})
	g := createGroup(t, client, "10.0.0.0/20")
	sn := createSubnet(t, client, g.SRN, "10.0.0.0/24", "is1c")
	for path, want := range map[string]int{
		"/networking-suite/subnets":                                                                                                          http.StatusBadRequest,
		"/networking-suite/subnets?subnetGroupSRN=" + sn.SRN:                                                                                 http.StatusBadRequest,
		"/networking-suite/subnets?subnetGroupSRN=srnv1:sakura-is1:" + ns.KindSubnetGroup + ":1":                                             http.StatusNotFound,
		"/networking-suite/addresses":                                                                                                        http.StatusBadRequest,
		"/networking-suite/addresses?subnetSRN=srnv1:sakura-is1c:" + ns.KindSubnet + ":1":                                                    http.StatusNotFound,
		"/networking-suite/addresses?subnetSRN=" + sn.SRN + "&interfaceConnectionSRN=nope":                                                   http.StatusBadRequest,
		"/networking-suite/addresses?subnetSRN=" + sn.SRN + "&interfaceConnectionSRN=srnv1:sakura-is1c:" + ns.KindInterfaceConnection + ":1": http.StatusNotFound,
	} {
		resp, err := http.Get(srv.TestURL() + path)
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Serial    string `json:"serial"`
			ErrorCode string `json:"error_code"`
			ErrorMsg  string `json:"error_msg"`
		}
		err = json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != want || body.Serial == "" || body.ErrorMsg == "" {
			t.Errorf("GET %s = %d %+v, want %d", path, resp.StatusCode, body, want)
		}
		if want == http.StatusNotFound && body.ErrorCode != "not_found" {
			t.Errorf("GET %s error_code = %q, want not_found", path, body.ErrorCode)
		}
	}
}

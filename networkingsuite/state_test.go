package networkingsuite_test

import (
	"testing"

	networkingsuite "github.com/sacloud/sacloud-sdk-go/api/networking-suite"
	v1 "github.com/sacloud/sacloud-sdk-go/api/networking-suite/apis/v1"
	"github.com/sacloud/sacloud-sdk-go/srn"

	"github.com/sacloud/sakumock/core/coretest"
	ns "github.com/sacloud/sakumock/networkingsuite"
)

func TestStateSurvivesRestart(t *testing.T) {
	var (
		group      *v1.ReadSubnetGroup
		subnet     *v1.ReadSubnet
		connection *v1.ReadInterfaceConnection
		address    *v1.Address
	)
	nic := srn.MustParse("srnv1:sakura-is1c:" + ns.KindInterface + ":1")

	coretest.StateRestart(t, ns.Config{},
		func(t *testing.T, url string) {
			ctx := t.Context()
			client := newTestClient(t, url)
			group = createGroup(t, client, "10.0.0.0/20")
			subnet = createSubnet(t, client, group.SRN, "10.0.0.0/28", "is1c")
			subnetSRN := srn.MustParse(subnet.SRN)
			var err error
			connection, err = networkingsuite.NewInterfaceConnectionOp(client).Create(ctx,
				networkingsuite.CreateInterfaceConnectionParams{InterfaceSRN: nic, SubnetSRN: subnetSRN})
			if err != nil {
				t.Fatal(err)
			}
			address, err = networkingsuite.NewAddressesOp(client).Create(ctx, networkingsuite.AddressCreateParams{SubnetSRN: subnetSRN})
			if err != nil {
				t.Fatal(err)
			}
		},
		func(t *testing.T, url string) {
			ctx := t.Context()
			client := newTestClient(t, url)
			subnetSRN := srn.MustParse(subnet.SRN)

			g, err := networkingsuite.NewSubnetGroupsOp(client).Read(ctx, srn.MustParse(group.SRN))
			if err != nil {
				t.Fatal(err)
			}
			if *g != *group {
				t.Errorf("restored subnet group = %+v, want %+v", g, group)
			}
			subnets, err := networkingsuite.NewSubnetsOp(client).List(ctx, srn.MustParse(group.SRN))
			if err != nil {
				t.Fatal(err)
			}
			if len(subnets) != 1 || subnets[0] != *subnet {
				t.Errorf("restored subnets = %+v, want %+v", subnets, subnet)
			}

			addrOp := networkingsuite.NewAddressesOp(client)
			a, err := addrOp.Read(ctx, srn.MustParse(address.SRN))
			if err != nil {
				t.Fatal(err)
			}
			if *a != *address {
				t.Errorf("restored address = %+v, want %+v", a, address)
			}
			connSRN := srn.MustParse(connection.SRN)
			ephemeral, err := addrOp.List(ctx, networkingsuite.AddressesListParams{SubnetSRN: subnetSRN, InterfaceConnectionSRN: &connSRN})
			if err != nil {
				t.Fatal(err)
			}
			if len(ephemeral) != 1 || ephemeral[0].IPAddress != connection.EphemeralIPv4Address.Value {
				t.Errorf("restored ephemeral address = %+v, want %s", ephemeral, connection.EphemeralIPv4Address.Value)
			}

			// The restored NIC is still connected, and its address still taken.
			connOp := networkingsuite.NewInterfaceConnectionOp(client)
			_, err = connOp.Create(ctx, networkingsuite.CreateInterfaceConnectionParams{InterfaceSRN: nic, SubnetSRN: subnetSRN})
			wantStatus(t, "connect a restored NIC again", err, 409)
			_, err = addrOp.Create(ctx, networkingsuite.AddressCreateParams{SubnetSRN: subnetSRN, IPAddress: &address.IPAddress})
			wantStatus(t, "create a restored address again", err, 409)
		})
}

// A resource created after a restart never reuses a restored ID.
func TestStateRestoredIDsAreNotReused(t *testing.T) {
	seen := map[string]bool{}
	create := func(t *testing.T, url string) []string {
		t.Helper()
		client := newTestClient(t, url)
		g := createGroup(t, client, "10.0.0.0/20")
		sn := createSubnet(t, client, g.SRN, "10.0.0.0/28", "is1c")
		a, err := networkingsuite.NewAddressesOp(client).Create(t.Context(), networkingsuite.AddressCreateParams{SubnetSRN: srn.MustParse(sn.SRN)})
		if err != nil {
			t.Fatal(err)
		}
		return []string{srn.MustParse(g.SRN).ID, srn.MustParse(sn.SRN).ID, srn.MustParse(a.SRN).ID}
	}
	coretest.StateRestart(t, ns.Config{},
		func(t *testing.T, url string) {
			for _, id := range create(t, url) {
				seen[id] = true
			}
		},
		func(t *testing.T, url string) {
			for _, id := range create(t, url) {
				if seen[id] {
					t.Errorf("a new resource reused the restored ID %s", id)
				}
			}
		}, true)
}

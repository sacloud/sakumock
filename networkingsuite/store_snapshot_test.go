package networkingsuite

import (
	"strings"
	"testing"
)

// A snapshot whose records would break a later request is refused at startup.
func TestRestoreValidation(t *testing.T) {
	const group = `"subnet_groups":{"1":{"id":"1","ipv4_address_range_cidr":"10.0.0.0/16","region":"is1"}}`
	for name, tc := range map[string]struct{ snapshot, want string }{
		"IPv6 subnet": {
			`{` + group + `,"subnets":{"2":{"id":"2","ipv4_address_range_cidr":"fd00::/64","zone":"is1c","subnet_group_id":"1","region":"is1"}}}`,
			`subnet "2"`,
		},
		"subnet zone unusable in an SRN": {
			`{` + group + `,"subnets":{"2":{"id":"2","ipv4_address_range_cidr":"10.0.0.0/24","zone":"is1:","subnet_group_id":"1","region":"is1"}}}`,
			`subnet "2"`,
		},
		"subnet without its group": {
			`{"subnets":{"2":{"id":"2","ipv4_address_range_cidr":"10.0.0.0/24","zone":"is1c","subnet_group_id":"1","region":"is1"}}}`,
			`subnet group "1" is not in the snapshot`,
		},
		"group range outside the allowed ones": {
			`{"subnet_groups":{"1":{"id":"1","ipv4_address_range_cidr":"8.8.0.0/16","region":"is1"}}}`,
			`subnet group "1"`,
		},
		"group region unusable in an SRN": {
			`{"subnet_groups":{"1":{"id":"1","ipv4_address_range_cidr":"10.0.0.0/16","region":"is1:bad"}}}`,
			`subnet group "1"`,
		},
		"address without its subnet": {
			`{"addresses":{"3":{"id":"3","address_type":"SERVICE_ENDPOINT_GATEWAY_ADDRESS","ip_address":"10.0.0.4","subnet_id":"2","zone":"is1c"}}}`,
			`address "3"`,
		},
		"gateway without its subnet group": {
			`{"gateways":{"4":{"id":"4","region":"is1","subnet_group_id":"1","gateway_class_name":"GATEWAY_CLASS_SEG_PRIVATE_ACCESS_P2P"}}}`,
			`gateway "4"`,
		},
		"service route with an unknown profile": {
			`{` + group + `,"gateways":{"4":{"id":"4","region":"is1","subnet_group_id":"1","gateway_class_name":"GATEWAY_CLASS_SEG_PRIVATE_ACCESS_P2P"}},` +
				`"service_routes":{"5":{"id":"5","region":"is1","gateway_id":"4","service_access_profile_srn":"srnv1:sakura-is1:sakura.networking-suite.service-endpoint-gateway.service-access-profile:1"}}}`,
			`service route "5"`,
		},
		"subnet association without its gateway": {
			`{"subnet_associations":{"6":{"id":"6","region":"is1","zone":"is1c","gateway_id":"4","subnet_id":"2","address_id":"3"}}}`,
			`subnet association "6"`,
		},
	} {
		s := NewMemoryStore(nil)
		err := s.Restore([]byte(tc.snapshot))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Restore error = %v, want one mentioning %s", name, err, tc.want)
		}
		if len(s.groups)+len(s.subnets)+len(s.addresses)+len(s.gateways)+len(s.routes)+len(s.associations) != 0 {
			t.Errorf("%s: a refused snapshot changed the store", name)
		}
	}
}

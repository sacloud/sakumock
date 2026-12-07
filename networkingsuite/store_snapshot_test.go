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
	} {
		s := NewMemoryStore(nil)
		err := s.Restore([]byte(tc.snapshot))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Restore error = %v, want one mentioning %s", name, err, tc.want)
		}
		if len(s.groups)+len(s.subnets)+len(s.addresses) != 0 {
			t.Errorf("%s: a refused snapshot changed the store", name)
		}
	}
}

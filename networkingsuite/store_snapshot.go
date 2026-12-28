package networkingsuite

import (
	"encoding/json"
	"fmt"
)

// storeSnapshot is the store's form in the state file (--state-dir).
type storeSnapshot struct {
	SubnetGroups         map[string]*SubnetGroup         `json:"subnet_groups"`
	Subnets              map[string]*Subnet              `json:"subnets"`
	InterfaceConnections map[string]*InterfaceConnection `json:"interface_connections"`
	Addresses            map[string]*Address             `json:"addresses"`
	Gateways             map[string]*Gateway             `json:"gateways"`
	ServiceRoutes        map[string]*ServiceRoute        `json:"service_routes"`
	SubnetAssociations   map[string]*SubnetAssociation   `json:"subnet_associations"`
}

// Snapshot returns every subnet group, subnet, interface connection, address,
// gateway, service route and subnet association as JSON, for core.StateFile.
func (s *MemoryStore) Snapshot() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return json.MarshalIndent(storeSnapshot{
		SubnetGroups:         s.groups,
		Subnets:              s.subnets,
		InterfaceConnections: s.connections,
		Addresses:            s.addresses,
		Gateways:             s.gateways,
		ServiceRoutes:        s.routes,
		SubnetAssociations:   s.associations,
	}, "", "  ")
}

// Restore replaces the store's state with a snapshot, and advances the ID
// generator past the restored IDs so new resources never reuse one. It
// refuses a snapshot whose records do not refer to each other consistently,
// since such a record would fail later at request time.
func (s *MemoryStore) Restore(data []byte) error {
	var snap storeSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return err
	}
	if snap.SubnetGroups == nil {
		snap.SubnetGroups = make(map[string]*SubnetGroup)
	}
	if snap.Subnets == nil {
		snap.Subnets = make(map[string]*Subnet)
	}
	if snap.InterfaceConnections == nil {
		snap.InterfaceConnections = make(map[string]*InterfaceConnection)
	}
	if snap.Addresses == nil {
		snap.Addresses = make(map[string]*Address)
	}
	if snap.Gateways == nil {
		snap.Gateways = make(map[string]*Gateway)
	}
	if snap.ServiceRoutes == nil {
		snap.ServiceRoutes = make(map[string]*ServiceRoute)
	}
	if snap.SubnetAssociations == nil {
		snap.SubnetAssociations = make(map[string]*SubnetAssociation)
	}

	for id, g := range snap.SubnetGroups {
		if g == nil || g.ID != id {
			return fmt.Errorf("subnet group %q: record is missing or has a different id", id)
		}
		if _, err := parseSubnetGroupRange(g.CIDR); err != nil {
			return fmt.Errorf("subnet group %q: %w", id, err)
		}
		if !validLocation(g.Region) {
			return fmt.Errorf("subnet group %q: %q is not a region code", id, g.Region)
		}
	}
	for id, sn := range snap.Subnets {
		if sn == nil || sn.ID != id {
			return fmt.Errorf("subnet %q: record is missing or has a different id", id)
		}
		if _, err := parseRange(sn.CIDR); err != nil {
			return fmt.Errorf("subnet %q: %w", id, err)
		}
		if !validLocation(sn.Zone) {
			return fmt.Errorf("subnet %q: %q is not a zone code", id, sn.Zone)
		}
		if g, ok := snap.SubnetGroups[sn.SubnetGroupID]; !ok || g.Region != sn.Region {
			return fmt.Errorf("subnet %q: subnet group %q is not in the snapshot", id, sn.SubnetGroupID)
		}
	}
	for id, a := range snap.Addresses {
		if a == nil || a.ID != id {
			return fmt.Errorf("address %q: record is missing or has a different id", id)
		}
		if _, ok := snap.Subnets[a.SubnetID]; !ok {
			return fmt.Errorf("address %q: subnet %q is not in the snapshot", id, a.SubnetID)
		}
		if c, ok := snap.InterfaceConnections[a.InterfaceConnectionID]; a.InterfaceConnectionID != "" && (!ok || c == nil || c.AddressID != id) {
			return fmt.Errorf("address %q: interface connection %q is not in the snapshot", id, a.InterfaceConnectionID)
		}
	}
	for id, c := range snap.InterfaceConnections {
		if c == nil || c.ID != id {
			return fmt.Errorf("interface connection %q: record is missing or has a different id", id)
		}
		if _, ok := snap.Subnets[c.SubnetID]; !ok {
			return fmt.Errorf("interface connection %q: subnet %q is not in the snapshot", id, c.SubnetID)
		}
		if a, ok := snap.Addresses[c.AddressID]; !ok || a.InterfaceConnectionID != id {
			return fmt.Errorf("interface connection %q: address %q is not in the snapshot", id, c.AddressID)
		}
	}
	for id, g := range snap.Gateways {
		if g == nil || g.ID != id {
			return fmt.Errorf("gateway %q: record is missing or has a different id", id)
		}
		if group, ok := snap.SubnetGroups[g.SubnetGroupID]; !ok || group.Region != g.Region {
			return fmt.Errorf("gateway %q: subnet group %q is not in the snapshot", id, g.SubnetGroupID)
		}
	}
	for id, r := range snap.ServiceRoutes {
		if r == nil || r.ID != id {
			return fmt.Errorf("service route %q: record is missing or has a different id", id)
		}
		g, ok := snap.Gateways[r.GatewayID]
		if !ok || g.Region != r.Region {
			return fmt.Errorf("service route %q: gateway %q is not in the snapshot", id, r.GatewayID)
		}
		if err := checkProfile(g, r.ProfileSRN); err != nil {
			return fmt.Errorf("service route %q: %w", id, err)
		}
	}
	for id, a := range snap.SubnetAssociations {
		if a == nil || a.ID != id {
			return fmt.Errorf("subnet association %q: record is missing or has a different id", id)
		}
		if g, ok := snap.Gateways[a.GatewayID]; !ok || g.Region != a.Region {
			return fmt.Errorf("subnet association %q: gateway %q is not in the snapshot", id, a.GatewayID)
		}
		if sn, ok := snap.Subnets[a.SubnetID]; !ok || sn.Zone != a.Zone {
			return fmt.Errorf("subnet association %q: subnet %q is not in the snapshot", id, a.SubnetID)
		}
		if addr, ok := snap.Addresses[a.AddressID]; !ok || addr.SubnetID != a.SubnetID {
			return fmt.Errorf("subnet association %q: address %q is not in the snapshot", id, a.AddressID)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.gateways = snap.Gateways
	s.routes = snap.ServiceRoutes
	s.associations = snap.SubnetAssociations
	for id := range s.gateways {
		s.ids.Observe(id)
	}
	for id := range s.routes {
		s.ids.Observe(id)
	}
	for id := range s.associations {
		s.ids.Observe(id)
	}
	s.groups = snap.SubnetGroups
	s.subnets = snap.Subnets
	s.connections = snap.InterfaceConnections
	s.addresses = snap.Addresses
	for id := range s.groups {
		s.ids.Observe(id)
	}
	for id := range s.subnets {
		s.ids.Observe(id)
	}
	for id := range s.connections {
		s.ids.Observe(id)
	}
	for id := range s.addresses {
		s.ids.Observe(id)
	}
	return nil
}

package networkingsuite

import (
	"cmp"
	"fmt"
	"log/slog"
	"net/netip"
	"slices"
	"sync"

	"github.com/sacloud/sakumock/core"
)

var _ Store = (*MemoryStore)(nil)

// MemoryStore is the in-memory Store implementation.
type MemoryStore struct {
	mu          sync.RWMutex
	groups      map[string]*SubnetGroup
	subnets     map[string]*Subnet
	connections map[string]*InterfaceConnection
	addresses   map[string]*Address
	// gateways, routes and associations are the service endpoint gateway
	// (SEG) API's resources; see seg_store.go.
	gateways     map[string]*Gateway
	routes       map[string]*ServiceRoute
	associations map[string]*SubnetAssociation
	ids          *core.IDGenerator
	logger       *slog.Logger
}

// NewMemoryStore returns an empty store.
func NewMemoryStore(logger *slog.Logger) *MemoryStore {
	if logger == nil {
		logger = slog.Default()
	}
	return &MemoryStore{
		groups:       make(map[string]*SubnetGroup),
		subnets:      make(map[string]*Subnet),
		connections:  make(map[string]*InterfaceConnection),
		addresses:    make(map[string]*Address),
		gateways:     make(map[string]*Gateway),
		routes:       make(map[string]*ServiceRoute),
		associations: make(map[string]*SubnetAssociation),
		ids:          core.NewIDGenerator(core.DefaultIDBase()),
		logger:       logger,
	}
}

// sorted returns the values of m ordered by ID. Generated IDs are sequential
// decimal strings of equal width, so this is creation order.
func sorted[T any](m map[string]*T, keep func(*T) bool) []T {
	ids := make([]string, 0, len(m))
	for id, v := range m {
		if keep == nil || keep(v) {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b))
	})
	out := make([]T, 0, len(ids))
	for _, id := range ids {
		out = append(out, *m[id])
	}
	return out
}

// CreateSubnetGroup stores a new subnet group.
func (s *MemoryStore) CreateSubnetGroup(in SubnetGroupInput) (SubnetGroup, error) {
	if !validLocation(in.Region) {
		return SubnetGroup{}, fmt.Errorf("%w: %q is not a region code", ErrInvalid, in.Region)
	}
	p, err := parseSubnetGroupRange(in.CIDR)
	if err != nil {
		return SubnetGroup{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	g := &SubnetGroup{ID: s.ids.Next(), Name: in.Name, Description: in.Description, CIDR: p.String(), Region: in.Region}
	s.groups[g.ID] = g
	return *g, nil
}

// ListSubnetGroups returns every subnet group, oldest first.
func (s *MemoryStore) ListSubnetGroups() []SubnetGroup {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sorted(s.groups, nil)
}

// ReadSubnetGroup returns the subnet group with the given ID.
func (s *MemoryStore) ReadSubnetGroup(id string) (SubnetGroup, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	g, ok := s.groups[id]
	if !ok {
		return SubnetGroup{}, fmt.Errorf("subnet group %s: %w", id, ErrNotFound)
	}
	return *g, nil
}

// UpdateSubnetGroup replaces the name and description of a subnet group.
func (s *MemoryStore) UpdateSubnetGroup(id, name, description string) (SubnetGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.groups[id]
	if !ok {
		return SubnetGroup{}, fmt.Errorf("subnet group %s: %w", id, ErrNotFound)
	}
	g.Name, g.Description = name, description
	return *g, nil
}

// DeleteSubnetGroup removes a subnet group, which must have no subnet and no
// gateway left.
func (s *MemoryStore) DeleteSubnetGroup(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.groups[id]; !ok {
		return fmt.Errorf("subnet group %s: %w", id, ErrNotFound)
	}
	for _, sn := range s.subnets {
		if sn.SubnetGroupID == id {
			return fmt.Errorf("%w: subnet group %s still has subnets (e.g. %s)", ErrConflict, id, sn.ID)
		}
	}
	for _, g := range s.gateways {
		if g.SubnetGroupID == id {
			return fmt.Errorf("%w: subnet group %s still has gateways (e.g. %s)", ErrConflict, id, g.ID)
		}
	}
	delete(s.groups, id)
	return nil
}

// groupBySRN resolves a subnet group SRN. The caller holds the lock.
func (s *MemoryStore) groupBySRN(ref string) (*SubnetGroup, error) {
	location, id, err := parseSRN(ref, KindSubnetGroup)
	if err != nil {
		return nil, err
	}
	g, ok := s.groups[id]
	if !ok || g.Region != location {
		return nil, fmt.Errorf("subnet group %s: %w", ref, ErrNotFound)
	}
	return g, nil
}

// subnetBySRN resolves a subnet SRN. The caller holds the lock.
func (s *MemoryStore) subnetBySRN(ref string) (*Subnet, error) {
	location, id, err := parseSRN(ref, KindSubnet)
	if err != nil {
		return nil, err
	}
	sn, ok := s.subnets[id]
	if !ok || sn.Zone != location {
		return nil, fmt.Errorf("subnet %s: %w", ref, ErrNotFound)
	}
	return sn, nil
}

// CreateSubnet stores a new subnet under a subnet group. Its range must lie
// within the group's and overlap no sibling's, and its zone must be in the
// group's region.
func (s *MemoryStore) CreateSubnet(in SubnetInput) (Subnet, error) {
	p, err := parseRange(in.CIDR)
	if err != nil {
		return Subnet{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	g, err := s.groupBySRN(in.SubnetGroupSRN)
	if err != nil {
		return Subnet{}, err
	}
	if !zoneInRegion(in.Zone, g.Region) {
		return Subnet{}, fmt.Errorf("%w: zone %q is not in the subnet group's region %s", ErrInvalid, in.Zone, g.Region)
	}
	if !contains(netip.MustParsePrefix(g.CIDR), p) {
		return Subnet{}, fmt.Errorf("%w: %s is outside the subnet group's range %s", ErrInvalid, p, g.CIDR)
	}
	for _, sibling := range s.subnets {
		if sibling.SubnetGroupID == g.ID && netip.MustParsePrefix(sibling.CIDR).Overlaps(p) {
			return Subnet{}, fmt.Errorf("%w: %s overlaps subnet %s (%s)", ErrConflict, p, sibling.ID, sibling.CIDR)
		}
	}
	sn := &Subnet{
		ID: s.ids.Next(), Name: in.Name, Description: in.Description, CIDR: p.String(),
		Zone: in.Zone, SubnetGroupID: g.ID, Region: g.Region,
	}
	s.subnets[sn.ID] = sn
	return *sn, nil
}

// ListSubnets returns the subnets of a subnet group, oldest first.
func (s *MemoryStore) ListSubnets(subnetGroupSRN string) ([]Subnet, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	g, err := s.groupBySRN(subnetGroupSRN)
	if err != nil {
		return nil, err
	}
	return sorted(s.subnets, func(sn *Subnet) bool { return sn.SubnetGroupID == g.ID }), nil
}

// ReadSubnet returns the subnet with the given ID.
func (s *MemoryStore) ReadSubnet(id string) (Subnet, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sn, ok := s.subnets[id]
	if !ok {
		return Subnet{}, fmt.Errorf("subnet %s: %w", id, ErrNotFound)
	}
	return *sn, nil
}

// UpdateSubnet replaces the name and description of a subnet.
func (s *MemoryStore) UpdateSubnet(id, name, description string) (Subnet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sn, ok := s.subnets[id]
	if !ok {
		return Subnet{}, fmt.Errorf("subnet %s: %w", id, ErrNotFound)
	}
	sn.Name, sn.Description = name, description
	return *sn, nil
}

// DeleteSubnet removes a subnet, which must have no NIC connected and no
// gateway associated. The addresses created in it are removed with it.
func (s *MemoryStore) DeleteSubnet(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.subnets[id]; !ok {
		return fmt.Errorf("subnet %s: %w", id, ErrNotFound)
	}
	for _, c := range s.connections {
		if c.SubnetID == id {
			return fmt.Errorf("%w: subnet %s still has NICs connected (e.g. interface connection %s)", ErrConflict, id, c.ID)
		}
	}
	for _, a := range s.associations {
		if a.SubnetID == id {
			return fmt.Errorf("%w: subnet %s is still associated with a gateway (subnet association %s)", ErrConflict, id, a.ID)
		}
	}
	for addrID, a := range s.addresses {
		if a.SubnetID == id {
			delete(s.addresses, addrID)
		}
	}
	delete(s.subnets, id)
	return nil
}

// assign records a new address in a subnet. The caller holds the lock.
func (s *MemoryStore) assign(sn *Subnet, addressType string, requested *string) (*Address, error) {
	used := make(map[string]bool)
	for _, a := range s.addresses {
		if a.SubnetID == sn.ID {
			used[a.IPAddress] = true
		}
	}
	ip, err := allocate(netip.MustParsePrefix(sn.CIDR), used, requested)
	if err != nil {
		return nil, err
	}
	a := &Address{ID: s.ids.Next(), Type: addressType, IPAddress: ip, SubnetID: sn.ID, Zone: sn.Zone}
	s.addresses[a.ID] = a
	return a, nil
}

// CreateInterfaceConnection connects a server NIC to a subnet of the same
// zone and assigns it an ephemeral address. The NIC itself is not looked up:
// the mock has no IaaS API, so any interface SRN is accepted once.
func (s *MemoryStore) CreateInterfaceConnection(interfaceSRN, subnetSRN string, ipAddress *string) (InterfaceConnection, error) {
	zone, _, err := parseSRN(interfaceSRN, KindInterface)
	if err != nil {
		return InterfaceConnection{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sn, err := s.subnetBySRN(subnetSRN)
	if err != nil {
		return InterfaceConnection{}, err
	}
	if zone != sn.Zone {
		return InterfaceConnection{}, fmt.Errorf("%w: the interface is in zone %s but the subnet is in %s", ErrInvalid, zone, sn.Zone)
	}
	for _, c := range s.connections {
		if c.InterfaceSRN == interfaceSRN {
			return InterfaceConnection{}, fmt.Errorf("%w: %s is already connected (interface connection %s)", ErrConflict, interfaceSRN, c.ID)
		}
	}
	a, err := s.assign(sn, AddressTypeEphemeral, ipAddress)
	if err != nil {
		return InterfaceConnection{}, err
	}
	c := &InterfaceConnection{
		ID: s.ids.Next(), InterfaceSRN: interfaceSRN, SubnetID: sn.ID, Zone: sn.Zone,
		AddressID: a.ID, IPAddress: a.IPAddress,
	}
	a.InterfaceConnectionID = c.ID
	s.connections[c.ID] = c
	return *c, nil
}

// ListInterfaceConnections returns every interface connection, oldest first.
func (s *MemoryStore) ListInterfaceConnections() []InterfaceConnection {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sorted(s.connections, nil)
}

// DeleteInterfaceConnection disconnects a NIC and releases its ephemeral
// address.
func (s *MemoryStore) DeleteInterfaceConnection(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.connections[id]
	if !ok {
		return fmt.Errorf("interface connection %s: %w", id, ErrNotFound)
	}
	delete(s.addresses, c.AddressID)
	delete(s.connections, id)
	return nil
}

// CreateAddress assigns a service endpoint gateway address in a subnet.
func (s *MemoryStore) CreateAddress(subnetSRN string, ipAddress *string) (Address, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sn, err := s.subnetBySRN(subnetSRN)
	if err != nil {
		return Address{}, err
	}
	a, err := s.assign(sn, AddressTypeServiceEndpointGateway, ipAddress)
	if err != nil {
		return Address{}, err
	}
	return *a, nil
}

// ListAddresses returns the addresses assigned in a subnet, oldest first,
// optionally only the one of an interface connection.
func (s *MemoryStore) ListAddresses(subnetSRN string, interfaceConnectionSRN *string) ([]Address, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sn, err := s.subnetBySRN(subnetSRN)
	if err != nil {
		return nil, err
	}
	connID := ""
	if interfaceConnectionSRN != nil {
		zone, id, err := parseSRN(*interfaceConnectionSRN, KindInterfaceConnection)
		if err != nil {
			return nil, err
		}
		if c, ok := s.connections[id]; !ok || c.Zone != zone {
			return nil, fmt.Errorf("interface connection %s: %w", *interfaceConnectionSRN, ErrNotFound)
		}
		connID = id
	}
	return sorted(s.addresses, func(a *Address) bool {
		return a.SubnetID == sn.ID && (interfaceConnectionSRN == nil || a.InterfaceConnectionID == connID)
	}), nil
}

// ReadAddress returns the address with the given ID.
func (s *MemoryStore) ReadAddress(id string) (Address, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.addresses[id]
	if !ok {
		return Address{}, fmt.Errorf("address %s: %w", id, ErrNotFound)
	}
	return *a, nil
}

// DeleteAddress removes a service endpoint gateway address, which must not be
// the endpoint of a subnet association. An ephemeral address is released only
// by deleting its interface connection.
func (s *MemoryStore) DeleteAddress(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.addresses[id]
	if !ok {
		return fmt.Errorf("address %s: %w", id, ErrNotFound)
	}
	if a.Type != AddressTypeServiceEndpointGateway {
		return fmt.Errorf("%w: address %s is an %s; delete interface connection %s to release it", ErrConflict, id, a.Type, a.InterfaceConnectionID)
	}
	for _, assoc := range s.associations {
		if assoc.AddressID == id {
			return fmt.Errorf("%w: address %s is the endpoint of subnet association %s", ErrConflict, id, assoc.ID)
		}
	}
	delete(s.addresses, id)
	return nil
}

// Close releases the resources held by the store.
func (s *MemoryStore) Close() error { return nil }

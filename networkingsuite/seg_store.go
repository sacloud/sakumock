package networkingsuite

import (
	"errors"
	"fmt"
)

// Resource type identifiers of the service endpoint gateway (SEG) API.
const (
	KindGateway              = "sakura.networking-suite.service-endpoint-gateway.gateway"
	KindServiceAccessProfile = "sakura.networking-suite.service-endpoint-gateway.service-access-profile"
	KindServiceRoute         = "sakura.networking-suite.service-endpoint-gateway.service-route"
	KindSubnetAssociation    = "sakura.networking-suite.service-endpoint-gateway.subnet-association"
)

// GatewayClassPrivateAccessP2P is the only gateway class the API defines.
const GatewayClassPrivateAccessP2P = "GATEWAY_CLASS_SEG_PRIVATE_ACCESS_P2P"

// Statuses of the resources the mock reports. Creation and deletion complete
// within the request, so the transitional and failed statuses never appear.
const (
	GatewayStatusCreated           = "GATEWAY_STATUS_CREATED"
	SubnetAssociationStatusCreated = "SUBNET_ASSOCIATION_STATUS_CREATED"
)

// The limits the manual publishes under "ゲートウェイ・サービスルートの制限"
// (https://manual.sakura.ad.jp/cloud/network/nws-seg/spec.html), and the
// per-zone one the API spec states for subnet associations.
const (
	maxGatewaysPerSubnetGroup   = 3
	maxServiceRoutesPerGateway  = 1
	maxAssociationsPerGateway   = 4
	maxAssociationsPerZone      = 2
	maxAssociationsPerSubnet    = 1
	conflictCodeState           = "NWSSEG-409-0002"
	conflictCodeInUse           = "NWSSEG-409-0003"
	conflictTitleInUse          = "Resource in use"
	conflictTitleGatewayLimit   = "Gateway limit exceeded"
	conflictTitleRouteLimit     = "Service route limit exceeded"
	conflictTitleAssocLimit     = "Subnet association limit exceeded"
	conflictTitleAssocSubnetMax = "Subnet association subnet limit exceeded"
)

// segError is a store error of the SEG API carrying what its problem details
// need: the request field at fault for ErrInvalid, the code and title of the
// conflict for ErrConflict.
type segError struct {
	base   error
	field  string
	code   string
	title  string
	detail string
}

func (e *segError) Error() string { return e.detail }
func (e *segError) Unwrap() error { return e.base }

func segInvalid(field, format string, args ...any) error {
	return &segError{base: ErrInvalid, field: field, detail: fmt.Sprintf(format, args...)}
}

func segConflict(code, title, format string, args ...any) error {
	return &segError{base: ErrConflict, code: code, title: title, detail: fmt.Sprintf(format, args...)}
}

// segRef turns the error of resolving a referenced SRN into the API's 400 on
// the given request field: the SEG spec declares no 404 for the operations
// that take references in their body.
func segRef(field string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrNotFound) {
		return segInvalid(field, "%s does not exist", trimNotFound(err))
	}
	return segInvalid(field, "%s", err.Error())
}

// trimNotFound returns the subject of a "<subject>: not found" store error.
func trimNotFound(err error) string {
	msg := err.Error()
	if suffix := ": " + ErrNotFound.Error(); len(msg) > len(suffix) && msg[len(msg)-len(suffix):] == suffix {
		return msg[:len(msg)-len(suffix)]
	}
	return msg
}

// Gateway is a stored service endpoint gateway, a region-scoped resource
// under a subnet group.
type Gateway struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	Region        string `json:"region"`
	SubnetGroupID string `json:"subnet_group_id"`
	Class         string `json:"gateway_class_name"`
}

// SRN returns the gateway's Sakura resource name.
func (g Gateway) SRN() string { return formatSRN(g.Region, KindGateway, g.ID) }

// SubnetGroupSRN returns the Sakura resource name of the parent subnet group.
func (g Gateway) SubnetGroupSRN() string {
	return formatSRN(g.Region, KindSubnetGroup, g.SubnetGroupID)
}

// GatewayInput holds the fields a client sets when creating a gateway.
type GatewayInput struct {
	Name           string
	Description    string
	Region         string
	SubnetGroupSRN string
	Class          string
}

// ServiceAccessProfileListener is a host and port a service access profile
// makes reachable.
type ServiceAccessProfileListener struct {
	HostnameTemplate string
	Port             int
	Protocol         string
}

// ServiceAccessProfile is a service a gateway can route to. Profiles are
// seeded (see segProfiles), not stored.
type ServiceAccessProfile struct {
	ID          string
	Name        string
	Description string
	Region      string
	Zones       []string
	Class       string
	Listeners   []ServiceAccessProfileListener
}

// SRN returns the profile's Sakura resource name.
func (p ServiceAccessProfile) SRN() string {
	return formatSRN(p.Region, KindServiceAccessProfile, p.ID)
}

// segProfiles is the service access profile catalog. The real service
// registers a profile for every Database Suite instance of the account; the
// mock offers one fixed profile, taken from the example in the API spec.
var segProfiles = []ServiceAccessProfile{{
	ID:          "4567890126",
	Name:        "db-suite-987654321098-ssjpuqju",
	Description: "データベーススイート 987654321098",
	Region:      "is1",
	Zones:       []string{"is1a"},
	Class:       GatewayClassPrivateAccessP2P,
	Listeners: []ServiceAccessProfileListener{
		{HostnameTemplate: "*", Port: 3306, Protocol: "TCP"},
		{HostnameTemplate: "*", Port: 13306, Protocol: "TCP"},
	},
}}

// profileBySRN resolves a service access profile SRN.
func profileBySRN(ref string) (ServiceAccessProfile, error) {
	location, id, err := parseSRN(ref, KindServiceAccessProfile)
	if err != nil {
		return ServiceAccessProfile{}, err
	}
	for _, p := range segProfiles {
		if p.ID == id && p.Region == location {
			return p, nil
		}
	}
	return ServiceAccessProfile{}, fmt.Errorf("service access profile %s: %w", ref, ErrNotFound)
}

// ServiceRoute is a stored service route: the service access profile a
// gateway routes to.
type ServiceRoute struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Region    string `json:"region"`
	GatewayID string `json:"gateway_id"`
	// ProfileSRN is the SRN of the routed service access profile.
	ProfileSRN string `json:"service_access_profile_srn"`
}

// SRN returns the service route's Sakura resource name.
func (r ServiceRoute) SRN() string { return formatSRN(r.Region, KindServiceRoute, r.ID) }

// GatewaySRN returns the Sakura resource name of the route's gateway.
func (r ServiceRoute) GatewaySRN() string { return formatSRN(r.Region, KindGateway, r.GatewayID) }

// ServiceRouteInput holds the fields a client sets when creating a service
// route.
type ServiceRouteInput struct {
	Name       string
	GatewaySRN string
	Region     string
	ProfileSRN string
}

// SubnetAssociation is a stored association of a gateway with a subnet: the
// gateway's endpoint in that subnet, at a service endpoint gateway address.
type SubnetAssociation struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Region    string `json:"region"`
	Zone      string `json:"zone"`
	GatewayID string `json:"gateway_id"`
	SubnetID  string `json:"subnet_id"`
	AddressID string `json:"address_id"`
}

// SRN returns the subnet association's Sakura resource name.
func (a SubnetAssociation) SRN() string {
	return formatSRN(a.Region, KindSubnetAssociation, a.ID)
}

// GatewaySRN returns the Sakura resource name of the associated gateway.
func (a SubnetAssociation) GatewaySRN() string {
	return formatSRN(a.Region, KindGateway, a.GatewayID)
}

// SubnetSRN returns the Sakura resource name of the associated subnet.
func (a SubnetAssociation) SubnetSRN() string { return formatSRN(a.Zone, KindSubnet, a.SubnetID) }

// AddressSRN returns the Sakura resource name of the endpoint's address.
func (a SubnetAssociation) AddressSRN() string { return formatSRN(a.Zone, KindAddress, a.AddressID) }

// SubnetAssociationInput holds the fields a client sets when creating a
// subnet association.
type SubnetAssociationInput struct {
	Name       string
	GatewaySRN string
	Zone       string
	SubnetSRN  string
	AddressSRN string
}

// SEGStore is the storage backend of the service endpoint gateway API, kept
// apart from Store so that Store stays as it was published. MemoryStore
// implements both, sharing the subnet groups, subnets and addresses the SEG
// resources refer to. A gatewaySRN filter is nil for every gateway.
type SEGStore interface {
	CreateGateway(in GatewayInput) (Gateway, error)
	ListGateways() []Gateway
	ReadGateway(id string) (Gateway, error)
	UpdateGateway(id, name, description string) (Gateway, error)
	DeleteGateway(id string) error

	CreateServiceRoute(in ServiceRouteInput) (ServiceRoute, error)
	ListServiceRoutes(gatewaySRN *string) ([]ServiceRoute, error)
	ReadServiceRoute(id string) (ServiceRoute, error)
	UpdateServiceRoute(id, profileSRN string) (ServiceRoute, error)
	DeleteServiceRoute(id string) error

	CreateSubnetAssociation(in SubnetAssociationInput) (SubnetAssociation, error)
	ListSubnetAssociations(gatewaySRN *string) ([]SubnetAssociation, error)
	ReadSubnetAssociation(id string) (SubnetAssociation, error)
	DeleteSubnetAssociation(id string) error
}

var _ SEGStore = (*MemoryStore)(nil)

// gatewayBySRN resolves a gateway SRN. The caller holds the lock.
func (s *MemoryStore) gatewayBySRN(ref string) (*Gateway, error) {
	location, id, err := parseSRN(ref, KindGateway)
	if err != nil {
		return nil, err
	}
	g, ok := s.gateways[id]
	if !ok || g.Region != location {
		return nil, fmt.Errorf("gateway %s: %w", ref, ErrNotFound)
	}
	return g, nil
}

// gatewayFilter turns the gateway_srn list filter into a gateway ID. A
// well-formed SRN naming no gateway matches nothing. The caller holds the
// lock.
func (s *MemoryStore) gatewayFilter(gatewaySRN *string) (id string, filtered bool, err error) {
	if gatewaySRN == nil {
		return "", false, nil
	}
	g, err := s.gatewayBySRN(*gatewaySRN)
	if errors.Is(err, ErrNotFound) {
		return "", true, nil
	}
	if err != nil {
		return "", false, segInvalid("gateway_srn", "%s", err.Error())
	}
	return g.ID, true, nil
}

// CreateGateway stores a new gateway under a subnet group of the same region.
func (s *MemoryStore) CreateGateway(in GatewayInput) (Gateway, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	group, err := s.groupBySRN(in.SubnetGroupSRN)
	if err != nil {
		return Gateway{}, segRef("subnet_group.srn", err)
	}
	if in.Region != group.Region {
		return Gateway{}, segInvalid("region.code", "region %q is not the subnet group's region %s", in.Region, group.Region)
	}
	n := 0
	for _, g := range s.gateways {
		if g.SubnetGroupID == group.ID {
			n++
		}
	}
	if n >= maxGatewaysPerSubnetGroup {
		return Gateway{}, segConflict(conflictCodeState, conflictTitleGatewayLimit,
			"subnet group %s already has %d gateways", group.ID, maxGatewaysPerSubnetGroup)
	}
	g := &Gateway{
		ID: s.ids.Next(), Name: in.Name, Description: in.Description,
		Region: group.Region, SubnetGroupID: group.ID, Class: in.Class,
	}
	s.gateways[g.ID] = g
	return *g, nil
}

// ListGateways returns every gateway, oldest first.
func (s *MemoryStore) ListGateways() []Gateway {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sorted(s.gateways, nil)
}

// ReadGateway returns the gateway with the given ID.
func (s *MemoryStore) ReadGateway(id string) (Gateway, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	g, ok := s.gateways[id]
	if !ok {
		return Gateway{}, fmt.Errorf("gateway %s: %w", id, ErrNotFound)
	}
	return *g, nil
}

// UpdateGateway replaces the name and description of a gateway.
func (s *MemoryStore) UpdateGateway(id, name, description string) (Gateway, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.gateways[id]
	if !ok {
		return Gateway{}, fmt.Errorf("gateway %s: %w", id, ErrNotFound)
	}
	g.Name, g.Description = name, description
	return *g, nil
}

// DeleteGateway removes a gateway, which must have no service route and no
// subnet association left.
func (s *MemoryStore) DeleteGateway(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.gateways[id]; !ok {
		return fmt.Errorf("gateway %s: %w", id, ErrNotFound)
	}
	for _, r := range s.routes {
		if r.GatewayID == id {
			return segConflict(conflictCodeInUse, conflictTitleInUse, "gateway %s still has service route %s", id, r.ID)
		}
	}
	for _, a := range s.associations {
		if a.GatewayID == id {
			return segConflict(conflictCodeInUse, conflictTitleInUse, "gateway %s still has subnet association %s", id, a.ID)
		}
	}
	delete(s.gateways, id)
	return nil
}

// checkProfile resolves the profile of a route on gateway g, which must be of
// the gateway's region and class.
func checkProfile(g *Gateway, profileSRN string) error {
	const field = "rule.backend.service_access_profile.srn"
	p, err := profileBySRN(profileSRN)
	if err != nil {
		return segRef(field, err)
	}
	if p.Region != g.Region {
		return segInvalid(field, "the service access profile is in region %s but the gateway is in %s", p.Region, g.Region)
	}
	if p.Class != g.Class {
		return segInvalid(field, "the service access profile's class %s is not the gateway's %s", p.Class, g.Class)
	}
	return nil
}

// CreateServiceRoute stores a new service route on a gateway.
func (s *MemoryStore) CreateServiceRoute(in ServiceRouteInput) (ServiceRoute, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, err := s.gatewayBySRN(in.GatewaySRN)
	if err != nil {
		return ServiceRoute{}, segRef("gateway.srn", err)
	}
	if in.Region != g.Region {
		return ServiceRoute{}, segInvalid("region.code", "region %q is not the gateway's region %s", in.Region, g.Region)
	}
	if err := checkProfile(g, in.ProfileSRN); err != nil {
		return ServiceRoute{}, err
	}
	n := 0
	for _, r := range s.routes {
		if r.GatewayID == g.ID {
			n++
		}
	}
	if n >= maxServiceRoutesPerGateway {
		return ServiceRoute{}, segConflict(conflictCodeState, conflictTitleRouteLimit,
			"gateway %s already has %d service route(s)", g.ID, maxServiceRoutesPerGateway)
	}
	r := &ServiceRoute{ID: s.ids.Next(), Name: in.Name, Region: g.Region, GatewayID: g.ID, ProfileSRN: in.ProfileSRN}
	s.routes[r.ID] = r
	return *r, nil
}

// ListServiceRoutes returns the service routes, oldest first, optionally only
// those of a gateway.
func (s *MemoryStore) ListServiceRoutes(gatewaySRN *string) ([]ServiceRoute, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, filtered, err := s.gatewayFilter(gatewaySRN)
	if err != nil {
		return nil, err
	}
	return sorted(s.routes, func(r *ServiceRoute) bool { return !filtered || r.GatewayID == id }), nil
}

// ReadServiceRoute returns the service route with the given ID.
func (s *MemoryStore) ReadServiceRoute(id string) (ServiceRoute, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.routes[id]
	if !ok {
		return ServiceRoute{}, fmt.Errorf("service route %s: %w", id, ErrNotFound)
	}
	return *r, nil
}

// UpdateServiceRoute replaces the service access profile of a service route.
func (s *MemoryStore) UpdateServiceRoute(id, profileSRN string) (ServiceRoute, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.routes[id]
	if !ok {
		return ServiceRoute{}, fmt.Errorf("service route %s: %w", id, ErrNotFound)
	}
	if err := checkProfile(s.gateways[r.GatewayID], profileSRN); err != nil {
		return ServiceRoute{}, err
	}
	r.ProfileSRN = profileSRN
	return *r, nil
}

// DeleteServiceRoute removes a service route.
func (s *MemoryStore) DeleteServiceRoute(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.routes[id]; !ok {
		return fmt.Errorf("service route %s: %w", id, ErrNotFound)
	}
	delete(s.routes, id)
	return nil
}

// addressBySRN resolves an address SRN. The caller holds the lock.
func (s *MemoryStore) addressBySRN(ref string) (*Address, error) {
	location, id, err := parseSRN(ref, KindAddress)
	if err != nil {
		return nil, err
	}
	a, ok := s.addresses[id]
	if !ok || a.Zone != location {
		return nil, fmt.Errorf("address %s: %w", ref, ErrNotFound)
	}
	return a, nil
}

// CreateSubnetAssociation associates a gateway with a subnet of its subnet
// group, with a service endpoint gateway address of that subnet as the
// endpoint.
func (s *MemoryStore) CreateSubnetAssociation(in SubnetAssociationInput) (SubnetAssociation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, err := s.gatewayBySRN(in.GatewaySRN)
	if err != nil {
		return SubnetAssociation{}, segRef("gateway.srn", err)
	}
	sn, err := s.subnetBySRN(in.SubnetSRN)
	if err != nil {
		return SubnetAssociation{}, segRef("subnet.srn", err)
	}
	if sn.SubnetGroupID != g.SubnetGroupID {
		return SubnetAssociation{}, segInvalid("subnet.srn", "subnet %s is not in the gateway's subnet group %s", sn.ID, g.SubnetGroupID)
	}
	if in.Zone != sn.Zone {
		return SubnetAssociation{}, segInvalid("zone.code", "zone %q is not the subnet's zone %s", in.Zone, sn.Zone)
	}
	addr, err := s.addressBySRN(in.AddressSRN)
	if err != nil {
		return SubnetAssociation{}, segRef("address.srn", err)
	}
	if addr.SubnetID != sn.ID {
		return SubnetAssociation{}, segInvalid("address.srn", "address %s is not in subnet %s", addr.ID, sn.ID)
	}
	if addr.Type != AddressTypeServiceEndpointGateway {
		return SubnetAssociation{}, segInvalid("address.srn", "address %s is an %s, not a %s", addr.ID, addr.Type, AddressTypeServiceEndpointGateway)
	}
	perGateway, perZone := 0, 0
	for _, a := range s.associations {
		if a.SubnetID == sn.ID {
			return SubnetAssociation{}, segConflict(conflictCodeState, conflictTitleAssocSubnetMax,
				"subnet %s already has %d subnet association(s)", sn.ID, maxAssociationsPerSubnet)
		}
		if a.GatewayID == g.ID {
			perGateway++
			if a.Zone == sn.Zone {
				perZone++
			}
		}
	}
	if perGateway >= maxAssociationsPerGateway {
		return SubnetAssociation{}, segConflict(conflictCodeState, conflictTitleAssocLimit,
			"gateway %s already has %d subnet associations", g.ID, maxAssociationsPerGateway)
	}
	if perZone >= maxAssociationsPerZone {
		return SubnetAssociation{}, segConflict(conflictCodeState, conflictTitleAssocLimit,
			"gateway %s already has %d subnet associations in zone %s", g.ID, maxAssociationsPerZone, sn.Zone)
	}
	a := &SubnetAssociation{
		ID: s.ids.Next(), Name: in.Name, Region: g.Region, Zone: sn.Zone,
		GatewayID: g.ID, SubnetID: sn.ID, AddressID: addr.ID,
	}
	s.associations[a.ID] = a
	return *a, nil
}

// ListSubnetAssociations returns the subnet associations, oldest first,
// optionally only those of a gateway.
func (s *MemoryStore) ListSubnetAssociations(gatewaySRN *string) ([]SubnetAssociation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, filtered, err := s.gatewayFilter(gatewaySRN)
	if err != nil {
		return nil, err
	}
	return sorted(s.associations, func(a *SubnetAssociation) bool { return !filtered || a.GatewayID == id }), nil
}

// ReadSubnetAssociation returns the subnet association with the given ID.
func (s *MemoryStore) ReadSubnetAssociation(id string) (SubnetAssociation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.associations[id]
	if !ok {
		return SubnetAssociation{}, fmt.Errorf("subnet association %s: %w", id, ErrNotFound)
	}
	return *a, nil
}

// DeleteSubnetAssociation removes a subnet association. Its address stays.
func (s *MemoryStore) DeleteSubnetAssociation(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.associations[id]; !ok {
		return fmt.Errorf("subnet association %s: %w", id, ErrNotFound)
	}
	delete(s.associations, id)
	return nil
}

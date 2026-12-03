package networkingsuite

import "errors"

var (
	// ErrNotFound reports a resource, or a resource a request refers to, that
	// does not exist.
	ErrNotFound = errors.New("not found")
	// ErrInvalid reports a request the store refuses for its content (an
	// address range outside the allowed ones, a malformed SRN, ...).
	ErrInvalid = errors.New("invalid request")
	// ErrConflict reports a request that collides with the current state (an
	// overlapping range, an address in use, a resource still referenced).
	ErrConflict = errors.New("conflict")
)

// Resource type identifiers, the third field of an SRN.
const (
	KindSubnetGroup         = "sakura.networking-suite.subnet-group"
	KindSubnet              = "sakura.networking-suite.subnet"
	KindInterfaceConnection = "sakura.networking-suite.interface-connection"
	KindAddress             = "sakura.networking-suite.address"
	KindInterface           = "sakura.iaas.interface"
)

// Address types.
const (
	AddressTypeEphemeral              = "EPHEMERAL_ADDRESS"
	AddressTypeServiceEndpointGateway = "SERVICE_ENDPOINT_GATEWAY_ADDRESS"
)

// SubnetGroup is a stored subnet group, a region-scoped resource. The json
// tags of the stored types are their form in the state file (--state-dir),
// not in API responses.
type SubnetGroup struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	CIDR        string `json:"ipv4_address_range_cidr"`
	Region      string `json:"region"`
}

// SRN returns the subnet group's Sakura resource name.
func (g SubnetGroup) SRN() string { return formatSRN(g.Region, KindSubnetGroup, g.ID) }

// SubnetGroupInput holds the fields a client sets when creating a subnet group.
type SubnetGroupInput struct {
	Name        string
	Description string
	CIDR        string
	Region      string
}

// Subnet is a stored subnet, a zone-scoped resource under a subnet group.
type Subnet struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	CIDR          string `json:"ipv4_address_range_cidr"`
	Zone          string `json:"zone"`
	SubnetGroupID string `json:"subnet_group_id"`
	// Region is the parent subnet group's region.
	Region string `json:"region"`
}

// SRN returns the subnet's Sakura resource name.
func (s Subnet) SRN() string { return formatSRN(s.Zone, KindSubnet, s.ID) }

// SubnetGroupSRN returns the Sakura resource name of the parent subnet group.
func (s Subnet) SubnetGroupSRN() string {
	return formatSRN(s.Region, KindSubnetGroup, s.SubnetGroupID)
}

// SubnetInput holds the fields a client sets when creating a subnet.
type SubnetInput struct {
	Name           string
	Description    string
	CIDR           string
	Zone           string
	SubnetGroupSRN string
}

// InterfaceConnection is a stored connection of a server NIC to a subnet. Its
// ephemeral address is stored as an Address of its own.
type InterfaceConnection struct {
	ID           string `json:"id"`
	InterfaceSRN string `json:"interface_srn"`
	SubnetID     string `json:"subnet_id"`
	Zone         string `json:"zone"`
	AddressID    string `json:"address_id"`
	// IPAddress is the ephemeral address, the same as the Address record's.
	IPAddress string `json:"ip_address"`
}

// SRN returns the interface connection's Sakura resource name.
func (c InterfaceConnection) SRN() string {
	return formatSRN(c.Zone, KindInterfaceConnection, c.ID)
}

// SubnetSRN returns the Sakura resource name of the connected subnet.
func (c InterfaceConnection) SubnetSRN() string { return formatSRN(c.Zone, KindSubnet, c.SubnetID) }

// Address is an IP address assigned in a subnet.
type Address struct {
	ID        string `json:"id"`
	Type      string `json:"address_type"`
	IPAddress string `json:"ip_address"`
	SubnetID  string `json:"subnet_id"`
	Zone      string `json:"zone"`
	// InterfaceConnectionID is set for an ephemeral address only.
	InterfaceConnectionID string `json:"interface_connection_id,omitempty"`
}

// SRN returns the address's Sakura resource name.
func (a Address) SRN() string { return formatSRN(a.Zone, KindAddress, a.ID) }

// SubnetSRN returns the Sakura resource name of the subnet the address is in.
func (a Address) SubnetSRN() string { return formatSRN(a.Zone, KindSubnet, a.SubnetID) }

// Store is the storage backend of the Networking Suite mock. SRN arguments
// are taken as the client sent them; ID arguments are the last field of an
// SRN, as used in request paths. A nil ipAddress asks for the lowest free
// address of the subnet.
type Store interface {
	CreateSubnetGroup(in SubnetGroupInput) (SubnetGroup, error)
	ListSubnetGroups() []SubnetGroup
	ReadSubnetGroup(id string) (SubnetGroup, error)
	UpdateSubnetGroup(id, name, description string) (SubnetGroup, error)
	DeleteSubnetGroup(id string) error

	CreateSubnet(in SubnetInput) (Subnet, error)
	ListSubnets(subnetGroupSRN string) ([]Subnet, error)
	ReadSubnet(id string) (Subnet, error)
	UpdateSubnet(id, name, description string) (Subnet, error)
	DeleteSubnet(id string) error

	CreateInterfaceConnection(interfaceSRN, subnetSRN string, ipAddress *string) (InterfaceConnection, error)
	ListInterfaceConnections() []InterfaceConnection
	DeleteInterfaceConnection(id string) error

	CreateAddress(subnetSRN string, ipAddress *string) (Address, error)
	ListAddresses(subnetSRN string, interfaceConnectionSRN *string) ([]Address, error)
	ReadAddress(id string) (Address, error)
	DeleteAddress(id string) error

	Close() error
}

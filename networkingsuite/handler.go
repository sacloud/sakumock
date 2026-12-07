package networkingsuite

import (
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/sacloud/sakumock/core"
)

// JSON types matching the Networking Suite OpenAPI spec.

type regionJSON struct {
	Code string `json:"Code"`
}

type zoneJSON struct {
	Code string `json:"Code"`
}

// srnRefJSON is the spec's SakuraResourceNameRef: a reference to a resource
// by its SRN.
type srnRefJSON struct {
	SRN string `json:"SRN"`
}

type createSubnetGroupRequest struct {
	Name        string     `json:"Name"`
	Description string     `json:"Description"`
	CIDR        string     `json:"IPv4AddressRangeCIDR"`
	Region      regionJSON `json:"Region"`
}

// updateRequest is the body of both update operations: only the name and the
// description of a subnet group or a subnet can change.
type updateRequest struct {
	Name        string `json:"Name"`
	Description string `json:"Description"`
}

type subnetGroupJSON struct {
	SRN         string     `json:"SRN"`
	Name        string     `json:"Name"`
	Description string     `json:"Description"`
	CIDR        string     `json:"IPv4AddressRangeCIDR"`
	Region      regionJSON `json:"Region"`
}

type subnetGroupResponse struct {
	SubnetGroup subnetGroupJSON `json:"SubnetGroup"`
}

type subnetGroupListResponse struct {
	Total        int               `json:"Total"`
	From         int               `json:"From"`
	Count        int               `json:"Count"`
	SubnetGroups []subnetGroupJSON `json:"SubnetGroups"`
}

type createSubnetRequest struct {
	Name        string     `json:"Name"`
	Description string     `json:"Description"`
	CIDR        string     `json:"IPv4AddressRangeCIDR"`
	Zone        zoneJSON   `json:"Zone"`
	SubnetGroup srnRefJSON `json:"SubnetGroup"`
}

type subnetJSON struct {
	SRN         string     `json:"SRN"`
	Name        string     `json:"Name"`
	Description string     `json:"Description"`
	CIDR        string     `json:"IPv4AddressRangeCIDR"`
	Zone        zoneJSON   `json:"Zone"`
	SubnetGroup srnRefJSON `json:"SubnetGroup"`
}

type subnetResponse struct {
	Subnet subnetJSON `json:"Subnet"`
}

type subnetListResponse struct {
	Total   int          `json:"Total"`
	From    int          `json:"From"`
	Count   int          `json:"Count"`
	Subnets []subnetJSON `json:"Subnets"`
}

type createInterfaceConnectionRequest struct {
	EphemeralIPv4Address *string    `json:"EphemeralIPv4Address"`
	Interface            srnRefJSON `json:"Interface"`
	Subnet               srnRefJSON `json:"Subnet"`
}

type interfaceConnectionJSON struct {
	SRN                  string `json:"SRN"`
	EphemeralIPv4Address string `json:"EphemeralIPv4Address"`
}

type interfaceConnectionResponse struct {
	InterfaceConnection interfaceConnectionJSON `json:"InterfaceConnection"`
}

// inspectedInterfaceConnectionJSON is an interface connection as listed by
// the mock-only GET /_sakumock/interface-connections, with the NIC and the
// subnet the API's own response leaves out.
type inspectedInterfaceConnectionJSON struct {
	SRN                  string     `json:"SRN"`
	EphemeralIPv4Address string     `json:"EphemeralIPv4Address"`
	Interface            srnRefJSON `json:"Interface"`
	Subnet               srnRefJSON `json:"Subnet"`
}

type inspectedInterfaceConnectionsResponse struct {
	InterfaceConnections []inspectedInterfaceConnectionJSON `json:"InterfaceConnections"`
}

type createAddressRequest struct {
	AddressType string     `json:"AddressType"`
	IPVersion   string     `json:"IPVersion"`
	IPAddress   *string    `json:"IPAddress"`
	Subnet      srnRefJSON `json:"Subnet"`
}

type addressJSON struct {
	SRN         string     `json:"SRN"`
	AddressType string     `json:"AddressType"`
	IPVersion   string     `json:"IPVersion"`
	IPAddress   string     `json:"IPAddress"`
	Subnet      srnRefJSON `json:"Subnet"`
}

type addressResponse struct {
	Address addressJSON `json:"Address"`
}

type addressListResponse struct {
	Total     int           `json:"Total"`
	From      int           `json:"From"`
	Count     int           `json:"Count"`
	Addresses []addressJSON `json:"Addresses"`
}

// errorJSON is the spec's ApiError.
type errorJSON struct {
	Serial    string `json:"serial"`
	ErrorCode string `json:"error_code"`
	ErrorMsg  string `json:"error_msg"`
}

// writeError writes the spec's ApiError. The spec declares neither the
// statuses nor the error_code values, so error_code is the status text in
// snake case (not_found, conflict, ...), and serial a random identifier of
// the occurrence.
func writeError(w http.ResponseWriter, status int, msg string) {
	core.WriteJSON(w, status, errorJSON{
		Serial:    strings.ReplaceAll(uuid.NewString(), "-", ""),
		ErrorCode: strings.ReplaceAll(strings.ToLower(http.StatusText(status)), " ", "_"),
		ErrorMsg:  msg,
	})
}

// writeStoreError maps a store error to its status.
func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrConflict):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrInvalid):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func (s *Server) buildMux() *http.ServeMux {
	mux := http.NewServeMux()
	for _, r := range s.routeTable() {
		mux.HandleFunc(r.Method+" "+r.Path, r.Handler)
	}
	return mux
}

// ServeHTTP dispatches the request to the matching route and logs the result.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	core.APILatency(r, s.latency)
	rw := core.NewResponseRecorder(w)
	s.mux.ServeHTTP(rw, r)
	s.state.SaveAfter(r)
	s.logger.Info("request", core.RequestLogArgs(r, rw)...)
}

// Subnet groups

func subnetGroupToJSON(g SubnetGroup) subnetGroupJSON {
	return subnetGroupJSON{
		SRN: g.SRN(), Name: g.Name, Description: g.Description, CIDR: g.CIDR,
		Region: regionJSON{Code: g.Region},
	}
}

func (s *Server) handleCreateSubnetGroup(w http.ResponseWriter, r *http.Request) {
	var req createSubnetGroupRequest
	if err := core.ReadJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	g, err := s.store.CreateSubnetGroup(SubnetGroupInput{
		Name: req.Name, Description: req.Description, CIDR: req.CIDR, Region: req.Region.Code,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusCreated, subnetGroupResponse{SubnetGroup: subnetGroupToJSON(g)})
}

func (s *Server) handleListSubnetGroups(w http.ResponseWriter, _ *http.Request) {
	groups := s.store.ListSubnetGroups()
	items := make([]subnetGroupJSON, 0, len(groups))
	for _, g := range groups {
		items = append(items, subnetGroupToJSON(g))
	}
	core.WriteJSON(w, http.StatusOK, subnetGroupListResponse{Total: len(items), Count: len(items), SubnetGroups: items})
}

func (s *Server) handleReadSubnetGroup(w http.ResponseWriter, r *http.Request) {
	g, err := s.store.ReadSubnetGroup(r.PathValue("subnetgroupid"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, subnetGroupResponse{SubnetGroup: subnetGroupToJSON(g)})
}

func (s *Server) handleUpdateSubnetGroup(w http.ResponseWriter, r *http.Request) {
	var req updateRequest
	if err := core.ReadJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	g, err := s.store.UpdateSubnetGroup(r.PathValue("subnetgroupid"), req.Name, req.Description)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, subnetGroupResponse{SubnetGroup: subnetGroupToJSON(g)})
}

func (s *Server) handleDeleteSubnetGroup(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteSubnetGroup(r.PathValue("subnetgroupid")); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Subnets

func subnetToJSON(sn Subnet) subnetJSON {
	return subnetJSON{
		SRN: sn.SRN(), Name: sn.Name, Description: sn.Description, CIDR: sn.CIDR,
		Zone:        zoneJSON{Code: sn.Zone},
		SubnetGroup: srnRefJSON{SRN: sn.SubnetGroupSRN()},
	}
}

func (s *Server) handleCreateSubnet(w http.ResponseWriter, r *http.Request) {
	var req createSubnetRequest
	if err := core.ReadJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sn, err := s.store.CreateSubnet(SubnetInput{
		Name: req.Name, Description: req.Description, CIDR: req.CIDR,
		Zone: req.Zone.Code, SubnetGroupSRN: req.SubnetGroup.SRN,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusCreated, subnetResponse{Subnet: subnetToJSON(sn)})
}

func (s *Server) handleListSubnets(w http.ResponseWriter, r *http.Request) {
	subnets, err := s.store.ListSubnets(r.URL.Query().Get("subnetGroupSRN"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	items := make([]subnetJSON, 0, len(subnets))
	for _, sn := range subnets {
		items = append(items, subnetToJSON(sn))
	}
	core.WriteJSON(w, http.StatusOK, subnetListResponse{Total: len(items), Count: len(items), Subnets: items})
}

func (s *Server) handleReadSubnet(w http.ResponseWriter, r *http.Request) {
	sn, err := s.store.ReadSubnet(r.PathValue("subnetid"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, subnetResponse{Subnet: subnetToJSON(sn)})
}

func (s *Server) handleUpdateSubnet(w http.ResponseWriter, r *http.Request) {
	var req updateRequest
	if err := core.ReadJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sn, err := s.store.UpdateSubnet(r.PathValue("subnetid"), req.Name, req.Description)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, subnetResponse{Subnet: subnetToJSON(sn)})
}

func (s *Server) handleDeleteSubnet(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteSubnet(r.PathValue("subnetid")); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Interface connections

func (s *Server) handleCreateInterfaceConnection(w http.ResponseWriter, r *http.Request) {
	var req createInterfaceConnectionRequest
	if err := core.ReadJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	c, err := s.store.CreateInterfaceConnection(req.Interface.SRN, req.Subnet.SRN, req.EphemeralIPv4Address)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusCreated, interfaceConnectionResponse{
		InterfaceConnection: interfaceConnectionJSON{SRN: c.SRN(), EphemeralIPv4Address: c.IPAddress},
	})
}

func (s *Server) handleDeleteInterfaceConnection(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteInterfaceConnection(r.PathValue("interfaceconnectionid")); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleInspectInterfaceConnections(w http.ResponseWriter, _ *http.Request) {
	conns := s.store.ListInterfaceConnections()
	items := make([]inspectedInterfaceConnectionJSON, 0, len(conns))
	for _, c := range conns {
		items = append(items, inspectedInterfaceConnectionJSON{
			SRN: c.SRN(), EphemeralIPv4Address: c.IPAddress,
			Interface: srnRefJSON{SRN: c.InterfaceSRN},
			Subnet:    srnRefJSON{SRN: c.SubnetSRN()},
		})
	}
	core.WriteJSON(w, http.StatusOK, inspectedInterfaceConnectionsResponse{InterfaceConnections: items})
}

// Addresses

func addressToJSON(a Address) addressJSON {
	return addressJSON{
		SRN: a.SRN(), AddressType: a.Type, IPVersion: "IPv4", IPAddress: a.IPAddress,
		Subnet: srnRefJSON{SRN: a.SubnetSRN()},
	}
}

func (s *Server) handleCreateAddress(w http.ResponseWriter, r *http.Request) {
	var req createAddressRequest
	if err := core.ReadJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	a, err := s.store.CreateAddress(req.Subnet.SRN, req.IPAddress)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusCreated, addressResponse{Address: addressToJSON(a)})
}

func (s *Server) handleListAddresses(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var conn *string
	if q.Has("interfaceConnectionSRN") {
		v := q.Get("interfaceConnectionSRN")
		conn = &v
	}
	addresses, err := s.store.ListAddresses(q.Get("subnetSRN"), conn)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	items := make([]addressJSON, 0, len(addresses))
	for _, a := range addresses {
		items = append(items, addressToJSON(a))
	}
	core.WriteJSON(w, http.StatusOK, addressListResponse{Total: len(items), Count: len(items), Addresses: items})
}

func (s *Server) handleReadAddress(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.ReadAddress(r.PathValue("addressid"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, addressResponse{Address: addressToJSON(a)})
}

func (s *Server) handleDeleteAddress(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteAddress(r.PathValue("addressid")); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

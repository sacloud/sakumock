package networkingsuite

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/sacloud/sakumock/core"
)

// JSON types matching the service endpoint gateway (SEG) OpenAPI spec. Unlike
// the Networking Suite API the SEG API names its fields in snake case.

type segCodeJSON struct {
	Code string `json:"code"`
}

type segRefJSON struct {
	SRN string `json:"srn"`
}

type createGatewayRequest struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Region      segCodeJSON `json:"region"`
	SubnetGroup segRefJSON  `json:"subnet_group"`
	Class       string      `json:"gateway_class_name"`
}

type updateGatewayRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type gatewayJSON struct {
	SRN         string      `json:"srn"`
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	Region      segCodeJSON `json:"region"`
	SubnetGroup segRefJSON  `json:"subnet_group"`
	Class       string      `json:"gateway_class_name"`
	Status      string      `json:"status"`
}

type gatewayResponse struct {
	Gateway gatewayJSON `json:"gateway"`
}

type gatewayListResponse struct {
	Items      []gatewayJSON `json:"items"`
	NextCursor string        `json:"next_cursor,omitempty"`
}

type listenerJSON struct {
	HostnameTemplate string `json:"hostname_template"`
	Port             int    `json:"port"`
	Protocol         string `json:"protocol"`
}

type serviceAccessProfileJSON struct {
	SRN         string         `json:"srn"`
	Region      segCodeJSON    `json:"region"`
	Zones       []string       `json:"available_zone_codes"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Class       string         `json:"gateway_class_name"`
	Listeners   []listenerJSON `json:"listeners"`
}

type serviceAccessProfileListResponse struct {
	Items      []serviceAccessProfileJSON `json:"items"`
	NextCursor string                     `json:"next_cursor,omitempty"`
}

type serviceRouteBackendJSON struct {
	ServiceAccessProfile segRefJSON `json:"service_access_profile"`
}

type serviceRouteRuleJSON struct {
	Backend serviceRouteBackendJSON `json:"backend"`
}

type createServiceRouteRequest struct {
	Name    string               `json:"name"`
	Gateway segRefJSON           `json:"gateway"`
	Region  segCodeJSON          `json:"region"`
	Rule    serviceRouteRuleJSON `json:"rule"`
}

type updateServiceRouteRequest struct {
	Rule serviceRouteRuleJSON `json:"rule"`
}

type serviceRouteJSON struct {
	SRN     string               `json:"srn"`
	Name    string               `json:"name"`
	Gateway segRefJSON           `json:"gateway"`
	Region  segCodeJSON          `json:"region"`
	Rule    serviceRouteRuleJSON `json:"rule"`
}

type serviceRouteResponse struct {
	ServiceRoute serviceRouteJSON `json:"service_route"`
}

type serviceRouteListResponse struct {
	Items      []serviceRouteJSON `json:"items"`
	NextCursor string             `json:"next_cursor,omitempty"`
}

type createSubnetAssociationRequest struct {
	Name    string      `json:"name"`
	Gateway segRefJSON  `json:"gateway"`
	Zone    segCodeJSON `json:"zone"`
	Subnet  segRefJSON  `json:"subnet"`
	Address segRefJSON  `json:"address"`
}

type subnetAssociationJSON struct {
	SRN                 string             `json:"srn"`
	Name                string             `json:"name"`
	Gateway             segRefJSON         `json:"gateway"`
	Zone                segCodeJSON        `json:"zone"`
	Subnet              segRefJSON         `json:"subnet"`
	Address             segRefJSON         `json:"address"`
	Status              string             `json:"status"`
	ActiveServiceRoutes []serviceRouteJSON `json:"active_service_routes"`
}

type subnetAssociationResponse struct {
	SubnetAssociation subnetAssociationJSON `json:"subnet_association"`
}

type subnetAssociationListResponse struct {
	Items      []subnetAssociationJSON `json:"items"`
	NextCursor string                  `json:"next_cursor,omitempty"`
}

// apiErrorDetailJSON is the spec's ApiErrorDetail.
type apiErrorDetailJSON struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

// problemJSON is the spec's RFC 7807 problem details.
type problemJSON struct {
	Title  string               `json:"title"`
	Detail string               `json:"detail"`
	Status int                  `json:"status"`
	Code   string               `json:"code"`
	Errors []apiErrorDetailJSON `json:"errors,omitempty"`
}

// segProblemTitles are the titles the spec's error table gives each status.
// 409 has several; "Invalid resource state" is the one without a more
// specific title.
var segProblemTitles = map[int]string{
	http.StatusBadRequest:          "Invalid request",
	http.StatusUnauthorized:        "Authentication failed",
	http.StatusForbidden:           "Permission denied",
	http.StatusNotFound:            "Resource not found",
	http.StatusConflict:            "Invalid resource state",
	499:                            "Request canceled",
	http.StatusInternalServerError: "Internal server error",
	http.StatusServiceUnavailable:  "Service unavailable",
	http.StatusGatewayTimeout:      "Gateway timeout",
}

// writeProblem writes problem details for a status with the code and title
// of the spec's error table. A status the table does not list (429, 501, an
// injected fault) follows the same pattern: NWSSEG-<status>-0001 and the
// status text.
func writeProblem(w http.ResponseWriter, status int, detail string) {
	p := problemJSON{Detail: detail, Status: status}
	if status == http.StatusConflict {
		p.Code = conflictCodeState
	}
	writeProblemJSON(w, p)
}

// writeProblemJSON writes p, filling in a code and title left empty.
func writeProblemJSON(w http.ResponseWriter, p problemJSON) {
	if p.Code == "" {
		p.Code = fmt.Sprintf("NWSSEG-%d-0001", p.Status)
	}
	if p.Title == "" {
		p.Title = segProblemTitles[p.Status]
	}
	if p.Title == "" {
		p.Title = http.StatusText(p.Status)
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	if err := json.NewEncoder(w).Encode(p); err != nil {
		slog.Error("failed to write response", "error", err)
	}
}

// writeSEGStoreError maps a store error to its problem details.
func writeSEGStoreError(w http.ResponseWriter, err error) {
	p := problemJSON{Detail: err.Error(), Status: http.StatusInternalServerError}
	switch {
	case errors.Is(err, ErrNotFound):
		p.Status = http.StatusNotFound
	case errors.Is(err, ErrConflict):
		p.Status, p.Code = http.StatusConflict, conflictCodeState
	case errors.Is(err, ErrInvalid):
		p.Status = http.StatusBadRequest
	}
	if se, ok := errors.AsType[*segError](err); ok {
		if se.code != "" {
			p.Code, p.Title = se.code, se.title
		}
		if se.field != "" {
			p.Errors = []apiErrorDetailJSON{{Field: se.field, Reason: se.detail}}
		}
	}
	writeProblemJSON(w, p)
}

// Pagination

// segDefaultLimit is the page size when the request gives no limit. The spec
// leaves the server default open; the mock uses the maximum.
const segDefaultLimit = 100

// segCursor is the decoded form of a page cursor: the ID of the last item of
// the previous page.
type segCursor struct {
	ID string `json:"id"`
}

// idAfter reports whether ID a sorts after b in creation order (see sorted).
func idAfter(a, b string) bool {
	return len(a) > len(b) || (len(a) == len(b) && a > b)
}

// paginate cuts the page the request's cursor and limit ask for out of items,
// which are in creation order, and returns the cursor of the next page ("" on
// the last one).
func paginate[T any](r *http.Request, items []T, id func(T) string) ([]T, string, error) {
	q := r.URL.Query()
	limit := segDefaultLimit
	if q.Has("limit") {
		n, err := strconv.Atoi(q.Get("limit"))
		if err != nil || n < 1 || n > segDefaultLimit {
			return nil, "", segInvalid("limit", "limit must be an integer between 1 and %d", segDefaultLimit)
		}
		limit = n
	}
	if q.Has("cursor") {
		raw, err := base64.RawURLEncoding.DecodeString(q.Get("cursor"))
		var c segCursor
		if err != nil || json.Unmarshal(raw, &c) != nil || c.ID == "" {
			return nil, "", segInvalid("cursor", "cursor is not a next_cursor value of this API")
		}
		start := len(items)
		for i, item := range items {
			if idAfter(id(item), c.ID) {
				start = i
				break
			}
		}
		items = items[start:]
	}
	if len(items) <= limit {
		return items, "", nil
	}
	items = items[:limit]
	raw, err := json.Marshal(segCursor{ID: id(items[limit-1])})
	if err != nil {
		return nil, "", err
	}
	return items, base64.RawURLEncoding.EncodeToString(raw), nil
}

// optionalQuery returns a query parameter, or nil when it is absent.
func optionalQuery(r *http.Request, name string) *string {
	if !r.URL.Query().Has(name) {
		return nil
	}
	v := r.URL.Query().Get(name)
	return &v
}

func mapSlice[T, U any](in []T, f func(T) U) []U {
	out := make([]U, 0, len(in))
	for _, v := range in {
		out = append(out, f(v))
	}
	return out
}

// Gateways

func gatewayToJSON(g Gateway) gatewayJSON {
	return gatewayJSON{
		SRN: g.SRN(), Name: g.Name, Description: g.Description,
		Region:      segCodeJSON{Code: g.Region},
		SubnetGroup: segRefJSON{SRN: g.SubnetGroupSRN()},
		Class:       g.Class, Status: GatewayStatusCreated,
	}
}

func (s *Server) handleCreateGateway(w http.ResponseWriter, r *http.Request) {
	var req createGatewayRequest
	if err := core.ReadJSON(r, &req); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	g, err := s.store.CreateGateway(GatewayInput{
		Name: req.Name, Description: req.Description, Region: req.Region.Code,
		SubnetGroupSRN: req.SubnetGroup.SRN, Class: req.Class,
	})
	if err != nil {
		writeSEGStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusCreated, gatewayResponse{Gateway: gatewayToJSON(g)})
}

func (s *Server) handleListGateways(w http.ResponseWriter, r *http.Request) {
	page, next, err := paginate(r, s.store.ListGateways(), func(g Gateway) string { return g.ID })
	if err != nil {
		writeSEGStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, gatewayListResponse{Items: mapSlice(page, gatewayToJSON), NextCursor: next})
}

func (s *Server) handleReadGateway(w http.ResponseWriter, r *http.Request) {
	g, err := s.store.ReadGateway(r.PathValue("gateway_id"))
	if err != nil {
		writeSEGStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, gatewayResponse{Gateway: gatewayToJSON(g)})
}

func (s *Server) handleUpdateGateway(w http.ResponseWriter, r *http.Request) {
	var req updateGatewayRequest
	if err := core.ReadJSON(r, &req); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	g, err := s.store.UpdateGateway(r.PathValue("gateway_id"), req.Name, req.Description)
	if err != nil {
		writeSEGStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, gatewayResponse{Gateway: gatewayToJSON(g)})
}

func (s *Server) handleDeleteGateway(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteGateway(r.PathValue("gateway_id")); err != nil {
		writeSEGStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Service access profiles

func (s *Server) handleListServiceAccessProfiles(w http.ResponseWriter, r *http.Request) {
	page, next, err := paginate(r, segProfiles, func(p ServiceAccessProfile) string { return p.ID })
	if err != nil {
		writeSEGStoreError(w, err)
		return
	}
	items := mapSlice(page, func(p ServiceAccessProfile) serviceAccessProfileJSON {
		return serviceAccessProfileJSON{
			SRN: p.SRN(), Region: segCodeJSON{Code: p.Region}, Zones: p.Zones,
			Name: p.Name, Description: p.Description, Class: p.Class,
			Listeners: mapSlice(p.Listeners, func(l ServiceAccessProfileListener) listenerJSON {
				return listenerJSON{HostnameTemplate: l.HostnameTemplate, Port: l.Port, Protocol: l.Protocol}
			}),
		}
	})
	core.WriteJSON(w, http.StatusOK, serviceAccessProfileListResponse{Items: items, NextCursor: next})
}

// Service routes

func serviceRouteToJSON(sr ServiceRoute) serviceRouteJSON {
	return serviceRouteJSON{
		SRN: sr.SRN(), Name: sr.Name,
		Gateway: segRefJSON{SRN: sr.GatewaySRN()},
		Region:  segCodeJSON{Code: sr.Region},
		Rule: serviceRouteRuleJSON{Backend: serviceRouteBackendJSON{
			ServiceAccessProfile: segRefJSON{SRN: sr.ProfileSRN},
		}},
	}
}

func (s *Server) handleCreateServiceRoute(w http.ResponseWriter, r *http.Request) {
	var req createServiceRouteRequest
	if err := core.ReadJSON(r, &req); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	sr, err := s.store.CreateServiceRoute(ServiceRouteInput{
		Name: req.Name, GatewaySRN: req.Gateway.SRN, Region: req.Region.Code,
		ProfileSRN: req.Rule.Backend.ServiceAccessProfile.SRN,
	})
	if err != nil {
		writeSEGStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusCreated, serviceRouteResponse{ServiceRoute: serviceRouteToJSON(sr)})
}

func (s *Server) handleListServiceRoutes(w http.ResponseWriter, r *http.Request) {
	routes, err := s.store.ListServiceRoutes(optionalQuery(r, "gateway_srn"))
	if err != nil {
		writeSEGStoreError(w, err)
		return
	}
	page, next, err := paginate(r, routes, func(sr ServiceRoute) string { return sr.ID })
	if err != nil {
		writeSEGStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, serviceRouteListResponse{Items: mapSlice(page, serviceRouteToJSON), NextCursor: next})
}

func (s *Server) handleReadServiceRoute(w http.ResponseWriter, r *http.Request) {
	sr, err := s.store.ReadServiceRoute(r.PathValue("service_route_id"))
	if err != nil {
		writeSEGStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, serviceRouteResponse{ServiceRoute: serviceRouteToJSON(sr)})
}

func (s *Server) handleUpdateServiceRoute(w http.ResponseWriter, r *http.Request) {
	var req updateServiceRouteRequest
	if err := core.ReadJSON(r, &req); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	sr, err := s.store.UpdateServiceRoute(r.PathValue("service_route_id"), req.Rule.Backend.ServiceAccessProfile.SRN)
	if err != nil {
		writeSEGStoreError(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, serviceRouteResponse{ServiceRoute: serviceRouteToJSON(sr)})
}

func (s *Server) handleDeleteServiceRoute(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteServiceRoute(r.PathValue("service_route_id")); err != nil {
		writeSEGStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Subnet associations

// subnetAssociationToJSON renders an association with the service routes of
// its gateway, which all apply to it at once in the mock.
func (s *Server) subnetAssociationToJSON(a SubnetAssociation) (subnetAssociationJSON, error) {
	gatewaySRN := a.GatewaySRN()
	routes, err := s.store.ListServiceRoutes(&gatewaySRN)
	if err != nil {
		return subnetAssociationJSON{}, err
	}
	return subnetAssociationJSON{
		SRN: a.SRN(), Name: a.Name,
		Gateway:             segRefJSON{SRN: gatewaySRN},
		Zone:                segCodeJSON{Code: a.Zone},
		Subnet:              segRefJSON{SRN: a.SubnetSRN()},
		Address:             segRefJSON{SRN: a.AddressSRN()},
		Status:              SubnetAssociationStatusCreated,
		ActiveServiceRoutes: mapSlice(routes, serviceRouteToJSON),
	}, nil
}

func (s *Server) writeSubnetAssociation(w http.ResponseWriter, status int, a SubnetAssociation) {
	body, err := s.subnetAssociationToJSON(a)
	if err != nil {
		writeSEGStoreError(w, err)
		return
	}
	core.WriteJSON(w, status, subnetAssociationResponse{SubnetAssociation: body})
}

func (s *Server) handleCreateSubnetAssociation(w http.ResponseWriter, r *http.Request) {
	var req createSubnetAssociationRequest
	if err := core.ReadJSON(r, &req); err != nil {
		writeProblem(w, http.StatusBadRequest, err.Error())
		return
	}
	a, err := s.store.CreateSubnetAssociation(SubnetAssociationInput{
		Name: req.Name, GatewaySRN: req.Gateway.SRN, Zone: req.Zone.Code,
		SubnetSRN: req.Subnet.SRN, AddressSRN: req.Address.SRN,
	})
	if err != nil {
		writeSEGStoreError(w, err)
		return
	}
	s.writeSubnetAssociation(w, http.StatusCreated, a)
}

func (s *Server) handleListSubnetAssociations(w http.ResponseWriter, r *http.Request) {
	associations, err := s.store.ListSubnetAssociations(optionalQuery(r, "gateway_srn"))
	if err != nil {
		writeSEGStoreError(w, err)
		return
	}
	page, next, err := paginate(r, associations, func(a SubnetAssociation) string { return a.ID })
	if err != nil {
		writeSEGStoreError(w, err)
		return
	}
	items := make([]subnetAssociationJSON, 0, len(page))
	for _, a := range page {
		item, err := s.subnetAssociationToJSON(a)
		if err != nil {
			writeSEGStoreError(w, err)
			return
		}
		items = append(items, item)
	}
	core.WriteJSON(w, http.StatusOK, subnetAssociationListResponse{Items: items, NextCursor: next})
}

func (s *Server) handleReadSubnetAssociation(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.ReadSubnetAssociation(r.PathValue("subnet_association_id"))
	if err != nil {
		writeSEGStoreError(w, err)
		return
	}
	s.writeSubnetAssociation(w, http.StatusOK, a)
}

func (s *Server) handleDeleteSubnetAssociation(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteSubnetAssociation(r.PathValue("subnet_association_id")); err != nil {
		writeSEGStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

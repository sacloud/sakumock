package apigw

import (
	"log/slog"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sacloud/sakumock/core"
)

// maxSubscriptions caps the number of concurrent subscriptions per account.
const maxSubscriptions = 10

// MemoryStore is the in-memory Store implementation.
type MemoryStore struct {
	mu            sync.RWMutex
	services      map[string]*Service
	routes        map[string]*Route
	users         map[string]*User
	groups        map[string]*Group
	domains       map[string]*Domain
	certificates  map[string]*Certificate
	plans         []Plan
	subscriptions map[string]*Subscription
	oidcs         map[string]*OidcConfig
	// txtRecord is the DNS TXT verification value the domain and certificate
	// lists report. The API documents no scope for it; the mock keeps one per
	// store.
	txtRecord string
	ids       *core.IDGenerator
	logger    *slog.Logger
}

var _ Store = (*MemoryStore)(nil)

// NewMemoryStore returns an empty MemoryStore.
func NewMemoryStore(logger *slog.Logger) *MemoryStore {
	if logger == nil {
		logger = slog.Default()
	}
	s := &MemoryStore{
		services:      make(map[string]*Service),
		routes:        make(map[string]*Route),
		users:         make(map[string]*User),
		groups:        make(map[string]*Group),
		domains:       make(map[string]*Domain),
		certificates:  make(map[string]*Certificate),
		subscriptions: make(map[string]*Subscription),
		oidcs:         make(map[string]*OidcConfig),
		txtRecord:     newTXTRecord(),
		ids:           core.NewIDGenerator(core.DefaultIDBase()),
		logger:        logger,
	}
	s.plans = seedPlans()
	return s
}

// newTXTRecord returns a random value shaped like the spec's example
// ("sakura_apigw_" followed by 32 alphanumerics).
func newTXTRecord() string {
	return "sakura_apigw_" + strings.ReplaceAll(uuid.NewString(), "-", "")
}

// TXTRecord returns the DNS TXT verification value. It is generated once per
// store and kept across restarts with --state-dir.
func (s *MemoryStore) TXTRecord() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.txtRecord
}

// seedPlans returns the fixed plan catalog. IDs are deterministic (derived
// from the plan name) so lookups stay stable across restarts. The values
// mirror the real service's public pricing.
func seedPlans() []Plan {
	now := time.Now().UTC()
	plan := func(name, price, description string, maxServices, maxRequests int, unit string, overage *Overage) Plan {
		return Plan{
			ID:              uuid.NewSHA1(uuid.NameSpaceURL, []byte("sakumock-apigw-plan-"+name)).String(),
			CreatedAt:       now,
			UpdatedAt:       now,
			Name:            name,
			Price:           price,
			Description:     description,
			MaxServices:     maxServices,
			MaxRequests:     maxRequests,
			MaxRequestsUnit: unit,
			Overage:         overage,
		}
	}
	return []Plan{
		plan("トライアル", "0", "APIゲートウェイ for トライアル", 1, 10, "second", nil),
		plan("エンタープライズ", "22000", "APIゲートウェイ for エンタープライズ", 10, 10000000, "month",
			&Overage{UnitRequests: 1000000, UnitPrice: "1100"}),
	}
}

// Close releases the resources held by the store.
func (s *MemoryStore) Close() {}

// newRouteHost derives the auto-issued gateway hostname for a service. The
// .localhost suffix resolves to loopback on typical systems, so the data
// plane is reachable without DNS setup (see apprun for the same convention).
func newRouteHost(serviceID string) string {
	hex := strings.ReplaceAll(serviceID, "-", "")
	return "site-" + hex[:12] + ".localhost"
}

func now() time.Time { return time.Now().UTC() }

// createdBefore orders by creation time with the ID as a deterministic
// tie-break: map iteration is random and timestamps can collide, so sorting
// by CreatedAt alone would make list (and route-precedence) order flap.
func createdBefore(t1 time.Time, id1 string, t2 time.Time, id2 string) bool {
	if !t1.Equal(t2) {
		return t1.Before(t2)
	}
	return id1 < id2
}

// --- copy helpers (stores hand out copies so callers never share memory) ---

func copyService(v *Service) Service {
	c := *v
	c.Tags = append([]string(nil), v.Tags...)
	if v.Oidc != nil {
		c.Oidc = new(*v.Oidc)
	}
	if v.CorsConfig != nil {
		cc := *v.CorsConfig
		cc.AccessControlAllowMethods = append([]string(nil), v.CorsConfig.AccessControlAllowMethods...)
		c.CorsConfig = &cc
	}
	if v.ObjectStorage != nil {
		c.ObjectStorage = new(*v.ObjectStorage)
	}
	if v.Retries != nil {
		c.Retries = new(*v.Retries)
	}
	return c
}

func copyRoute(v *Route) Route {
	c := *v
	c.Tags = append([]string(nil), v.Tags...)
	c.Hosts = append([]string(nil), v.Hosts...)
	c.Methods = append([]string(nil), v.Methods...)
	if v.StripPath != nil {
		c.StripPath = new(*v.StripPath)
	}
	if v.RequestBuffering != nil {
		c.RequestBuffering = new(*v.RequestBuffering)
	}
	if v.ResponseBuffering != nil {
		c.ResponseBuffering = new(*v.ResponseBuffering)
	}
	if v.IPRestriction != nil {
		ip := *v.IPRestriction
		ip.IPs = append([]string(nil), v.IPRestriction.IPs...)
		c.IPRestriction = &ip
	}
	if v.Authorization != nil {
		a := *v.Authorization
		a.Groups = append([]RouteAuthorization(nil), v.Authorization.Groups...)
		c.Authorization = &a
	}
	// Transformations are read-modify-free after storage; a shallow copy of
	// the pointer target keeps callers from mutating the stored value's top
	// level, which is all the handlers do.
	if v.RequestTransform != nil {
		c.RequestTransform = new(*v.RequestTransform)
	}
	if v.ResponseTransform != nil {
		c.ResponseTransform = new(*v.ResponseTransform)
	}
	return c
}

func copyUser(v *User) User {
	c := *v
	c.Tags = append([]string(nil), v.Tags...)
	c.GroupIDs = append([]string(nil), v.GroupIDs...)
	c.Groups = append([]Group(nil), v.Groups...)
	if v.IPRestriction != nil {
		ip := *v.IPRestriction
		ip.IPs = append([]string(nil), v.IPRestriction.IPs...)
		c.IPRestriction = &ip
	}
	if v.Auth != nil {
		a := UserAuthentication{}
		if v.Auth.BasicAuth != nil {
			a.BasicAuth = new(*v.Auth.BasicAuth)
		}
		if v.Auth.Jwt != nil {
			a.Jwt = new(*v.Auth.Jwt)
		}
		if v.Auth.HmacAuth != nil {
			a.HmacAuth = new(*v.Auth.HmacAuth)
		}
		c.Auth = &a
	}
	return c
}

func copyGroup(v *Group) Group {
	c := *v
	c.Tags = append([]string(nil), v.Tags...)
	return c
}

func copyCertificate(v *Certificate) Certificate {
	c := *v
	if v.RSA != nil {
		c.RSA = new(*v.RSA)
	}
	if v.ECDSA != nil {
		c.ECDSA = new(*v.ECDSA)
	}
	return c
}

func copySubscription(v *Subscription) Subscription {
	c := *v
	if v.Service != nil {
		c.Service = new(*v.Service)
	}
	return c
}

func copyOidc(v *OidcConfig) OidcConfig {
	c := *v
	c.AuthenticationMethods = append([]string(nil), v.AuthenticationMethods...)
	c.Scopes = append([]string(nil), v.Scopes...)
	c.TokenAudiences = append([]string(nil), v.TokenAudiences...)
	return c
}

// CreateService creates a service and binds it to the subscription.
func (s *MemoryStore) CreateService(svc Service, subscriptionID string) (Service, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sub, ok := s.subscriptions[subscriptionID]
	if !ok {
		return Service{}, errNotFound("subscription %s not found", subscriptionID)
	}
	if sub.BoundServiceID != "" {
		return Service{}, errConflict("subscription %s is already bound to another service", subscriptionID)
	}
	for _, other := range s.services {
		if other.Name == svc.Name {
			return Service{}, errConflict("service %s already exists", svc.Name)
		}
	}
	if err := s.resolveOidcLocked(&svc); err != nil {
		return Service{}, err
	}

	svc.ID = uuid.NewString()
	svc.CreatedAt = now()
	svc.UpdatedAt = svc.CreatedAt
	svc.RouteHost = newRouteHost(svc.ID)
	svc.SubscriptionID = subscriptionID
	applyServiceDefaults(&svc)

	stored := copyService(&svc)
	s.services[svc.ID] = &stored
	sub.BoundServiceID = svc.ID
	sub.Service = &SubscriptionService{ID: svc.ID, Name: svc.Name}
	sub.UpdatedAt = now()
	s.logger.Debug("service created", "id", svc.ID, "name", svc.Name, "routeHost", svc.RouteHost)
	return svc, nil
}

func (s *MemoryStore) resolveOidcLocked(svc *Service) error {
	if svc.Oidc == nil || svc.Oidc.ID == "" {
		svc.Oidc = nil
		if svc.Authentication == "oidc" {
			return errBadRequest("authentication oidc requires an oidc reference")
		}
		return nil
	}
	o, ok := s.oidcs[svc.Oidc.ID]
	if !ok {
		return errNotFound("oidc %s not found", svc.Oidc.ID)
	}
	svc.Oidc = &OidcSummary{ID: o.ID, Name: o.Name}
	return nil
}

// applyServiceDefaults fills the spec-declared defaults so responses always
// carry effective values, as the real API does.
func applyServiceDefaults(svc *Service) {
	if svc.Path == "" {
		svc.Path = "/"
	}
	if svc.Port == 0 {
		if svc.Protocol == "https" {
			svc.Port = 443
		} else {
			svc.Port = 80
		}
	}
	if svc.Retries == nil {
		svc.Retries = new(5)
	}
	if svc.ConnectTimeout == 0 {
		svc.ConnectTimeout = 60000
	}
	if svc.WriteTimeout == 0 {
		svc.WriteTimeout = 60000
	}
	if svc.ReadTimeout == 0 {
		svc.ReadTimeout = 60000
	}
	if svc.Authentication == "" {
		svc.Authentication = "none"
	}
	if svc.ObjectStorage != nil && svc.ObjectStorage.UseDocumentIndex == nil {
		svc.ObjectStorage.UseDocumentIndex = new(true)
	}
}

// ListServices returns every service, in creation order.
func (s *MemoryStore) ListServices() []Service {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Service, 0, len(s.services))
	for _, v := range s.services {
		out = append(out, copyService(v))
	}
	sort.Slice(out, func(i, j int) bool { return createdBefore(out[i].CreatedAt, out[i].ID, out[j].CreatedAt, out[j].ID) })
	return out
}

// GetService returns the service with the given ID.
func (s *MemoryStore) GetService(id string) (Service, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.services[id]
	if !ok {
		return Service{}, errNotFound("service %s not found", id)
	}
	return copyService(v), nil
}

// UpdateService applies the given values to an existing service.
func (s *MemoryStore) UpdateService(id string, svc Service) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.services[id]
	if !ok {
		return errNotFound("service %s not found", id)
	}
	for _, other := range s.services {
		if other.ID != id && other.Name == svc.Name {
			return errConflict("service %s already exists", svc.Name)
		}
	}
	if err := s.resolveOidcLocked(&svc); err != nil {
		return err
	}
	svc.ID = cur.ID
	svc.CreatedAt = cur.CreatedAt
	svc.UpdatedAt = now()
	svc.RouteHost = cur.RouteHost
	svc.SubscriptionID = cur.SubscriptionID
	applyServiceDefaults(&svc)
	stored := copyService(&svc)
	s.services[id] = &stored
	if sub, ok := s.subscriptions[cur.SubscriptionID]; ok && sub.Service != nil {
		sub.Service.Name = svc.Name
	}
	return nil
}

// DeleteService removes the service and releases its subscription. It refuses
// while the service still has routes.
func (s *MemoryStore) DeleteService(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.services[id]
	if !ok {
		return errNotFound("service %s not found", id)
	}
	for _, rt := range s.routes {
		if rt.ServiceID == id {
			return errBadRequest("an existing route references this service")
		}
	}
	if sub, ok := s.subscriptions[cur.SubscriptionID]; ok {
		sub.BoundServiceID = ""
		sub.Service = nil
		sub.UpdatedAt = now()
	}
	delete(s.services, id)
	return nil
}

// SubscriptionNameOf returns the name of the subscription the service is bound
// to.
func (s *MemoryStore) SubscriptionNameOf(serviceID string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	svc, ok := s.services[serviceID]
	if !ok {
		return ""
	}
	if sub, ok := s.subscriptions[svc.SubscriptionID]; ok {
		return sub.Name
	}
	return ""
}

// CreateRoute adds a route to the service.
func (s *MemoryStore) CreateRoute(serviceID string, rt Route) (Route, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	svc, ok := s.services[serviceID]
	if !ok {
		return Route{}, errNotFound("service %s not found", serviceID)
	}
	for _, other := range s.routes {
		if other.ServiceID == serviceID && other.Name == rt.Name {
			return Route{}, errConflict("route %s already exists", rt.Name)
		}
	}
	if err := s.validateRouteHostsLocked(svc, rt.Hosts); err != nil {
		return Route{}, err
	}
	if err := applyObjectStorageRouteRules(svc, &rt); err != nil {
		return Route{}, err
	}

	rt.ID = uuid.NewString()
	rt.CreatedAt = now()
	rt.UpdatedAt = rt.CreatedAt
	rt.ServiceID = serviceID
	rt.Host = svc.RouteHost
	applyRouteDefaults(&rt)

	stored := copyRoute(&rt)
	s.routes[rt.ID] = &stored
	s.logger.Debug("route created", "id", rt.ID, "name", rt.Name, "service", serviceID)
	return rt, nil
}

// validateRouteHostsLocked enforces the spec rule that each entry of hosts is
// either the service's auto-issued routeHost or a registered custom domain.
func (s *MemoryStore) validateRouteHostsLocked(svc *Service, hosts []string) error {
	for _, h := range hosts {
		if h == svc.RouteHost {
			continue
		}
		found := false
		for _, d := range s.domains {
			if d.DomainName == h {
				found = true
				break
			}
		}
		if !found {
			return errBadRequest("host %s is neither the service routeHost nor a registered domain", h)
		}
	}
	return nil
}

// applyObjectStorageRouteRules enforces the spec rule that routes of an
// object-storage-backed service allow only GET, HEAD, and OPTIONS — including
// when methods is omitted, which would otherwise default to all methods.
func applyObjectStorageRouteRules(svc *Service, rt *Route) error {
	if svc.ObjectStorage == nil {
		return nil
	}
	if len(rt.Methods) == 0 {
		rt.Methods = []string{"GET", "HEAD", "OPTIONS"}
		return nil
	}
	for _, m := range rt.Methods {
		switch m {
		case "GET", "HEAD", "OPTIONS":
		default:
			return errBadRequest("routes for an object storage service allow only GET, HEAD, and OPTIONS")
		}
	}
	return nil
}

func applyRouteDefaults(rt *Route) {
	if rt.HTTPSRedirectStatusCode == 0 {
		rt.HTTPSRedirectStatusCode = 426
	}
	if rt.StripPath == nil {
		rt.StripPath = new(true)
	}
	if rt.RequestBuffering == nil {
		rt.RequestBuffering = new(true)
	}
	if rt.ResponseBuffering == nil {
		rt.ResponseBuffering = new(true)
	}
	// The spec allows all methods when none are specified.
	if len(rt.Methods) == 0 {
		rt.Methods = allHTTPMethods()
	}
}

func allHTTPMethods() []string {
	return []string{"GET", "POST", "PUT", "DELETE", "PATCH", "OPTIONS", "HEAD", "CONNECT", "TRACE"}
}

// RoutesByHost returns the routes whose effective host set (hosts, or the
// auto-issued host when hosts is empty) contains host, in creation order.
// Hostnames compare case-insensitively. The data plane calls this per request.
func (s *MemoryStore) RoutesByHost(host string) []Route {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Route
	for _, rt := range s.routes {
		hosts := rt.Hosts
		if len(hosts) == 0 {
			hosts = []string{rt.Host}
		}
		if slices.ContainsFunc(hosts, func(h string) bool { return strings.EqualFold(h, host) }) {
			out = append(out, copyRoute(rt))
		}
	}
	sort.Slice(out, func(i, j int) bool { return createdBefore(out[i].CreatedAt, out[i].ID, out[j].CreatedAt, out[j].ID) })
	return out
}

// ListRoutes returns the service's routes, in creation order.
func (s *MemoryStore) ListRoutes(serviceID string) ([]Route, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.services[serviceID]; !ok {
		return nil, errNotFound("service %s not found", serviceID)
	}
	var out []Route
	for _, rt := range s.routes {
		if rt.ServiceID == serviceID {
			out = append(out, copyRoute(rt))
		}
	}
	sort.Slice(out, func(i, j int) bool { return createdBefore(out[i].CreatedAt, out[i].ID, out[j].CreatedAt, out[j].ID) })
	return out, nil
}

func (s *MemoryStore) getRouteLocked(serviceID, routeID string) (*Route, error) {
	if _, ok := s.services[serviceID]; !ok {
		return nil, errNotFound("service %s not found", serviceID)
	}
	rt, ok := s.routes[routeID]
	if !ok || rt.ServiceID != serviceID {
		return nil, errNotFound("route %s not found", routeID)
	}
	return rt, nil
}

// GetRoute returns one route of the service.
func (s *MemoryStore) GetRoute(serviceID, routeID string) (Route, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rt, err := s.getRouteLocked(serviceID, routeID)
	if err != nil {
		return Route{}, err
	}
	return copyRoute(rt), nil
}

// UpdateRoute applies the given values to an existing route, keeping its
// authorization and transformations.
func (s *MemoryStore) UpdateRoute(serviceID, routeID string, rt Route) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.getRouteLocked(serviceID, routeID)
	if err != nil {
		return err
	}
	for _, other := range s.routes {
		if other.ServiceID == serviceID && other.ID != routeID && other.Name == rt.Name {
			return errConflict("route %s already exists", rt.Name)
		}
	}
	if err := s.validateRouteHostsLocked(s.services[serviceID], rt.Hosts); err != nil {
		return err
	}
	if err := applyObjectStorageRouteRules(s.services[serviceID], &rt); err != nil {
		return err
	}
	rt.ID = cur.ID
	rt.CreatedAt = cur.CreatedAt
	rt.UpdatedAt = now()
	rt.ServiceID = cur.ServiceID
	rt.Host = cur.Host
	rt.Authorization = cur.Authorization
	rt.RequestTransform = cur.RequestTransform
	rt.ResponseTransform = cur.ResponseTransform
	applyRouteDefaults(&rt)
	stored := copyRoute(&rt)
	s.routes[routeID] = &stored
	return nil
}

// DeleteRoute removes the route from the service.
func (s *MemoryStore) DeleteRoute(serviceID, routeID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.getRouteLocked(serviceID, routeID); err != nil {
		return err
	}
	delete(s.routes, routeID)
	return nil
}

// SetRouteAuthorization replaces the route's group allow-list.
func (s *MemoryStore) SetRouteAuthorization(serviceID, routeID string, cfg *RouteAuthorizationConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rt, err := s.getRouteLocked(serviceID, routeID)
	if err != nil {
		return err
	}
	if cfg != nil {
		for i, g := range cfg.Groups {
			stored, ok := s.groups[g.ID]
			if !ok {
				return errNotFound("group %s not found", g.ID)
			}
			cfg.Groups[i].Name = stored.Name
		}
	}
	rt.Authorization = cfg
	rt.UpdatedAt = now()
	return nil
}

// SetRequestTransformation replaces the route's request transformation.
func (s *MemoryStore) SetRequestTransformation(serviceID, routeID string, tr *RequestTransformation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rt, err := s.getRouteLocked(serviceID, routeID)
	if err != nil {
		return err
	}
	rt.RequestTransform = tr
	rt.UpdatedAt = now()
	return nil
}

// SetResponseTransformation replaces the route's response transformation.
func (s *MemoryStore) SetResponseTransformation(serviceID, routeID string, tr *ResponseTransformation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rt, err := s.getRouteLocked(serviceID, routeID)
	if err != nil {
		return err
	}
	rt.ResponseTransform = tr
	rt.UpdatedAt = now()
	return nil
}

// CreateUser creates an API consumer with its credentials.
func (s *MemoryStore) CreateUser(u User) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, other := range s.users {
		if other.Name == u.Name {
			return User{}, errConflict("user %s already exists", u.Name)
		}
	}
	u.ID = uuid.NewString()
	u.CreatedAt = now()
	u.UpdatedAt = u.CreatedAt
	u.Groups = nil
	u.GroupIDs = nil
	u.Auth = nil
	stored := copyUser(&u)
	s.users[u.ID] = &stored
	return s.userWithGroupsLocked(&stored), nil
}

func (s *MemoryStore) userWithGroupsLocked(u *User) User {
	c := copyUser(u)
	c.Groups = []Group{}
	for _, gid := range u.GroupIDs {
		if g, ok := s.groups[gid]; ok {
			c.Groups = append(c.Groups, copyGroup(g))
		}
	}
	return c
}

// ListUsers returns every consumer, in creation order.
func (s *MemoryStore) ListUsers() []User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]User, 0, len(s.users))
	for _, u := range s.users {
		out = append(out, s.userWithGroupsLocked(u))
	}
	sort.Slice(out, func(i, j int) bool { return createdBefore(out[i].CreatedAt, out[i].ID, out[j].CreatedAt, out[j].ID) })
	return out
}

// GetUser returns the consumer with the given ID.
func (s *MemoryStore) GetUser(id string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[id]
	if !ok {
		return User{}, errNotFound("user %s not found", id)
	}
	return s.userWithGroupsLocked(u), nil
}

// UpdateUser applies the given values to an existing consumer.
func (s *MemoryStore) UpdateUser(id string, u User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.users[id]
	if !ok {
		return errNotFound("user %s not found", id)
	}
	for _, other := range s.users {
		if other.ID != id && other.Name == u.Name {
			return errConflict("user %s already exists", u.Name)
		}
	}
	cur.Name = u.Name
	cur.CustomID = u.CustomID
	cur.Tags = append([]string(nil), u.Tags...)
	if u.IPRestriction != nil {
		ip := *u.IPRestriction
		ip.IPs = append([]string(nil), u.IPRestriction.IPs...)
		cur.IPRestriction = &ip
	} else {
		cur.IPRestriction = nil
	}
	cur.UpdatedAt = now()
	return nil
}

// DeleteUser removes the consumer and its credentials.
func (s *MemoryStore) DeleteUser(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[id]; !ok {
		return errNotFound("user %s not found", id)
	}
	delete(s.users, id)
	return nil
}

// ListUserGroups returns every group together with the consumer's membership.
func (s *MemoryStore) ListUserGroups(userID string) ([]Group, map[string]bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[userID]
	if !ok {
		return nil, nil, errNotFound("user %s not found", userID)
	}
	assigned := make(map[string]bool, len(u.GroupIDs))
	for _, gid := range u.GroupIDs {
		assigned[gid] = true
	}
	groups := make([]Group, 0, len(s.groups))
	for _, g := range s.groups {
		groups = append(groups, copyGroup(g))
	}
	sort.Slice(groups, func(i, j int) bool {
		return createdBefore(groups[i].CreatedAt, groups[i].ID, groups[j].CreatedAt, groups[j].ID)
	})
	return groups, assigned, nil
}

// AssignUserGroup adds the consumer to a group, or removes it when assigned is
// false. The group may be addressed by ID or by name.
func (s *MemoryStore) AssignUserGroup(userID, groupIDOrName string, assigned bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[userID]
	if !ok {
		return errNotFound("user %s not found", userID)
	}
	var group *Group
	if g, ok := s.groups[groupIDOrName]; ok {
		group = g
	} else {
		for _, g := range s.groups {
			if g.Name == groupIDOrName {
				group = g
				break
			}
		}
	}
	if group == nil {
		return errNotFound("group %s not found", groupIDOrName)
	}
	idx := -1
	for i, gid := range u.GroupIDs {
		if gid == group.ID {
			idx = i
			break
		}
	}
	switch {
	case assigned && idx < 0:
		u.GroupIDs = append(u.GroupIDs, group.ID)
	case !assigned && idx >= 0:
		u.GroupIDs = append(u.GroupIDs[:idx], u.GroupIDs[idx+1:]...)
	}
	u.UpdatedAt = now()
	return nil
}

// GetUserAuthentication returns the consumer's credentials.
func (s *MemoryStore) GetUserAuthentication(userID string) (*UserAuthentication, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[userID]
	if !ok {
		return nil, errNotFound("user %s not found", userID)
	}
	if u.Auth == nil {
		return &UserAuthentication{}, nil
	}
	c := copyUser(u)
	return c.Auth, nil
}

// UserByBasicUserName finds the user owning the Basic credential userName.
// The data plane calls this per authenticated request; a scan is fine at mock
// scale and avoids index maintenance.
func (s *MemoryStore) UserByBasicUserName(name string) (User, bool) {
	return s.findUser(func(u *User) bool {
		return u.Auth != nil && u.Auth.BasicAuth != nil && u.Auth.BasicAuth.UserName == name
	})
}

// UserByHmacUserName finds the consumer owning the HMAC credential userName.
func (s *MemoryStore) UserByHmacUserName(name string) (User, bool) {
	return s.findUser(func(u *User) bool {
		return u.Auth != nil && u.Auth.HmacAuth != nil && u.Auth.HmacAuth.UserName == name
	})
}

// UserByJwtKey finds the user whose JWT credential key matches the token's
// iss claim.
func (s *MemoryStore) UserByJwtKey(key string) (User, bool) {
	return s.findUser(func(u *User) bool {
		return u.Auth != nil && u.Auth.Jwt != nil && u.Auth.Jwt.Key == key
	})
}

func (s *MemoryStore) findUser(match func(*User) bool) (User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.users {
		if match(u) {
			return copyUser(u), true
		}
	}
	return User{}, false
}

// UpsertUserAuthentication merges the provided credentials into the user's
// stored ones: a credential type present in auth replaces (or creates) the
// stored credential of that type, keeping its ID; absent types are untouched.
// Credential identifiers (Basic/HMAC userName, JWT key) must be unique across
// users — the data plane resolves the consumer by them.
func (s *MemoryStore) UpsertUserAuthentication(userID string, auth UserAuthentication) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[userID]
	if !ok {
		return errNotFound("user %s not found", userID)
	}
	for id, other := range s.users {
		if id == userID || other.Auth == nil {
			continue
		}
		if auth.BasicAuth != nil && other.Auth.BasicAuth != nil && other.Auth.BasicAuth.UserName == auth.BasicAuth.UserName {
			return errBadRequest("basicAuth userName %s is already used by another user", auth.BasicAuth.UserName)
		}
		if auth.HmacAuth != nil && other.Auth.HmacAuth != nil && other.Auth.HmacAuth.UserName == auth.HmacAuth.UserName {
			return errBadRequest("hmacAuth userName %s is already used by another user", auth.HmacAuth.UserName)
		}
		if auth.Jwt != nil && other.Auth.Jwt != nil && other.Auth.Jwt.Key == auth.Jwt.Key {
			return errBadRequest("jwt key %s is already used by another user", auth.Jwt.Key)
		}
	}
	if u.Auth == nil {
		u.Auth = &UserAuthentication{}
	}
	t := now()
	if auth.BasicAuth != nil {
		if u.Auth.BasicAuth == nil {
			u.Auth.BasicAuth = &BasicAuth{ID: uuid.NewString(), CreatedAt: t}
		}
		u.Auth.BasicAuth.UserName = auth.BasicAuth.UserName
		u.Auth.BasicAuth.Password = auth.BasicAuth.Password
		u.Auth.BasicAuth.UpdatedAt = t
	}
	if auth.Jwt != nil {
		if u.Auth.Jwt == nil {
			u.Auth.Jwt = &JwtAuth{ID: uuid.NewString(), CreatedAt: t}
		}
		u.Auth.Jwt.Key = auth.Jwt.Key
		u.Auth.Jwt.Secret = auth.Jwt.Secret
		u.Auth.Jwt.Algorithm = auth.Jwt.Algorithm
		u.Auth.Jwt.UpdatedAt = t
	}
	if auth.HmacAuth != nil {
		if u.Auth.HmacAuth == nil {
			u.Auth.HmacAuth = &HmacAuth{ID: uuid.NewString(), CreatedAt: t}
		}
		u.Auth.HmacAuth.UserName = auth.HmacAuth.UserName
		u.Auth.HmacAuth.Secret = auth.HmacAuth.Secret
		u.Auth.HmacAuth.UpdatedAt = t
	}
	u.UpdatedAt = t
	return nil
}

// CreateGroup creates a consumer group.
func (s *MemoryStore) CreateGroup(g Group) (Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, other := range s.groups {
		if other.Name == g.Name {
			return Group{}, errConflict("group %s already exists", g.Name)
		}
	}
	g.ID = uuid.NewString()
	g.CreatedAt = now()
	g.UpdatedAt = g.CreatedAt
	stored := copyGroup(&g)
	s.groups[g.ID] = &stored
	return g, nil
}

// ListGroups returns every group, in creation order.
func (s *MemoryStore) ListGroups() []Group {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Group, 0, len(s.groups))
	for _, g := range s.groups {
		out = append(out, copyGroup(g))
	}
	sort.Slice(out, func(i, j int) bool { return createdBefore(out[i].CreatedAt, out[i].ID, out[j].CreatedAt, out[j].ID) })
	return out
}

// GetGroup returns the group with the given ID.
func (s *MemoryStore) GetGroup(id string) (Group, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	g, ok := s.groups[id]
	if !ok {
		return Group{}, errNotFound("group %s not found", id)
	}
	return copyGroup(g), nil
}

// UpdateGroup renames the group, keeping the references to it in sync.
func (s *MemoryStore) UpdateGroup(id string, g Group) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.groups[id]
	if !ok {
		return errNotFound("group %s not found", id)
	}
	for _, other := range s.groups {
		if other.ID != id && other.Name == g.Name {
			return errConflict("group %s already exists", g.Name)
		}
	}
	cur.Name = g.Name
	cur.Tags = append([]string(nil), g.Tags...)
	cur.UpdatedAt = now()
	// Route authorizations denormalize the group name; keep them in sync.
	for _, rt := range s.routes {
		if rt.Authorization == nil {
			continue
		}
		for i := range rt.Authorization.Groups {
			if rt.Authorization.Groups[i].ID == id {
				rt.Authorization.Groups[i].Name = g.Name
			}
		}
	}
	return nil
}

// DeleteGroup removes the group and cascades: users lose the membership and
// route authorizations drop the entry (the spec offers no refusal status for
// referenced groups, so cascading keeps the mock usable).
func (s *MemoryStore) DeleteGroup(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.groups[id]; !ok {
		return errNotFound("group %s not found", id)
	}
	delete(s.groups, id)
	for _, u := range s.users {
		for i, gid := range u.GroupIDs {
			if gid == id {
				u.GroupIDs = append(u.GroupIDs[:i], u.GroupIDs[i+1:]...)
				break
			}
		}
	}
	for _, rt := range s.routes {
		if rt.Authorization == nil {
			continue
		}
		groups := rt.Authorization.Groups[:0]
		for _, g := range rt.Authorization.Groups {
			if g.ID != id {
				groups = append(groups, g)
			}
		}
		rt.Authorization.Groups = groups
	}
	return nil
}

// CreateDomain registers a custom domain and its certificate.
func (s *MemoryStore) CreateDomain(d Domain) (Domain, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, other := range s.domains {
		if other.DomainName == d.DomainName {
			return Domain{}, errConflict("domain %s already exists", d.DomainName)
		}
	}
	if err := s.resolveCertificateLocked(&d); err != nil {
		return Domain{}, err
	}
	d.ID = uuid.NewString()
	d.CreatedAt = now()
	d.UpdatedAt = d.CreatedAt
	stored := d
	s.domains[d.ID] = &stored
	return d, nil
}

func (s *MemoryStore) resolveCertificateLocked(d *Domain) error {
	if d.CertificateID == "" {
		d.CertificateName = ""
		return nil
	}
	c, ok := s.certificates[d.CertificateID]
	if !ok {
		return errNotFound("certificate %s not found", d.CertificateID)
	}
	d.CertificateName = c.Name
	return nil
}

// ListDomains returns every custom domain, in creation order.
func (s *MemoryStore) ListDomains() []Domain {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Domain, 0, len(s.domains))
	for _, d := range s.domains {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return createdBefore(out[i].CreatedAt, out[i].ID, out[j].CreatedAt, out[j].ID) })
	return out
}

// UpdateDomain points the domain at another certificate.
func (s *MemoryStore) UpdateDomain(id string, certificateID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.domains[id]
	if !ok {
		return errNotFound("domain %s not found", id)
	}
	d.CertificateID = certificateID
	if err := s.resolveCertificateLocked(d); err != nil {
		return err
	}
	d.UpdatedAt = now()
	return nil
}

// DeleteDomain removes the custom domain. It refuses while a route still uses
// it as a host.
func (s *MemoryStore) DeleteDomain(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.domains[id]
	if !ok {
		return errNotFound("domain %s not found", id)
	}
	for _, rt := range s.routes {
		if slices.Contains(rt.Hosts, d.DomainName) {
			return errBadRequest("an existing route references this domain")
		}
	}
	delete(s.domains, id)
	return nil
}

// CreateCertificate stores an uploaded certificate pair.
func (s *MemoryStore) CreateCertificate(c Certificate) (Certificate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, other := range s.certificates {
		if other.Name == c.Name {
			return Certificate{}, errConflict("certificate %s already exists", c.Name)
		}
	}
	c.ID = uuid.NewString()
	c.CreatedAt = now()
	c.UpdatedAt = c.CreatedAt
	stored := copyCertificate(&c)
	s.certificates[c.ID] = &stored
	return c, nil
}

// ListCertificates returns every certificate, in creation order.
func (s *MemoryStore) ListCertificates() []Certificate {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Certificate, 0, len(s.certificates))
	for _, c := range s.certificates {
		out = append(out, copyCertificate(c))
	}
	sort.Slice(out, func(i, j int) bool { return createdBefore(out[i].CreatedAt, out[i].ID, out[j].CreatedAt, out[j].ID) })
	return out
}

// UpdateCertificate applies the given values to an existing certificate.
func (s *MemoryStore) UpdateCertificate(id string, c Certificate) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.certificates[id]
	if !ok {
		return errNotFound("certificate %s not found", id)
	}
	for _, other := range s.certificates {
		if other.ID != id && other.Name == c.Name {
			return errConflict("certificate %s already exists", c.Name)
		}
	}
	cur.Name = c.Name
	if c.RSA != nil {
		cur.RSA = new(*c.RSA)
	}
	if c.ECDSA != nil {
		cur.ECDSA = new(*c.ECDSA)
	}
	cur.UpdatedAt = now()
	// Domains denormalize the certificate name; keep them in sync on rename.
	for _, d := range s.domains {
		if d.CertificateID == id {
			d.CertificateName = c.Name
		}
	}
	return nil
}

// DeleteCertificate removes the certificate. It refuses while a domain still
// references it.
func (s *MemoryStore) DeleteCertificate(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.certificates[id]; !ok {
		return errNotFound("certificate %s not found", id)
	}
	for _, d := range s.domains {
		if d.CertificateID == id {
			return errBadRequest("an existing domain references this certificate")
		}
	}
	delete(s.certificates, id)
	return nil
}

// ListPlans returns the plan catalog.
func (s *MemoryStore) ListPlans() []Plan {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Plan, len(s.plans))
	copy(out, s.plans)
	return out
}

// CreateSubscription subscribes to a plan.
func (s *MemoryStore) CreateSubscription(planID, name string) (Subscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var plan *Plan
	for i := range s.plans {
		if s.plans[i].ID == planID {
			plan = &s.plans[i]
			break
		}
	}
	if plan == nil {
		return Subscription{}, errBadRequest("plan %s not found", planID)
	}
	if len(s.subscriptions) >= maxSubscriptions {
		return Subscription{}, errBadRequest("subscription limit (%d) reached", maxSubscriptions)
	}
	for _, other := range s.subscriptions {
		if other.Name == name {
			return Subscription{}, errBadRequest("subscription %s already exists", name)
		}
	}
	resourceID, err := strconv.ParseInt(s.ids.Next(), 10, 64)
	if err != nil {
		return Subscription{}, &StoreError{Status: 500, Message: "generate resource ID: " + err.Error()}
	}
	sub := Subscription{
		ID:         uuid.NewString(),
		CreatedAt:  now(),
		UpdatedAt:  now(),
		Name:       name,
		PlanID:     planID,
		ResourceID: resourceID,
	}
	stored := copySubscription(&sub)
	s.subscriptions[sub.ID] = &stored
	s.logger.Debug("subscription created", "id", sub.ID, "name", name, "plan", plan.Name)
	return sub, nil
}

// ListSubscriptions returns every subscription, in creation order.
func (s *MemoryStore) ListSubscriptions() []Subscription {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Subscription, 0, len(s.subscriptions))
	for _, sub := range s.subscriptions {
		out = append(out, copySubscription(sub))
	}
	sort.Slice(out, func(i, j int) bool { return createdBefore(out[i].CreatedAt, out[i].ID, out[j].CreatedAt, out[j].ID) })
	return out
}

// GetSubscription returns the subscription with the given ID and its plan.
func (s *MemoryStore) GetSubscription(id string) (Subscription, Plan, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sub, ok := s.subscriptions[id]
	if !ok {
		return Subscription{}, Plan{}, errNotFound("subscription %s not found", id)
	}
	var plan Plan
	for _, p := range s.plans {
		if p.ID == sub.PlanID {
			plan = p
			break
		}
	}
	return copySubscription(sub), plan, nil
}

// UpdateSubscription renames the subscription.
func (s *MemoryStore) UpdateSubscription(id, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, ok := s.subscriptions[id]
	if !ok {
		// PUT /subscriptions/{id} declares no 404, so an unknown id is a 400.
		return errBadRequest("subscription %s not found", id)
	}
	for _, other := range s.subscriptions {
		if other.ID != id && other.Name == name {
			return errBadRequest("subscription %s already exists", name)
		}
	}
	sub.Name = name
	sub.UpdatedAt = now()
	return nil
}

// DeleteSubscription removes the subscription. It refuses while a service is
// still bound to it.
func (s *MemoryStore) DeleteSubscription(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, ok := s.subscriptions[id]
	if !ok {
		return errNotFound("subscription %s not found", id)
	}
	if sub.BoundServiceID != "" {
		return errBadRequest("subscription %s is bound to a service", id)
	}
	delete(s.subscriptions, id)
	return nil
}

// CreateOidc stores an OIDC relying-party configuration.
func (s *MemoryStore) CreateOidc(o OidcConfig) (OidcConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, other := range s.oidcs {
		if other.Name == o.Name {
			return OidcConfig{}, errConflict("oidc %s already exists", o.Name)
		}
	}
	o.ID = uuid.NewString()
	o.CreatedAt = now()
	o.UpdatedAt = o.CreatedAt
	stored := copyOidc(&o)
	s.oidcs[o.ID] = &stored
	return o, nil
}

// ListOidcs returns every OIDC configuration, in creation order.
func (s *MemoryStore) ListOidcs() []OidcConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]OidcConfig, 0, len(s.oidcs))
	for _, o := range s.oidcs {
		out = append(out, copyOidc(o))
	}
	sort.Slice(out, func(i, j int) bool { return createdBefore(out[i].CreatedAt, out[i].ID, out[j].CreatedAt, out[j].ID) })
	return out
}

// GetOidc returns the OIDC configuration and the services using it.
func (s *MemoryStore) GetOidc(id string) (OidcConfig, []Service, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.oidcs[id]
	if !ok {
		return OidcConfig{}, nil, errNotFound("oidc %s not found", id)
	}
	var services []Service
	for _, svc := range s.services {
		if svc.Oidc != nil && svc.Oidc.ID == id {
			services = append(services, copyService(svc))
		}
	}
	sort.Slice(services, func(i, j int) bool {
		return createdBefore(services[i].CreatedAt, services[i].ID, services[j].CreatedAt, services[j].ID)
	})
	return copyOidc(o), services, nil
}

// UpdateOidc applies the given values to an existing OIDC configuration.
func (s *MemoryStore) UpdateOidc(id string, o OidcConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.oidcs[id]
	if !ok {
		return errNotFound("oidc %s not found", id)
	}
	for _, other := range s.oidcs {
		if other.ID != id && other.Name == o.Name {
			return errConflict("oidc %s already exists", o.Name)
		}
	}
	o.ID = cur.ID
	o.CreatedAt = cur.CreatedAt
	o.UpdatedAt = now()
	stored := copyOidc(&o)
	s.oidcs[id] = &stored
	// Services denormalize the OIDC name in their summary.
	for _, svc := range s.services {
		if svc.Oidc != nil && svc.Oidc.ID == id {
			svc.Oidc.Name = o.Name
		}
	}
	return nil
}

// DeleteOidc removes the OIDC configuration. It refuses while a service still
// uses it.
func (s *MemoryStore) DeleteOidc(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.oidcs[id]; !ok {
		return errNotFound("oidc %s not found", id)
	}
	for _, svc := range s.services {
		if svc.Oidc != nil && svc.Oidc.ID == id {
			return errConflict("an existing service references this oidc")
		}
	}
	delete(s.oidcs, id)
	return nil
}

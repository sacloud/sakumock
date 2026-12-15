package simpleai_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	simpleaisdk "github.com/sacloud/sacloud-sdk-go/api/simple-ai"
	v1 "github.com/sacloud/sacloud-sdk-go/api/simple-ai/apis/v1"
	"github.com/sacloud/sacloud-sdk-go/common/saclient"

	"github.com/sacloud/sakumock/simpleai"
)

func newTestClient(t *testing.T, serverURL string) *v1.Client {
	t.Helper()
	var sa saclient.Client
	if err := sa.SetEnviron([]string{
		"SAKURA_ENDPOINTS_SIMPLE_AI=" + serverURL,
		"SAKURA_ACCESS_TOKEN=dummy",
		"SAKURA_ACCESS_TOKEN_SECRET=dummy",
		// The SDK client throttles to 5 requests/second by default, which
		// would make this suite needlessly slow against a local mock.
		"SAKURA_RATE_LIMIT=1000",
	}); err != nil {
		t.Fatal(err)
	}
	client, err := simpleaisdk.NewClient(&sa)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func closeAndCheck(t *testing.T, srv *simpleai.Server) {
	t.Helper()
	srv.Close()
	if v := srv.SpecViolations(); len(v) != 0 {
		t.Errorf("spec violations recorded: %+v", v)
	}
}

func newServer(t *testing.T) (*simpleai.Server, *v1.Client) {
	t.Helper()
	srv := simpleai.NewTestServer(simpleai.Config{})
	t.Cleanup(func() { closeAndCheck(t, srv) })
	return srv, newTestClient(t, srv.TestURL())
}

// lightPlan returns the plan the real service offers, found by name as the
// Terraform provider does.
func lightPlan(t *testing.T, client *v1.Client) v1.Plan {
	t.Helper()
	plans, err := simpleaisdk.NewPlanOp(client).List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(plans, func(p v1.Plan) bool { return p.Name == "ライト" })
	if i < 0 {
		t.Fatalf("no ライト plan in %+v", plans)
	}
	return plans[i]
}

func TestPlans(t *testing.T) {
	_, client := newServer(t)
	plan := lightPlan(t, client)
	if len(plan.CreditLimits) != 1 {
		t.Fatalf("credit limits = %+v, want 1", plan.CreditLimits)
	}
	if l := plan.CreditLimits[0]; l.WindowSeconds != 18000 || l.Credits != 1_000_000 {
		t.Errorf("credit limit = %+v, want 1,000,000 credits per 5 hours", l)
	}

	planOp := simpleaisdk.NewPlanOp(client)
	read, err := planOp.Read(t.Context(), plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if read.ID != plan.ID || read.Name != plan.Name {
		t.Errorf("read plan = %+v, want %+v", read, plan)
	}
	if _, err := planOp.Read(t.Context(), uuid.New()); !saclient.IsNotFoundError(err) {
		t.Errorf("read unknown plan: err = %v, want not found", err)
	}
}

func TestWorkspaceLifecycle(t *testing.T) {
	_, client := newServer(t)
	ctx := t.Context()
	plan := lightPlan(t, client)
	op := simpleaisdk.NewWorkspaceOp(client)

	created, err := op.Create(ctx, &v1.CreateWorkspaceReq{Name: "ws", PlanID: plan.ID})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == uuid.Nil || created.Name != "ws" || created.Plan.ID != plan.ID {
		t.Errorf("created workspace = %+v", created)
	}
	if created.CreatedAt.IsZero() || created.Plan.AppliedAt.IsZero() {
		t.Errorf("created workspace has no timestamps: %+v", created)
	}

	updated, err := op.Update(ctx, created.ID, &v1.UpdateWorkspaceReq{Name: "ws-renamed"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != created.ID || updated.Name != "ws-renamed" {
		t.Errorf("updated workspace = %+v", updated)
	}

	replanned, err := op.UpdatePlan(ctx, created.ID, plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if replanned.Plan.ID != plan.ID || replanned.Name != "ws-renamed" {
		t.Errorf("workspace after plan update = %+v", replanned)
	}

	read, err := op.Read(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if read.Name != "ws-renamed" {
		t.Errorf("read workspace = %+v", read)
	}

	workspaces, err := op.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The default workspace comes first, then the created one.
	if len(workspaces) != 2 || workspaces[0].Name != "default" || workspaces[1].ID != created.ID {
		t.Errorf("workspaces = %+v, want default then the created one", workspaces)
	}

	if err := op.Delete(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := op.Read(ctx, created.ID); !saclient.IsNotFoundError(err) {
		t.Errorf("read deleted workspace: err = %v, want not found", err)
	}
	if err := op.Delete(ctx, created.ID); !saclient.IsNotFoundError(err) {
		t.Errorf("delete deleted workspace: err = %v, want not found", err)
	}
}

func TestWorkspaceErrors(t *testing.T) {
	_, client := newServer(t)
	ctx := t.Context()
	plan := lightPlan(t, client)
	op := simpleaisdk.NewWorkspaceOp(client)

	if _, err := op.Create(ctx, &v1.CreateWorkspaceReq{Name: "ws", PlanID: uuid.New()}); saclient.StatusCodeOf(err) != http.StatusBadRequest {
		t.Errorf("create with unknown plan: err = %v, want 400", err)
	}

	workspaces, err := op.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(workspaces) != 1 || workspaces[0].Name != "default" || workspaces[0].Plan.ID != plan.ID {
		t.Fatalf("workspaces = %+v, want only the default one", workspaces)
	}
	def := workspaces[0]

	if _, err := op.UpdatePlan(ctx, def.ID, uuid.New()); saclient.StatusCodeOf(err) != http.StatusBadRequest {
		t.Errorf("change to unknown plan: err = %v, want 400", err)
	}
	if _, err := op.UpdatePlan(ctx, uuid.New(), plan.ID); !saclient.IsNotFoundError(err) {
		t.Errorf("change plan of unknown workspace: err = %v, want not found", err)
	}
	if _, err := op.Update(ctx, uuid.New(), &v1.UpdateWorkspaceReq{Name: "x"}); !saclient.IsNotFoundError(err) {
		t.Errorf("rename unknown workspace: err = %v, want not found", err)
	}
	if err := op.Delete(ctx, def.ID); saclient.StatusCodeOf(err) != http.StatusConflict {
		t.Errorf("delete default workspace: err = %v, want 409", err)
	}

	// A workspace that still has API keys cannot be deleted.
	ws, err := op.Create(ctx, &v1.CreateWorkspaceReq{Name: "ws", PlanID: plan.ID})
	if err != nil {
		t.Fatal(err)
	}
	keyOp := simpleaisdk.NewApikeyOp(client)
	key, err := keyOp.Create(ctx, &v1.CreateWorkspaceApiKeyReq{Name: "key"}, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := op.Delete(ctx, ws.ID); saclient.StatusCodeOf(err) != http.StatusConflict {
		t.Errorf("delete workspace with API keys: err = %v, want 409", err)
	}
	if err := keyOp.Delete(ctx, key.ID); err != nil {
		t.Fatal(err)
	}
	if err := op.Delete(ctx, ws.ID); err != nil {
		t.Errorf("delete workspace after its API keys: %v", err)
	}
}

func TestAPIKeyLifecycle(t *testing.T) {
	_, client := newServer(t)
	ctx := t.Context()
	wsOp := simpleaisdk.NewWorkspaceOp(client)
	ws, err := wsOp.Create(ctx, &v1.CreateWorkspaceReq{Name: "ws", PlanID: lightPlan(t, client).ID})
	if err != nil {
		t.Fatal(err)
	}
	op := simpleaisdk.NewApikeyOp(client)

	created, err := op.Create(ctx, &v1.CreateWorkspaceApiKeyReq{Name: "key", Tags: []string{"a", "b"}}, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == uuid.Nil || created.Name != "key" || !slices.Equal(created.Tags, []string{"a", "b"}) {
		t.Errorf("created API key = %+v", created)
	}
	if !strings.HasPrefix(created.Secret, "sakura_simpleai_") || len(created.Secret) <= len("sakura_simpleai_") {
		t.Errorf("secret = %q, want a sakura_simpleai_ secret", created.Secret)
	}
	if wsID, ok := created.WorkspaceID.Get(); !ok || wsID != ws.ID {
		t.Errorf("created API key workspace = %v, want %v", created.WorkspaceID, ws.ID)
	}

	// Tags are optional at creation.
	untagged, err := op.Create(ctx, &v1.CreateWorkspaceApiKeyReq{Name: "untagged"}, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(untagged.Tags) != 0 {
		t.Errorf("untagged API key tags = %v", untagged.Tags)
	}
	if untagged.Secret == created.Secret {
		t.Error("two API keys share a secret")
	}

	keys, err := op.List(ctx, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 {
		t.Errorf("API keys = %+v, want 2", keys)
	}

	// An update replaces the whole tag list; an empty list removes them all.
	updated, err := op.Update(ctx, created.ID, &v1.UpdateApiKeyReq{Name: "key-renamed", Tags: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "key-renamed" || len(updated.Tags) != 0 {
		t.Errorf("updated API key = %+v", updated)
	}
	read, err := op.Read(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if read.Name != "key-renamed" || len(read.Tags) != 0 {
		t.Errorf("read API key = %+v", read)
	}

	if err := op.Delete(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := op.Read(ctx, created.ID); !saclient.IsNotFoundError(err) {
		t.Errorf("read deleted API key: err = %v, want not found", err)
	}
	if _, err := op.Update(ctx, created.ID, &v1.UpdateApiKeyReq{Name: "x", Tags: []string{}}); !saclient.IsNotFoundError(err) {
		t.Errorf("update deleted API key: err = %v, want not found", err)
	}
	if err := op.Delete(ctx, created.ID); !saclient.IsNotFoundError(err) {
		t.Errorf("delete deleted API key: err = %v, want not found", err)
	}

	unknown := uuid.New()
	if _, err := op.List(ctx, unknown); !saclient.IsNotFoundError(err) {
		t.Errorf("list API keys of unknown workspace: err = %v, want not found", err)
	}
	if _, err := op.Create(ctx, &v1.CreateWorkspaceApiKeyReq{Name: "key"}, unknown); !saclient.IsNotFoundError(err) {
		t.Errorf("create API key in unknown workspace: err = %v, want not found", err)
	}
}

// The SDK client validates requests before sending them, so spec violations
// are sent as raw HTTP. They are rejected in the standard error envelope.
func TestRequestValidation(t *testing.T) {
	srv, client := newServer(t)
	planID := lightPlan(t, client).ID.String()

	tests := []struct{ name, method, path, body string }{
		{"empty workspace name", "POST", "/workspaces", `{"name":"","plan_id":"` + planID + `"}`},
		{"missing plan", "POST", "/workspaces", `{"name":"ws"}`},
		{"plan is not a UUID", "POST", "/workspaces", `{"name":"ws","plan_id":"light"}`},
		{"workspace name too long", "POST", "/workspaces", `{"name":"` + strings.Repeat("x", 256) + `","plan_id":"` + planID + `"}`},
		{"empty body", "POST", "/workspaces", ``},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest(tt.method, srv.TestURL()+tt.path, strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", resp.StatusCode)
			}
			var body struct {
				IsFatal   bool   `json:"is_fatal"`
				ErrorCode string `json:"error_code"`
				ErrorMsg  string `json:"error_msg"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if !body.IsFatal || body.ErrorCode == "" || body.ErrorMsg == "" {
				t.Errorf("error body = %+v, want the standard error envelope", body)
			}
		})
	}
}

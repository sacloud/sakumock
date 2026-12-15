package simpleai_test

import (
	"slices"
	"testing"

	"github.com/google/uuid"
	simpleaisdk "github.com/sacloud/sacloud-sdk-go/api/simple-ai"
	v1 "github.com/sacloud/sacloud-sdk-go/api/simple-ai/apis/v1"

	"github.com/sacloud/sakumock/core/coretest"
	"github.com/sacloud/sakumock/simpleai"
)

// Workspaces and API keys survive a restart, and the default workspace keeps
// its ID instead of being created again.
func TestStateSurvivesRestart(t *testing.T) {
	var defaultID, workspaceID, keyID uuid.UUID

	coretest.StateRestart(t, simpleai.Config{},
		func(t *testing.T, url string) {
			ctx := t.Context()
			client := newTestClient(t, url)
			wsOp := simpleaisdk.NewWorkspaceOp(client)
			workspaces, err := wsOp.List(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(workspaces) != 1 {
				t.Fatalf("workspaces = %+v, want only the default one", workspaces)
			}
			defaultID = workspaces[0].ID

			ws, err := wsOp.Create(ctx, &v1.CreateWorkspaceReq{Name: "ws", PlanID: lightPlan(t, client).ID})
			if err != nil {
				t.Fatal(err)
			}
			workspaceID = ws.ID
			key, err := simpleaisdk.NewApikeyOp(client).Create(ctx, &v1.CreateWorkspaceApiKeyReq{Name: "key", Tags: []string{"a"}}, ws.ID)
			if err != nil {
				t.Fatal(err)
			}
			keyID = key.ID
		},
		func(t *testing.T, url string) {
			ctx := t.Context()
			client := newTestClient(t, url)
			workspaces, err := simpleaisdk.NewWorkspaceOp(client).List(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(workspaces) != 2 || workspaces[0].ID != defaultID || workspaces[0].Name != "default" ||
				workspaces[1].ID != workspaceID || workspaces[1].Name != "ws" {
				t.Errorf("restored workspaces = %+v, want the default one (%s) and ws (%s)", workspaces, defaultID, workspaceID)
			}

			keys, err := simpleaisdk.NewApikeyOp(client).List(ctx, workspaceID)
			if err != nil {
				t.Fatal(err)
			}
			if len(keys) != 1 || keys[0].ID != keyID || keys[0].Name != "key" || !slices.Equal(keys[0].Tags, []string{"a"}) {
				t.Errorf("restored API keys = %+v, want key %s", keys, keyID)
			}
		})
}

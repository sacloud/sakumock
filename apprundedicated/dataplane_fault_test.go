package apprundedicated_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/sacloud/sakumock/apprundedicated"
)

func TestDataPlaneFault(t *testing.T) {
	srv := apprundedicated.NewTestServer(apprundedicated.Config{
		EnableDataPlane: true,
		DataPlaneAddr:   freeAddr(t),
		DataPlaneFault:  []string{"503:1"},
	})
	defer srv.Close()

	// The fault fires before the proxy looks at the request, so no
	// application (and no Docker) is needed.
	resp, err := http.Get("http://" + srv.DataPlaneAddr() + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusServiceUnavailable)
	}
	if body, _ := io.ReadAll(resp.Body); !strings.Contains(string(body), "fault injection") {
		t.Errorf("body = %q, want a fault injection message", body)
	}
}

func TestDataPlaneFaultInvalidSpec(t *testing.T) {
	_, err := apprundedicated.NewHandler(apprundedicated.Config{
		EnableDataPlane: true,
		DataPlaneAddr:   freeAddr(t),
		DataPlaneFault:  []string{"bogus"},
	})
	if err == nil {
		t.Fatal("expected an error for an invalid --data-plane-fault spec")
	}
}

package databasesuitemysql

import (
	"strings"
	"testing"
)

// A snapshot that requests would trip over is rejected as a whole.
func TestRestoreRejectsBrokenSnapshots(t *testing.T) {
	const service = `{"id":"s1","name":"n","state":"running"}`
	for _, tt := range []struct {
		name, snapshot, want string
	}{
		{"service under another ID", `{"services":{"s2":` + service + `}}`, "different ID"},
		{"service in a transient state", `{"services":{"s1":{"id":"s1","state":"operating"}}}`, "unexpected state"},
		{"operation under another ID", `{"services":{"s1":` + service + `},"operations":{"o2":{"id":"o1","service_id":"s1","type":"stop"}}}`, "different ID"},
		{"operation of a missing service", `{"operations":{"o1":{"id":"o1","service_id":"s1","type":"stop"}}}`, "does not exist"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := NewMemoryStore()
			if err := s.Restore([]byte(tt.snapshot)); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Restore() error = %v, want one containing %q", err, tt.want)
			}
			if len(s.ListServices()) != 0 {
				t.Error("a rejected snapshot changed the store")
			}
		})
	}

	// The delete operation outlives its service.
	s := NewMemoryStore()
	if err := s.Restore([]byte(`{"operations":{"o1":{"id":"o1","service_id":"s1","type":"delete"}}}`)); err != nil {
		t.Errorf("Restore() of a delete operation without its service: %v", err)
	}
}

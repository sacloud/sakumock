package core_test

import (
	"testing"

	"github.com/sacloud/sacloud-sdk-go/srn"

	"github.com/sacloud/sakumock/core"
)

func TestSRN(t *testing.T) {
	s := core.FormatSRN("is1c", "sakura.networking-suite.subnet", "123")
	if s != "srnv1:sakura-is1c:sakura.networking-suite.subnet:123" {
		t.Errorf("FormatSRN() = %q", s)
	}
	parsed, err := srn.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	if code, ok := core.SRNLocationCode(parsed); !ok || code != "is1c" {
		t.Errorf("SRNLocationCode() = %q, %v, want is1c", code, ok)
	}
	for _, location := range []string{"is1c", "sakura-", "other-is1c"} {
		if code, ok := core.SRNLocationCode(srn.SRN{Location: location}); ok {
			t.Errorf("SRNLocationCode(%q) = %q, want it refused", location, code)
		}
	}
}

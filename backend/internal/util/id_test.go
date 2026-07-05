package util

import (
	"encoding/hex"
	"strings"
	"testing"
)

func TestNewIDUsesPrefixAndRandomHexPayload(t *testing.T) {
	id := NewID("prj")
	if !strings.HasPrefix(id, "prj_") {
		t.Fatalf("id=%q, want prefix prj_", id)
	}
	payload := strings.TrimPrefix(id, "prj_")
	if len(payload) != 32 {
		t.Fatalf("payload length=%d, want 32 hex chars", len(payload))
	}
	decoded, err := hex.DecodeString(payload)
	if err != nil {
		t.Fatalf("payload=%q is not hex: %v", payload, err)
	}
	if len(decoded) != 16 {
		t.Fatalf("decoded byte length=%d, want 16", len(decoded))
	}

	other := NewID("prj")
	if other == id {
		t.Fatalf("two generated ids are equal: %q", id)
	}
}

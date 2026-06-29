package codexhooks

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestWritePermissionAllow(t *testing.T) {
	var buf bytes.Buffer
	if err := WritePermissionAllow(&buf, "approved from Feishu"); err != nil {
		t.Fatalf("WritePermissionAllow() error = %v", err)
	}

	got := decodePermissionResponse(t, buf.Bytes())
	out := got["hookSpecificOutput"].(map[string]any)
	if out["hookEventName"] != "PermissionRequest" {
		t.Fatalf("hookEventName = %q, want PermissionRequest", out["hookEventName"])
	}
	if out["permissionDecision"] != "allow" {
		t.Fatalf("permissionDecision = %q, want allow", out["permissionDecision"])
	}
	if out["permissionDecisionReason"] != "approved from Feishu" {
		t.Fatalf("permissionDecisionReason = %q", out["permissionDecisionReason"])
	}
}

func TestWritePermissionDeny(t *testing.T) {
	var buf bytes.Buffer
	if err := WritePermissionDeny(&buf, "timed out"); err != nil {
		t.Fatalf("WritePermissionDeny() error = %v", err)
	}

	got := decodePermissionResponse(t, buf.Bytes())
	out := got["hookSpecificOutput"].(map[string]any)
	if out["permissionDecision"] != "deny" {
		t.Fatalf("permissionDecision = %q, want deny", out["permissionDecision"])
	}
}

func decodePermissionResponse(t *testing.T, data []byte) map[string]any {
	t.Helper()
	got := map[string]any{}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	return got
}

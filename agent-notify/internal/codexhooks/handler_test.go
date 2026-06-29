package codexhooks

import (
	"io"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/hellolib/agent-notify/internal/config"
	"github.com/hellolib/agent-notify/internal/state"
)

func TestApprovalCallbackServerApprovesRequest(t *testing.T) {
	store := state.NewApprovalStore(filepath.Join(t.TempDir(), "approvals.json"))
	now := time.Now()
	if err := store.Create(state.ApprovalRequest{
		ID:        "req-1",
		Status:    state.ApprovalPending,
		ExpiresAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	callback, err := startApprovalCallbackServer(config.PermissionApprovalConfig{
		CallbackListen: "127.0.0.1:0",
	}, store, "req-1")
	if err != nil {
		t.Fatalf("startApprovalCallbackServer() error = %v", err)
	}
	defer callback.shutdown()

	client := &http.Client{Timeout: time.Second}
	resp, err := client.Get(callback.approveURL)
	if err != nil {
		t.Fatalf("GET approveURL error = %v", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("approve status = %d, want 200", resp.StatusCode)
	}

	got, err := store.Consume("req-1", time.Now())
	if err != nil {
		t.Fatalf("Consume() error = %v", err)
	}
	if got.Status != state.ApprovalApproved {
		t.Fatalf("approval status = %q, want approved", got.Status)
	}
}

func TestApprovalCallbackServerRejectsReplay(t *testing.T) {
	store := state.NewApprovalStore(filepath.Join(t.TempDir(), "approvals.json"))
	now := time.Now()
	if err := store.Create(state.ApprovalRequest{
		ID:        "req-1",
		Status:    state.ApprovalPending,
		ExpiresAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	callback, err := startApprovalCallbackServer(config.PermissionApprovalConfig{
		CallbackListen: "127.0.0.1:0",
	}, store, "req-1")
	if err != nil {
		t.Fatalf("startApprovalCallbackServer() error = %v", err)
	}
	defer callback.shutdown()

	client := &http.Client{Timeout: time.Second}
	first, err := client.Get(callback.denyURL)
	if err != nil {
		t.Fatalf("first GET denyURL error = %v", err)
	}
	defer first.Body.Close()
	_, _ = io.Copy(io.Discard, first.Body)
	if first.StatusCode != http.StatusOK {
		t.Fatalf("first deny status = %d, want 200", first.StatusCode)
	}

	second, err := client.Get(callback.denyURL)
	if err != nil {
		t.Fatalf("second GET denyURL error = %v", err)
	}
	defer second.Body.Close()
	_, _ = io.Copy(io.Discard, second.Body)
	if second.StatusCode != http.StatusConflict {
		t.Fatalf("second deny status = %d, want 409", second.StatusCode)
	}
}

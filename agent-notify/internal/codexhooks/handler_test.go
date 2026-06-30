package codexhooks

import (
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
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
	}, store, "req-1", approvalPageContext{})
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
	if got.Choice != state.ApprovalChoiceApprove {
		t.Fatalf("approval choice = %q, want 1", got.Choice)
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
	}, store, "req-1", approvalPageContext{})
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

func TestApprovalCallbackServerSubmitsInstruction(t *testing.T) {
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
	}, store, "req-1", approvalPageContext{
		Title:          "等待授权",
		Body:           "工具需要授权",
		Workspace:      "/tmp/project",
		Model:          "gpt-5",
		PermissionMode: "default",
		ToolName:       "Bash",
		ToolInputJSON:  `{"command":"echo ok","api_key":"sk-secretvalue"}`,
	})
	if err != nil {
		t.Fatalf("startApprovalCallbackServer() error = %v", err)
	}
	defer callback.shutdown()

	client := &http.Client{Timeout: time.Second}
	pageResp, err := client.Get(callback.instructionURL)
	if err != nil {
		t.Fatalf("GET instructionURL error = %v", err)
	}
	page, _ := io.ReadAll(pageResp.Body)
	_ = pageResp.Body.Close()
	if pageResp.StatusCode != http.StatusOK {
		t.Fatalf("instruction page status = %d, want 200", pageResp.StatusCode)
	}
	pageText := string(page)
	for _, want := range []string{"3 发表新的指导", "Bash", "/tmp/project"} {
		if !strings.Contains(pageText, want) {
			t.Fatalf("instruction page missing %q in %q", want, pageText)
		}
	}
	if strings.Contains(pageText, "sk-secretvalue") {
		t.Fatalf("instruction page leaked secret: %q", pageText)
	}

	form := url.Values{}
	form.Set("instruction", "请改用只读命令")
	submitResp, err := client.PostForm(callback.instructionURL, form)
	if err != nil {
		t.Fatalf("POST instructionURL error = %v", err)
	}
	defer submitResp.Body.Close()
	_, _ = io.Copy(io.Discard, submitResp.Body)
	if submitResp.StatusCode != http.StatusOK {
		t.Fatalf("instruction submit status = %d, want 200", submitResp.StatusCode)
	}

	got, err := store.Consume("req-1", time.Now())
	if err != nil {
		t.Fatalf("Consume() error = %v", err)
	}
	if got.Status != state.ApprovalDenied {
		t.Fatalf("approval status = %q, want denied", got.Status)
	}
	if got.Choice != state.ApprovalChoiceInstruction {
		t.Fatalf("approval choice = %q, want 3", got.Choice)
	}
	if got.Instruction != "请改用只读命令" {
		t.Fatalf("Instruction = %q, want submitted instruction", got.Instruction)
	}
}

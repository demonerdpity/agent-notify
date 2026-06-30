package codexhooks

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParsePermissionRequest(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "codex-hooks", "permission_request.json"))
	if err != nil {
		t.Fatal(err)
	}

	msg, err := ParseMessage(data)
	if err != nil {
		t.Fatalf("ParseMessage() error = %v", err)
	}
	if msg.Agent != "codex" {
		t.Fatalf("Agent = %q, want codex", msg.Agent)
	}
	if msg.Event != "permission_required" {
		t.Fatalf("Event = %q, want permission_required", msg.Event)
	}
	if !strings.Contains(msg.Body, "Bash") {
		t.Fatalf("Body = %q, want tool name Bash", msg.Body)
	}
	if msg.Workspace != "/tmp/demo" {
		t.Fatalf("Workspace = %q, want /tmp/demo", msg.Workspace)
	}
	if msg.Codex == nil {
		t.Fatal("Codex context is nil")
	}
	if msg.Codex.HookEventName != "PermissionRequest" {
		t.Fatalf("Codex.HookEventName = %q, want PermissionRequest", msg.Codex.HookEventName)
	}
	if msg.Codex.ToolName != "Bash" {
		t.Fatalf("Codex.ToolName = %q, want Bash", msg.Codex.ToolName)
	}
	if !strings.Contains(msg.Codex.ToolInputJSON, `"command": "git status"`) {
		t.Fatalf("Codex.ToolInputJSON = %q, want full command JSON", msg.Codex.ToolInputJSON)
	}
}

func TestParseStop(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "codex-hooks", "stop.json"))
	if err != nil {
		t.Fatal(err)
	}

	msg, err := ParseMessage(data)
	if err != nil {
		t.Fatalf("ParseMessage() error = %v", err)
	}
	if msg.Agent != "codex" {
		t.Fatalf("Agent = %q, want codex", msg.Agent)
	}
	if msg.Event != "run_completed" {
		t.Fatalf("Event = %q, want run_completed", msg.Event)
	}
	// last_assistant_message 非空时应作为 Body
	if !strings.Contains(msg.Body, "cargo build") {
		t.Fatalf("Body = %q, want last_assistant_message content", msg.Body)
	}
	if msg.Codex == nil {
		t.Fatal("Codex context is nil")
	}
	if msg.Codex.LastAssistantMessage != msg.Body {
		t.Fatalf("Codex.LastAssistantMessage = %q, want Body", msg.Codex.LastAssistantMessage)
	}
}

func TestParseStopKeepsFullLastAssistantMessage(t *testing.T) {
	long := strings.Repeat("x", 260)
	raw := []byte(fmt.Sprintf(`{"hook_event_name":"Stop","session_id":"s","cwd":"/tmp","last_assistant_message":%q}`, long))

	msg, err := ParseMessage(raw)
	if err != nil {
		t.Fatalf("ParseMessage() error = %v", err)
	}
	if msg.Body != long {
		t.Fatalf("Body length = %d, want full length %d", len(msg.Body), len(long))
	}
	if msg.Codex == nil {
		t.Fatal("Codex context is nil")
	}
	if msg.Codex.LastAssistantMessage != long {
		t.Fatalf("Codex.LastAssistantMessage length = %d, want %d", len(msg.Codex.LastAssistantMessage), len(long))
	}
}

func TestParseStopFallsBackToDefaultBody(t *testing.T) {
	raw := []byte(`{"hook_event_name":"Stop","session_id":"s","cwd":"/tmp","last_assistant_message":""}`)

	msg, err := ParseMessage(raw)
	if err != nil {
		t.Fatalf("ParseMessage() error = %v", err)
	}
	if msg.Body == "" {
		t.Fatal("Body should fall back to default when last_assistant_message empty")
	}
}

func TestParseUnsupportedEvent(t *testing.T) {
	raw := []byte(`{"hook_event_name":"UserPromptSubmit","session_id":"s","cwd":"/tmp"}`)

	_, err := ParseMessage(raw)
	if err == nil {
		t.Fatal("ParseMessage() expected error for unsupported event")
	}
}

func TestTruncateMessage(t *testing.T) {
	tests := []struct {
		in    string
		limit int
		want  string
	}{
		{"", 10, ""},
		{"short", 10, "short"},
		{"1234567890ab", 10, "1234567..."},
	}
	for _, tt := range tests {
		got := truncateMessage(tt.in, tt.limit)
		if got != tt.want {
			t.Fatalf("truncateMessage(%q, %d) = %q, want %q", tt.in, tt.limit, got, tt.want)
		}
	}
}

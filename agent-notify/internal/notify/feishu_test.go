package notify

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type stubFeishuConfigProvider struct {
	cfg FeishuCLIConfig
	err error
}

func (p stubFeishuConfigProvider) Parse() (FeishuCLIConfig, error) {
	if p.err != nil {
		return FeishuCLIConfig{}, p.err
	}
	return p.cfg, nil
}

type stubFeishuMessenger struct {
	creatorAppID  string
	creatorOpenID string
	sentReceiveID string
	sentCard      map[string]any
	creatorErr    error
	sendErr       error
}

func (m *stubFeishuMessenger) CreatorOpenID(ctx context.Context, appID string) (string, error) {
	m.creatorAppID = appID
	if m.creatorErr != nil {
		return "", m.creatorErr
	}
	return m.creatorOpenID, nil
}

func (m *stubFeishuMessenger) SendCard(ctx context.Context, receiveOpenID string, card map[string]any) error {
	m.sentReceiveID = receiveOpenID
	m.sentCard = card
	return m.sendErr
}

func TestFeishuSenderSendUsesCLIConfigAndCreator(t *testing.T) {
	provider := stubFeishuConfigProvider{
		cfg: FeishuCLIConfig{
			AppID:     "cli_app",
			AppSecret: "secret",
		},
	}
	messenger := &stubFeishuMessenger{creatorOpenID: "ou_creator"}
	sender := NewFeishuSender(provider)
	sender.newMessenger = func(appID, appSecret string) (feishuMessenger, error) {
		if appID != "cli_app" {
			t.Fatalf("appID = %q, want cli_app", appID)
		}
		if appSecret != "secret" {
			t.Fatalf("appSecret = %q, want secret", appSecret)
		}
		return messenger, nil
	}

	msg := Message{Event: "permission_required", SessionID: "session-123", Workspace: "/path/to/project", Title: "Claude Code 等待授权", Body: "项目: demo"}
	if err := sender.Send(context.Background(), msg); err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	if messenger.creatorAppID != "cli_app" {
		t.Fatalf("creator appID = %q, want cli_app", messenger.creatorAppID)
	}
	if messenger.sentReceiveID != "ou_creator" {
		t.Fatalf("receiveOpenID = %q, want ou_creator", messenger.sentReceiveID)
	}
	if messenger.sentCard == nil {
		t.Fatal("sentCard is nil, want card")
	}
	// Verify card has header with title
	header, ok := messenger.sentCard["header"].(map[string]any)
	if !ok {
		t.Fatal("card header is missing")
	}
	title, ok := header["title"].(map[string]any)
	if !ok {
		t.Fatal("card header title is missing")
	}
	if title["content"] == nil {
		t.Fatal("card header title content is missing")
	}
}

func TestFeishuSenderSendReturnsConfigError(t *testing.T) {
	sender := NewFeishuSender(stubFeishuConfigProvider{err: errors.New("missing config")})

	err := sender.Send(context.Background(), Message{Title: "t", Body: "b"})
	if err == nil {
		t.Fatal("Send() error = nil, want config error")
	}
	if err.Error() != "missing config" {
		t.Fatalf("Send() error = %v, want missing config", err)
	}
}

func TestBuildCardContainsBody(t *testing.T) {
	sender := &FeishuSender{}
	msg := Message{
		Event:     "permission_required",
		Title:     "测试标题",
		Body:      "这是测试消息内容",
		Workspace: "/test/path",
	}

	card := sender.buildCard(msg)

	// 验证 card 结构
	elements, ok := card["elements"].([]any)
	if !ok {
		t.Fatal("card elements should be a slice")
	}

	// 查找包含 Body 的元素
	found := false
	for _, el := range elements {
		if elMap, ok := el.(map[string]any); ok {
			if text, ok := elMap["text"].(map[string]any); ok {
				if content, ok := text["content"].(string); ok {
					if contains(content, "这是测试消息内容") {
						found = true
						break
					}
				}
			}
		}
	}

	if !found {
		t.Error("card should contain message body content")
	}
}

func contains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func TestBuildCardFooterDoesNotHardcodeClaudeCode(t *testing.T) {
	sender := &FeishuSender{}
	card := sender.buildCard(Message{Event: "run_completed", Title: "Codex 运行完成", Body: "done"})

	elements, ok := card["elements"].([]any)
	if !ok {
		t.Fatal("card elements should be a slice")
	}

	foundClaudeCode := false
	for _, el := range elements {
		elMap, ok := el.(map[string]any)
		if !ok || elMap["tag"] != "note" {
			continue
		}
		noteElements, ok := elMap["elements"].([]any)
		if !ok {
			continue
		}
		for _, noteEl := range noteElements {
			noteMap, ok := noteEl.(map[string]any)
			if !ok {
				continue
			}
			content, _ := noteMap["content"].(string)
			if contains(content, "Claude Code") {
				foundClaudeCode = true
			}
		}
	}

	if foundClaudeCode {
		t.Fatal("card footer should not hardcode Claude Code")
	}
}

func TestBuildCardOmitsWorkspaceForCodexNotification(t *testing.T) {
	sender := &FeishuSender{}
	card := sender.buildCard(Message{Event: "run_completed", Title: "运行完成", Body: "done", Workspace: "/tmp/project", Agent: "codex"})

	elements, ok := card["elements"].([]any)
	if !ok {
		t.Fatal("card elements should be a slice")
	}

	for _, el := range elements {
		elMap, ok := el.(map[string]any)
		if !ok {
			continue
		}
		text, ok := elMap["text"].(map[string]any)
		if !ok {
			continue
		}
		content, _ := text["content"].(string)
		if contains(content, "**工作目录**") {
			t.Fatalf("card should omit workspace for Codex notification, got %q", content)
		}
	}
}

func TestBuildCardAddsApprovalActions(t *testing.T) {
	sender := &FeishuSender{}
	card := sender.buildCard(Message{
		Event: "permission_required",
		Title: "等待授权",
		Body:  "工具: Bash",
		Approval: &ApprovalInfo{
			ID:              "approval-123",
			ExpiresAt:       time.Date(2026, 6, 29, 12, 5, 0, 0, time.UTC),
			ApproveURL:      "https://example.test/approve",
			DenyURL:         "https://example.test/deny",
			InstructionURL:  "https://example.test/instruction",
			CallbackBaseURL: "https://example.test/callback",
		},
	})

	elements, ok := card["elements"].([]any)
	if !ok {
		t.Fatal("card elements should be a slice")
	}

	foundAction := false
	for _, el := range elements {
		elMap, ok := el.(map[string]any)
		if !ok || elMap["tag"] != "action" {
			continue
		}
		actions, ok := elMap["actions"].([]any)
		if !ok || len(actions) != 3 {
			t.Fatalf("approval action count = %d, want 3", len(actions))
		}
		foundAction = true
		wantActions := []struct {
			label  string
			action string
			url    string
		}{
			{"1 同意", "approve", "https://example.test/approve"},
			{"2 不同意", "deny", "https://example.test/deny"},
			{"3 新指导", "instruction", "https://example.test/instruction"},
		}
		for i, action := range actions {
			actionMap, ok := action.(map[string]any)
			if !ok {
				t.Fatal("button action should be map")
			}
			text, ok := actionMap["text"].(map[string]any)
			if !ok {
				t.Fatal("button text should be map")
			}
			if text["content"] != wantActions[i].label {
				t.Fatalf("button label = %q, want %q", text["content"], wantActions[i].label)
			}
			value, ok := actionMap["value"].(map[string]any)
			if !ok {
				t.Fatal("button value should be map")
			}
			if value["approval_id"] != "approval-123" {
				t.Fatalf("approval_id = %q, want approval-123", value["approval_id"])
			}
			if value["agent_notify_action"] != wantActions[i].action {
				t.Fatalf("agent_notify_action = %q, want %q", value["agent_notify_action"], wantActions[i].action)
			}
			if actionMap["url"] != wantActions[i].url {
				t.Fatalf("button url = %q, want %q", actionMap["url"], wantActions[i].url)
			}
		}
	}
	if !foundAction {
		t.Fatal("approval action block not found")
	}
}

func TestBuildCardAddsCodexContextAndRedactsSecrets(t *testing.T) {
	sender := &FeishuSender{}
	card := sender.buildCard(Message{
		Agent: "codex",
		Event: "permission_required",
		Title: "等待授权",
		Body:  "工具: Bash sk-bodysecretvalue",
		Codex: &CodexContext{
			HookEventName:  "PermissionRequest",
			SessionID:      "sess-1",
			TurnID:         "turn-1",
			Workspace:      "/tmp/project",
			Model:          "gpt-5",
			PermissionMode: "default",
			ToolName:       "Bash",
			ToolInputJSON:  `{"command":"curl https://example.test","api_key":"sk-secretvalue","authorization":"Bearer bearer-secret"}`,
		},
		Approval: &ApprovalInfo{
			ID:              "approval-123",
			ExpiresAt:       time.Date(2026, 6, 29, 12, 5, 0, 0, time.UTC),
			ApproveURL:      "https://example.test/approve",
			DenyURL:         "https://example.test/deny",
			InstructionURL:  "https://example.test/instruction",
			CallbackBaseURL: "https://example.test/callback?token=callback-secret",
		},
	})

	data, err := json.Marshal(card)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	text := string(data)
	for _, want := range []string{"完整工具输入", "Bash", "sess-1", "turn-1", "approval-123"} {
		if !contains(text, want) {
			t.Fatalf("card missing %q in %q", want, text)
		}
	}
	for _, secret := range []string{"sk-secretvalue", "sk-bodysecretvalue", "bearer-secret", "callback-secret"} {
		if contains(text, secret) {
			t.Fatalf("card leaked secret %q in %q", secret, text)
		}
	}
}

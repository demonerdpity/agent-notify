package notify

import (
	"context"
	"time"
)

type Message struct {
	Agent     string
	Event     string
	SessionID string
	Workspace string
	Title     string
	Body      string
	Approval  *ApprovalInfo
	Codex     *CodexContext
}

type ApprovalInfo struct {
	ID              string
	ExpiresAt       time.Time
	ApproveURL      string
	DenyURL         string
	InstructionURL  string
	CallbackBaseURL string
}

type CodexContext struct {
	HookEventName        string
	SessionID            string
	TurnID               string
	Workspace            string
	Model                string
	PermissionMode       string
	ToolName             string
	ToolInputJSON        string
	LastAssistantMessage string
}

type Sender interface {
	Name() string
	Send(ctx context.Context, msg Message) error
}

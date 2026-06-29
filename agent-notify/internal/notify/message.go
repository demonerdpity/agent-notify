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
}

type ApprovalInfo struct {
	ID        string
	ExpiresAt time.Time
	ApproveURL string
	DenyURL    string
}

type Sender interface {
	Name() string
	Send(ctx context.Context, msg Message) error
}

package codexhooks

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hellolib/agent-notify/internal/agenthooks"
	"github.com/hellolib/agent-notify/internal/config"
	"github.com/hellolib/agent-notify/internal/notify"
	"github.com/hellolib/agent-notify/internal/state"
)

func Handle(ctx context.Context, cfg config.Config, statePath, approvalPath, logPath string, stdin io.Reader, stdout io.Writer) error {
	data, err := io.ReadAll(stdin)
	if err != nil {
		return state.AppendLog(logPath, fmt.Sprintf("read stdin error: %v", err))
	}

	payload, err := ParsePayload(data)
	if err != nil {
		return state.AppendLog(logPath, fmt.Sprintf("skip event: %v", err))
	}

	msg, err := ParseMessage(data)
	if err != nil {
		return state.AppendLog(logPath, fmt.Sprintf("skip event: %v", err))
	}

	if shouldHandleRemoteApproval(cfg, payload) {
		return handleRemoteApproval(ctx, cfg, approvalPath, logPath, stdout, payload, msg)
	}

	return agenthooks.Dispatch(ctx, cfg, statePath, logPath, msg)
}

func shouldHandleRemoteApproval(cfg config.Config, p payload) bool {
	approval := cfg.Interactive.Codex.PermissionApproval
	if !approval.Enabled {
		return false
	}
	if p.HookEventName != "PermissionRequest" {
		return false
	}
	if !cfg.Notify.Codex.Channels.Feishu.Enabled {
		return false
	}
	if !containsEvent(cfg.Notify.Codex.Events, "permission_required") {
		return false
	}
	return true
}

func handleRemoteApproval(
	ctx context.Context,
	cfg config.Config,
	approvalPath string,
	logPath string,
	stdout io.Writer,
	p payload,
	msg notify.Message,
) error {
	approvalCfg := cfg.Interactive.Codex.PermissionApproval
	timeout := time.Duration(approvalCfg.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	now := time.Now()
	req := state.ApprovalRequest{
		ID:        uuid.NewString(),
		Agent:     "codex",
		Event:     "permission_required",
		SessionID: p.SessionID,
		TurnID:    p.TurnID,
		Workspace: p.CWD,
		ToolName:  fallbackToolName(p.ToolName),
		Status:    state.ApprovalPending,
		CreatedAt: now,
		ExpiresAt: now.Add(timeout),
	}

	store := state.NewApprovalStore(approvalPath)
	if err := store.Create(req); err != nil {
		return denyWithLog(stdout, logPath, "create approval request error", err)
	}

	callback, err := startApprovalCallbackServer(approvalCfg, store, req.ID)
	if err != nil {
		return denyWithLog(stdout, logPath, "start approval callback server error", err)
	}
	defer callback.shutdown()

	msg.Approval = &notify.ApprovalInfo{
		ID:        req.ID,
		ExpiresAt: req.ExpiresAt,
		ApproveURL: callback.approveURL,
		DenyURL:    callback.denyURL,
	}
	sendTimeout := time.Duration(cfg.Behavior.SendTimeoutSeconds) * time.Second
	if sendTimeout <= 0 {
		sendTimeout = 5 * time.Second
	}
	sendCtx, sendCancel := context.WithTimeout(ctx, sendTimeout)
	defer sendCancel()
	if err := notify.NewDefaultFeishuSender().Send(sendCtx, msg); err != nil {
		return denyWithLog(stdout, logPath, "send feishu approval card error", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	resolved, err := store.Wait(waitCtx, req.ID, 500*time.Millisecond)
	if err != nil {
		_ = state.AppendLog(logPath, fmt.Sprintf("approval wait error id=%s err=%v", req.ID, err))
		if approvalCfg.DefaultOnTimeout == "noop" {
			return nil
		}
		return WritePermissionDeny(stdout, "远程审批超时或失败，已拒绝")
	}
	switch resolved.Status {
	case state.ApprovalApproved:
		return WritePermissionAllow(stdout, "飞书远程审批已批准")
	case state.ApprovalDenied:
		reason := resolved.Reason
		if reason == "" {
			reason = "飞书远程审批已拒绝"
		}
		return WritePermissionDeny(stdout, reason)
	default:
		return WritePermissionDeny(stdout, "远程审批未通过")
	}
}

func containsEvent(events []string, want string) bool {
	for _, event := range events {
		if event == want {
			return true
		}
	}
	return false
}

func denyWithLog(stdout io.Writer, logPath, label string, err error) error {
	_ = state.AppendLog(logPath, fmt.Sprintf("%s: %v", label, err))
	return WritePermissionDeny(stdout, "远程审批初始化失败，已拒绝")
}

type approvalCallback struct {
	approveURL string
	denyURL    string
	shutdown   func()
}

func startApprovalCallbackServer(cfg config.PermissionApprovalConfig, store *state.ApprovalStore, approvalID string) (approvalCallback, error) {
	listenAddr := cfg.CallbackListen
	if listenAddr == "" {
		listenAddr = "127.0.0.1:0"
	}
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return approvalCallback{}, err
	}

	token := uuid.NewString()
	baseURL := strings.TrimRight(cfg.CallbackBaseURL, "/")
	if baseURL == "" {
		baseURL = "http://" + ln.Addr().String()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/agent-notify/approval", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("id") != approvalID || query.Get("token") != token {
			http.Error(w, "invalid approval link", http.StatusForbidden)
			return
		}

		action := query.Get("action")
		status := state.ApprovalDenied
		reason := "飞书远程审批已拒绝"
		switch action {
		case "approve":
			status = state.ApprovalApproved
			reason = "飞书远程审批已批准"
		case "deny":
			status = state.ApprovalDenied
		default:
			http.Error(w, "invalid approval action", http.StatusBadRequest)
			return
		}

		if err := store.Resolve(approvalID, status, "feishu-link", reason, time.Now()); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if status == state.ApprovalApproved {
			_, _ = w.Write([]byte("已批准，可以回到 Codex 查看执行结果。"))
			return
		}
		_, _ = w.Write([]byte("已拒绝，可以关闭此页面。"))
	})

	server := &http.Server{Handler: mux}
	go func() {
		_ = server.Serve(ln)
	}()

	buildActionURL := func(action string) string {
		values := url.Values{}
		values.Set("id", approvalID)
		values.Set("token", token)
		values.Set("action", action)
		return baseURL + "/agent-notify/approval?" + values.Encode()
	}

	return approvalCallback{
		approveURL: buildActionURL("approve"),
		denyURL:    buildActionURL("deny"),
		shutdown: func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = server.Shutdown(ctx)
		},
	}, nil
}

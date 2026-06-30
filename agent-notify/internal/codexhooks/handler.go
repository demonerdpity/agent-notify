package codexhooks

import (
	"context"
	"fmt"
	"html"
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

	callback, err := startApprovalCallbackServer(approvalCfg, store, req.ID, approvalPageContextFromMessage(msg))
	if err != nil {
		return denyWithLog(stdout, logPath, "start approval callback server error", err)
	}
	defer callback.shutdown()

	msg.Approval = &notify.ApprovalInfo{
		ID:              req.ID,
		ExpiresAt:       req.ExpiresAt,
		ApproveURL:      callback.approveURL,
		DenyURL:         callback.denyURL,
		InstructionURL:  callback.instructionURL,
		CallbackBaseURL: callback.baseURL,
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
		if resolved.Choice == state.ApprovalChoiceInstruction && resolved.Instruction != "" {
			reason = "用户发表新的指导: " + resolved.Instruction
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
	approveURL     string
	denyURL        string
	instructionURL string
	baseURL        string
	shutdown       func()
}

type approvalPageContext struct {
	Title          string
	Body           string
	Workspace      string
	Model          string
	PermissionMode string
	ToolName       string
	ToolInputJSON  string
}

func approvalPageContextFromMessage(msg notify.Message) approvalPageContext {
	page := approvalPageContext{
		Title:     msg.Title,
		Body:      msg.Body,
		Workspace: msg.Workspace,
	}
	if msg.Codex != nil {
		if msg.Codex.Workspace != "" {
			page.Workspace = msg.Codex.Workspace
		}
		page.Model = msg.Codex.Model
		page.PermissionMode = msg.Codex.PermissionMode
		page.ToolName = msg.Codex.ToolName
		page.ToolInputJSON = msg.Codex.ToolInputJSON
	}
	return page
}

func startApprovalCallbackServer(cfg config.PermissionApprovalConfig, store *state.ApprovalStore, approvalID string, page approvalPageContext) (approvalCallback, error) {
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
		values := approvalRequestValues(r)
		if values.Get("id") != approvalID || values.Get("token") != token {
			http.Error(w, "invalid approval link", http.StatusForbidden)
			return
		}

		action := values.Get("action")
		status := state.ApprovalDenied
		choice := state.ApprovalChoiceDeny
		reason := "飞书远程审批已选择 2 不同意"
		instruction := ""
		switch action {
		case "approve":
			status = state.ApprovalApproved
			choice = state.ApprovalChoiceApprove
			reason = "飞书远程审批已选择 1 同意"
		case "deny":
			status = state.ApprovalDenied
			choice = state.ApprovalChoiceDeny
		case "instruction":
			if r.Method == http.MethodGet {
				renderInstructionPage(w, approvalID, token, page)
				return
			}
			if r.Method != http.MethodPost {
				http.Error(w, "invalid approval method", http.StatusMethodNotAllowed)
				return
			}
			status = state.ApprovalDenied
			choice = state.ApprovalChoiceInstruction
			instruction = strings.TrimSpace(values.Get("instruction"))
			if instruction == "" {
				http.Error(w, "instruction is required", http.StatusBadRequest)
				return
			}
			reason = "用户发表新的指导: " + instruction
		default:
			http.Error(w, "invalid approval action", http.StatusBadRequest)
			return
		}

		if err := store.ResolveChoice(approvalID, status, choice, "feishu-link", reason, instruction, time.Now()); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if status == state.ApprovalApproved {
			_, _ = w.Write([]byte("已批准，可以回到 Codex 查看执行结果。"))
			return
		}
		if choice == state.ApprovalChoiceInstruction {
			_, _ = w.Write([]byte("新的指导已发送，可以关闭此页面。"))
			return
		}
		_, _ = w.Write([]byte("已选择不同意，可以关闭此页面。"))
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
		approveURL:     buildActionURL("approve"),
		denyURL:        buildActionURL("deny"),
		instructionURL: buildActionURL("instruction"),
		baseURL:        baseURL,
		shutdown: func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = server.Shutdown(ctx)
		},
	}, nil
}

func approvalRequestValues(r *http.Request) url.Values {
	values := r.URL.Query()
	if r.Method == http.MethodPost {
		_ = r.ParseForm()
		for key, got := range r.PostForm {
			values[key] = got
		}
	}
	return values
}

func renderInstructionPage(w http.ResponseWriter, approvalID, token string, page approvalPageContext) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	title := html.EscapeString(notify.SafeText(page.Title))
	body := html.EscapeString(notify.SafeText(page.Body))
	workspace := html.EscapeString(notify.SafeText(page.Workspace))
	model := html.EscapeString(notify.SafeText(page.Model))
	permissionMode := html.EscapeString(notify.SafeText(page.PermissionMode))
	toolName := html.EscapeString(notify.SafeText(page.ToolName))
	toolInput := html.EscapeString(notify.SafeText(page.ToolInputJSON))
	fmt.Fprintf(w, `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>发表新的指导</title>
  <style>
    body{font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;margin:0;padding:18px;background:#f6f7f9;color:#1f2328}
    main{max-width:760px;margin:0 auto;background:#fff;border:1px solid #d8dee4;border-radius:8px;padding:18px}
    h1{font-size:20px;margin:0 0 12px}
    dl{display:grid;grid-template-columns:96px 1fr;gap:8px 12px;font-size:14px}
    dt{font-weight:700;color:#57606a}
    dd{margin:0;word-break:break-word}
    pre{white-space:pre-wrap;word-break:break-word;background:#f6f8fa;border-radius:6px;padding:10px;overflow:auto}
    textarea{box-sizing:border-box;width:100%%;min-height:140px;margin-top:10px;padding:10px;font-size:15px;border:1px solid #d0d7de;border-radius:6px}
    button{margin-top:12px;width:100%%;padding:11px 14px;border:0;border-radius:6px;background:#0969da;color:#fff;font-size:16px}
  </style>
</head>
<body>
<main>
  <h1>3 发表新的指导</h1>
  <dl>
    <dt>请求</dt><dd>%s</dd>
    <dt>工具</dt><dd>%s</dd>
    <dt>工作目录</dt><dd>%s</dd>
    <dt>模型</dt><dd>%s</dd>
    <dt>权限模式</dt><dd>%s</dd>
  </dl>
  <p>%s</p>
  <pre>%s</pre>
  <form method="post" action="/agent-notify/approval">
    <input type="hidden" name="id" value="%s">
    <input type="hidden" name="token" value="%s">
    <input type="hidden" name="action" value="instruction">
    <label for="instruction">新的指导</label>
    <textarea id="instruction" name="instruction" required placeholder="写下你希望 Codex 接下来遵循的新指导"></textarea>
    <button type="submit">发送新的指导</button>
  </form>
</main>
</body>
</html>`, title, toolName, workspace, model, permissionMode, body, toolInput, html.EscapeString(approvalID), html.EscapeString(token))
}

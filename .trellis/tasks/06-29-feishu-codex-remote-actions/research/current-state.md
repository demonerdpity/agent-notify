# 当前状态调研

## 父仓库状态

命令：

```bash
git status --short --branch --untracked-files=all
```

观察：

```text
## main...origin/master [ahead 2]
 M .trellis/tasks/06-29-feishu-codex-remote-actions/...
 M agent-notify/...
?? agent-notify/internal/codexhooks/response.go
?? agent-notify/internal/state/approval.go
```

说明：

- 父仓库当前在 `main`，领先远端 `origin/master` 2 个提交。
- `agent-notify/.git` 已删除，`agent-notify/` 现在由父仓库直接追踪。
- 当前飞书远程审批实现仍未提交。

## agent-notify 子仓库状态

说明：

- 这一节已不再适用：`agent-notify/.git` 已删除。
- 后续只需要使用父仓库的 `git status` / `git diff` 查看整体改动。

## 当前 agent-notify 架构观察

`internal/codexhooks/settings.go`：

- 只安装 `PermissionRequest` 和 `Stop`。
- hook 命令是 `agent-notify handle-codex-hook`。

`internal/codexhooks/event.go`：

- `PermissionRequest` 映射为 `permission_required`。
- `Stop` 映射为 `run_completed`。
- 其他 Codex hook 事件当前会被视为 unsupported。

`internal/notify/feishu.go`：

- 当前飞书能力是发送 interactive card。
- 发送目标当前通过飞书 application creator open_id 获取。
- 没有接收飞书回复、按钮回调或消息事件的实现。

`internal/notify/message.go`：

- `Sender` 接口只有 `Send(ctx, msg) error`。
- 当前抽象是单向通知，不是双向会话。

`internal/cli/root.go`：

- 当前命令包括 init、claude、test、doctor、handle-claude-hook、handle-codex-hook。
- 没有 `serve`、`listen`、`daemon` 等后台监听入口。

## 初步结论

- 扩展“飞书远程审批 Codex PermissionRequest”是当前任务唯一范围。
- 扩展“完成通知后回复继续”或“飞书随时发布新任务”需要后台监听与会话管理，已明确排除。
- `agent-notify/.git` 已删除，当前作为父仓库普通目录管理。
- 当前实现采用飞书按钮打开一次性审批 URL：hook 临时启动 HTTP 回调监听，按钮访问后写入审批结果。
- 后续检查应专注于审批请求 ID、一次性 token、过期、防重放、hook allow/deny 返回和超时安全策略。

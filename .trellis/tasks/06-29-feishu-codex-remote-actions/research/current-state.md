# 当前状态调研

## 父仓库状态

命令：

```bash
git status --short --branch --untracked-files=all
```

观察：

```text
## master...origin/master [ahead 1]
?? agent-notify/
?? windows配置.md
```

说明：

- 父仓库当前领先远端 1 个提交。
- `agent-notify/` 仍是未跟踪目录。
- `windows配置.md` 是本轮新增文档。

## agent-notify 子仓库状态

命令：

```bash
git -C agent-notify status --short --branch --untracked-files=all
```

观察：

```text
## main...origin/main
 D .github/workflows/release.yml
?? .agents/...
?? .claude/...
?? .codex/...
?? .trellis/...
?? AGENTS.md
```

说明：

- `agent-notify/` 内部仍是独立 Git 仓库。
- 当前删除了 `.github/workflows/release.yml`。
- 当前有大量 Trellis/agent 配置文件未跟踪。
- 父仓库不会追踪子仓库内部具体文件，除非改成普通目录或 submodule。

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

- 扩展“飞书回复已有 Codex 审批/完成通知”是可规划的，但需要新增接收链路。
- 扩展“飞书随时发布新任务”会要求后台服务和 Codex 会话管理，不适合作为第一阶段。
- 实现前应先决定 `agent-notify/` 的 Git 管理方式，避免父仓库和子仓库状态混乱。

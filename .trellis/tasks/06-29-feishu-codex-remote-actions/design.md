# 飞书双向 Codex 控制扩展设计

## 当前架构摘要

`agent-notify` 当前是通知型 CLI：

```text
Codex hook
  -> agent-notify handle-codex-hook
  -> parse hook stdin
  -> build notify.Message
  -> dispatch to enabled senders
  -> FeishuSender sends interactive card
  -> process exits
```

关键代码边界：

- Codex hooks 安装在 `internal/codexhooks/settings.go`，当前只托管 `PermissionRequest` 和 `Stop`。
- Codex hook payload 解析在 `internal/codexhooks/event.go`。
- 通知分发在 `internal/agenthooks/dispatch.go`。
- 飞书卡片发送在 `internal/notify/feishu.go`。
- 当前 `notify.Sender` 只有 `Send(ctx, msg)`，没有接收消息或回调接口。

因此，双向能力不是“给飞书卡片加两个按钮”这么小的改动；必须新增一条接收链路。

## 能力分层

### Layer 1: 通知增强

只改飞书卡片内容：

- 在 `permission_required` 卡片里展示请求 ID、过期时间、操作摘要。
- 在 `run_completed` 卡片里展示最后回复摘要。
- 可选加入按钮，但按钮如果没有回调接收端，只能打开链接或作为视觉提示。

价值有限，但风险低。

### Layer 2: Hook 内等待飞书结果

适合第一阶段。

```text
PermissionRequest hook starts
  -> create pending request
  -> send Feishu card with approve/deny actions
  -> wait for result until timeout
  -> output Codex allow/deny response
```

需要新增：

- pending request store：request id、session id、turn id、event、expiry、result。
- 飞书交互接收端：长连接或本地回调接收。
- hook 返回 Codex 所需 JSON 的协议封装。
- 超时、取消、防重放逻辑。

优点：

- 不需要长期管理 Codex 会话。
- 只在 Codex 等待审批时运行。
- 比“手机发布新任务”小得多。

风险：

- hook 的执行超时限制需要确认。
- 如果飞书事件接收必须依赖公网回调，部署复杂度会上升。
- 如果使用常驻监听进程，hook 和监听进程之间需要 IPC 或本地状态文件。

### Layer 3: 完成后飞书回复继续

适合作为第一阶段的延伸。

```text
Stop hook starts
  -> send completion card
  -> wait short window for Feishu text reply
  -> if reply exists, return continuation reason
  -> otherwise exit normally
```

注意：

- 这不是“随时发新任务”，而是“借当前 Stop hook 窗口追加下一步”。
- 需要确认当前 Codex 版本对 `Stop` hook continuation 的返回协议。
- 需要避免每次完成都长时间阻塞，默认等待窗口应较短且可配置。

### Layer 4: 常驻飞书控制服务

适合第二阶段，不建议第一阶段做。

```text
agent-notify serve
  -> listen Feishu messages/events
  -> authorize sender
  -> route command to workspace/session
  -> start or attach Codex
  -> stream status back to Feishu
```

新增复杂度：

- 后台进程生命周期。
- 多工作区选择。
- Codex CLI/桌面端任务启动方式。
- 会话状态、并发任务、取消任务。
- 权限和危险命令边界。
- 日志和审计。

这已经接近一个独立的远程控制 bridge。

## 推荐第一阶段设计

建议第一阶段只做：

1. 仓库接入方式决策。
2. 验证 Codex hook 返回协议。
3. 验证飞书事件接收方式。
4. 设计 `PendingActionStore`。
5. 实现 `PermissionRequest` 的 approve/deny。
6. 可选实现 `Stop` 的短窗口回复继续。

暂不做：

- 任意时间从飞书发布新任务。
- 长期后台会话管理。
- 多用户/多设备。
- 完整移动端控制台。

## 飞书接收路径选项

### 选项 A：飞书事件订阅公网回调

优点：

- 标准、稳定。
- 适合接收卡片回调和消息事件。

缺点：

- 需要公网 HTTPS 服务或隧道。
- 和用户“配置尽量简单”的目标冲突。

### 选项 B：飞书长连接 / WebSocket 事件订阅

优点：

- 理论上不需要公网入口。
- 更适合本地/WSL/公司 Linux 环境。

缺点：

- 需要确认当前扫码绑定应用是否支持。
- 可能需要新增 `serve` 进程，或在 hook 内临时建立连接等待。

### 选项 C：通过飞书消息轮询

优点：

- 概念简单。

缺点：

- 飞书开放平台未必提供适合此场景的简洁轮询。
- 延迟和限流风险较高。

推荐优先验证选项 B；如果不可行，再评估 A。

## 数据模型草案

```go
type PendingAction struct {
    ID        string
    Agent     string
    Event     string
    SessionID string
    TurnID    string
    Workspace string
    CreatedAt time.Time
    ExpiresAt time.Time
    Status    string // pending, approved, denied, expired, consumed
    Result    string
    Reason    string
}
```

存储优先级：

1. MVP 可用 JSON 文件，便于少依赖。
2. 如果需要并发和可靠锁，再升级 SQLite。

## 安全边界

- 只接受绑定飞书用户的回复或按钮操作。
- 每个请求必须有随机 ID 和过期时间。
- approve/deny 结果只能消费一次。
- 默认不在飞书展示完整敏感命令或长上下文。
- 日志不能记录 app secret、token、完整敏感 payload。
- 超时默认拒绝或退出不决策，不能默认批准。

## 需要验证的外部协议

- Codex `PermissionRequest` hook 返回 allow/deny 的精确 JSON schema。
- Codex `Stop` hook continuation 的精确 JSON schema。
- Codex CLI 与 Windows 桌面客户端是否一致支持这些返回协议。
- 飞书 interactive card button/action 回调的 Go SDK 接入方式。
- 飞书普通文本消息事件的 Go SDK 接入方式。
- 当前 `hellolib/client-tools` 飞书扫码绑定生成的应用权限范围。

## 推荐仓库策略

在开始实现前先选择一种：

- 如果准备给上游贡献：fork `hellolib/agent-notify`，在 fork 中开发。
- 如果只做本地实验：保留 `agent-notify/` 独立仓库，在子仓库内开发。
- 如果希望父项目完整追踪代码：先移除子目录 `.git/`，确认不需要保留上游历史，再纳入父仓库。

不建议在“父仓库认为未跟踪目录、子仓库又有独立变更”的状态下直接改大量代码。

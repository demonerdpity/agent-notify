# 飞书远程审批设计

## 当前架构

`agent-notify` 当前是单向通知链路：

```text
Codex PermissionRequest
  -> agent-notify handle-codex-hook
  -> parse hook stdin
  -> build notify.Message
  -> FeishuSender sends card
  -> process exits
```

关键代码边界：

- `internal/codexhooks/settings.go`：安装 Codex `PermissionRequest` 和 `Stop` hooks。
- `internal/codexhooks/event.go`：解析 Codex hook payload。
- `internal/codexhooks/handler.go`：读取 stdin 并分发通知。
- `internal/agenthooks/dispatch.go`：根据配置调用通知渠道。
- `internal/notify/feishu.go`：发送飞书 interactive card。

远程审批只扩展 `PermissionRequest` 链路，不改变 `Stop` 行为。

## 目标链路

```text
Codex PermissionRequest
  -> agent-notify handle-codex-hook
  -> create approval request
  -> send Feishu card with approve / deny
  -> wait for result until timeout
  -> output Codex allow / deny JSON
  -> exit
```

这个等待是合理的，因为 Codex 在 `PermissionRequest` 阶段本来就在等待权限决定。

## 非目标链路

这些不做：

```text
Stop hook waits for Feishu reply
Feishu message starts new Codex task
agent-notify serve controls Codex sessions
```

如果未来需要这些，应另开任务。

## 模块设计

### 1. Codex hook response

新增模块：

```text
internal/codexhooks/response.go
```

职责：

- 生成 `PermissionRequest` allow JSON。
- 生成 `PermissionRequest` deny JSON。
- 保持 stdout 只输出 Codex 期望读取的结构化结果。

### 2. Approval request store

新增模块：

```text
internal/state/approval.go
```

职责：

- 创建审批请求。
- 记录 request id、session id、turn id、tool name、cwd、expires_at。
- 记录审批状态：pending、approved、denied、expired、consumed。
- 保证结果只能消费一次。

MVP 可使用 JSON 文件存储；若并发/锁复杂度升高，再考虑 SQLite。

### 3. Feishu approval card

扩展：

```text
internal/notify/feishu.go
```

职责：

- `permission_required` 事件启用远程审批时，发送带按钮的卡片。
- 卡片按钮携带 request id 和 action。
- 卡片展示摘要，不展示完整敏感 payload。

注意：通用 `notify.Sender` 仍然保持单向发送接口。远程审批逻辑不要硬塞进所有通知渠道。

### 4. Approval callback receiver

新增逻辑：

```text
PermissionRequest hook process
  -> starts temporary HTTP callback server
  -> Feishu button opens one-time approval URL
  -> callback resolves approval store
```

职责：

- 接收飞书卡片按钮打开的一次性 URL 请求。
- 校验 request id 和一次性 token。
- 校验过期时间、防重放。
- 将结果写入 approval store。

该方案不需要 `agent-notify serve`，但要求 `callback_base_url` 能从手机访问到 hook 临时监听的 HTTP 服务。
因为没有接入飞书事件订阅，MVP 无法校验点击者 open_id；安全边界是高熵一次性 token、过期时间和单次消费。

### 5. Hook wait loop

`handle-codex-hook` 遇到 `PermissionRequest` 且远程审批启用时：

1. 创建 approval request。
2. 发送飞书审批卡片。
3. 等待结果，默认 5 分钟。
4. approved：输出 allow。
5. denied：输出 deny。
6. timeout/error：不默认批准，建议输出 deny 或退出不决策，具体按 Codex hook 协议验证后决定。

## 配置草案

```yaml
notify:
  codex:
    channels:
      feishu:
        enabled: true

interactive:
  codex:
    permission_approval:
      enabled: false
      timeout_seconds: 300
      default_on_timeout: deny
      callback_listen: 127.0.0.1:39281
      callback_base_url: https://your-reachable-host.example.com
```

原则：

- 默认关闭远程审批，避免改变现有用户行为。
- 开启后只影响 Codex `PermissionRequest`。
- timeout 需要小于或等于 Codex hook 实际允许等待时间。

## 安全策略

- 一次性 URL 中包含随机 token，防止只靠 request id 操作。
- request id 使用高熵随机值。
- 请求过期后按钮无效。
- 结果只能消费一次。
- 超时不批准。
- MVP 不校验飞书 open_id；如果未来需要身份校验，应改用飞书事件回调/长连接并验证操作者。
- 日志不记录 app secret、token 或完整敏感 payload。
- 卡片只展示必要摘要。

## 最小实现路径

1. 验证 Codex `PermissionRequest` 返回 schema。
2. 验证飞书卡片按钮打开 URL 的移动端行为。
3. 增加 Codex response helper。
4. 增加 approval store。
5. 增加飞书审批卡片。
6. 增加临时 HTTP 审批回调。
7. 在 `handle-codex-hook` 中接入等待审批。
8. 增加单元测试和手工测试说明。

## 风险

- 手机无法访问 `callback_base_url` 时无法完成远程审批。
- 固定 `callback_listen` 端口可能与本机其他服务冲突。
- Codex hook timeout 可能小于期望审批窗口。
- Windows 桌面版 Codex 对 hook 返回结果支持可能与 CLI 不一致。
- 如果 stdout/stderr 处理不当，可能影响 Codex 读取 hook 决策。

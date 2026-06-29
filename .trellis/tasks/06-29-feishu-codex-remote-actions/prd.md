# agent-notify 飞书远程审批扩展规划

## 背景

用户已将 `agent-notify` 源码纳入本项目，用于接收 Codex 的飞书通知。当前能力是单向通知：Codex 触发 hook 后，`agent-notify` 发送飞书消息，然后退出。

现在需求收敛为：**只在 Codex 需要权限审批时，允许用户通过飞书远程批准或拒绝**。不做完成后回复、不做手机发布新任务、不做后台远程控制。

当前仓库状态：

- 本项目分支已改为 `main`。
- `agent-notify/.git` 已删除，`agent-notify/` 作为父仓库普通目录管理。
- 已有初始化提交 `d8400b8 初始化提交`，当前规划文件有后续未提交修改。

## 目标

在 `agent-notify` 现有 Codex hook 通知链路基础上，规划并实现一个可选的飞书远程审批能力：

1. Codex `PermissionRequest` 触发时，飞书通知提供批准 / 拒绝操作。
2. 用户在飞书上操作后，当前等待中的 hook 获取审批结果。
3. hook 向 Codex 返回允许或拒绝的结构化结果。
4. 现有单向通知能力保持可用。
5. 该能力默认关闭，通过配置显式开启。

## 非目标

- 不做 Codex `Stop` 后飞书回复继续。
- 不做手机发布新任务。
- 不做 `agent-notify serve` 常驻后台控制器。
- 不做完整远程 Codex 会话管理。
- 不做多用户、多设备协作。
- 不替代 Codex 原生审批界面。
- 不自研手机 App。

## 用户需求

- 用户已经能收到 Codex 权限审批提醒，但希望不必回到电脑上点击审批。
- 审批动作通常很快，用户只需要在飞书里看清请求摘要并批准或拒绝。
- 超时、网络异常或无法确认身份时，不能默认批准。
- 配置体验应尽量延续 `agent-notify` 当前风格，不引入大规模新部署。

## 功能范围

### 必须支持

- 仅处理 Codex `PermissionRequest`。
- 飞书审批卡片包含：
  - 请求摘要
  - 工具名或操作类型
  - 工作目录摘要
  - 过期时间
  - 批准 / 拒绝入口
- 每个审批请求有唯一 ID。
- 每个审批请求有过期时间，默认建议 5 分钟，可配置。
- 审批结果只能消费一次，防重放。
- 一次性审批 URL 必须包含高熵 token；MVP 不接入飞书事件订阅，因此不校验飞书 open_id。
- hook 根据审批结果返回 Codex allow / deny。
- 超时或接收失败时，不默认批准。

### 可选支持

- 拒绝时允许用户填写简短原因。
- 飞书卡片更新状态，例如已批准、已拒绝、已过期。
- 配置项支持关闭远程审批，仅保留通知。

## 约束

- 现有 `agent-notify` 是 Go CLI，当前架构是 hook 触发一次、发送通知、进程退出。
- 远程审批可以允许 `PermissionRequest` hook 临时阻塞等待，因为 Codex 本来就在等待权限决定。
- 不允许在 `Stop` hook 中等待用户回复。
- 当前实现路线不使用飞书事件订阅；飞书卡片按钮打开一次性审批 URL。
- 启用远程审批时，运行 Codex 的机器会在 hook 等待期间临时启动 HTTP 回调监听。
- 用户必须提供手机可访问的 `callback_base_url`，例如 Tailscale、Cloudflare Tunnel、frp 或同一局域网地址。

## 验收标准

- [x] 规划明确只做 `PermissionRequest` 远程审批。
- [x] 规划明确排除 `Stop` 回复继续、手机发布任务和后台控制器。
- [x] 规划说明审批请求的唯一 ID、过期、防重放和一次性 token 安全边界。
- [x] 规划给出最小代码改动路径。
- [x] 规划列出需要验证的 Codex hook 返回协议和审批回调 URL 可达性。
- [ ] 后续实现不破坏现有飞书单向通知。

## 开放问题

- Codex 当前版本 `PermissionRequest` allow / deny 返回 JSON 的精确 schema 是什么？
- Windows 桌面版 Codex 是否和 CLI 一样支持 hook 返回审批结果？
- 飞书移动端点击卡片按钮打开审批 URL 的体验是否足够顺滑？
- 用户家里/公司环境中，`callback_base_url` 应优先使用 Tailscale、Cloudflare Tunnel、frp 还是局域网地址？
- hook 等待审批的 timeout 是否受 Codex 外层 hook timeout 限制，最大可设置多少？

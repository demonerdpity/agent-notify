# 实施计划：飞书远程审批

## 当前规划状态

本任务处于 implementation 阶段。范围已收敛为：**只做 Codex `PermissionRequest` 的飞书远程批准 / 拒绝**。

明确不做：

- `Stop` 后回复继续。
- 飞书发布新任务。
- `agent-notify serve` 后台控制器。
- 完整远程 Codex 会话管理。

## 前置验证

- [ ] 验证 Codex `PermissionRequest` allow / deny 的精确返回 JSON。
- [ ] 验证 Windows 桌面版 Codex 是否支持同样的 hook 返回审批结果。
- [ ] 验证飞书卡片按钮打开 URL 的移动端行为。
- [ ] 验证 `callback_base_url` 能从手机访问到本机 `callback_listen`。
- [ ] 验证 hook timeout 是否允许等待默认 5 分钟。

## 实现切片

### 1. Codex response helper

- [x] 新增 `internal/codexhooks/response.go`。
- [x] 实现 allow response。
- [x] 实现 deny response。
- [x] 单元测试 JSON 结构。

### 2. Approval store

- [x] 新增 `internal/state/approval.go`。
- [x] 支持 create / resolve / consume / expire。
- [x] request id 使用随机高熵 ID。
- [x] 结果只能消费一次。
- [x] 单元测试过期、防重放、重复消费。

### 3. 配置项

- [x] 增加远程审批开关，默认关闭。
- [x] 增加 timeout 配置，默认 300 秒。
- [x] 增加 timeout 默认行为配置，默认不批准。
- [x] 保持旧配置兼容。

### 4. 飞书审批卡片

- [x] `permission_required` 卡片支持批准 / 拒绝按钮。
- [x] 按钮携带 request id 和 action。
- [x] 卡片展示请求摘要、过期时间、工作目录摘要。
- [x] 不展示完整敏感 payload。
- [x] 单元测试卡片结构。

### 5. 审批结果回调

- [x] hook 内临时启动 HTTP 回调监听。
- [x] 飞书按钮 URL 携带 request id、action 和一次性 token。
- [x] 校验 token、request id、过期时间、防重放。
- [x] 将 approved / denied 写入 approval store。

### 6. PermissionRequest 闭环

- [x] `handle-codex-hook` 识别 `PermissionRequest`。
- [x] 远程审批未启用时，保持现有通知行为。
- [x] 远程审批启用时，创建审批请求并发送飞书卡片。
- [x] hook 等待审批结果到 timeout。
- [x] approved 输出 allow。
- [x] denied 输出 deny。
- [x] timeout/error 不默认批准。

## 验证命令

在仓库根目录：

```bash
cd agent-notify
go test ./...
```

当前执行环境没有 Go 工具链，`go test ./...` 会失败为 `go: command not found`；需要在安装 Go 后补跑。

手工验证：

```bash
agent-notify test feishu
agent-notify handle-codex-hook < testdata/codex-hooks/permission_request.json
```

Codex 集成验证：

```text
/hooks
```

确认 `PermissionRequest` hook 已安装、已信任、已启用。

## 回滚方案

- 远程审批默认关闭。
- 出现问题时关闭配置即可回到单向通知。
- 飞书事件接收不可用时，不影响原有通知。
- 超时或异常不能默认批准。

## 评审检查点

- [ ] 不破坏现有飞书单向通知。
- [ ] 不影响 `Stop` 完成通知。
- [ ] 不影响企业微信、钉钉、Bark、ntfy、Slack 等渠道。
- [ ] 不把审批等待逻辑塞进通用 `notify.Sender` 接口。
- [ ] stdout 只输出 Codex 期望的 hook 决策 JSON。
- [ ] stderr / 日志不包含 secrets。

# 实施计划：agent-notify 飞书双向 Codex 控制扩展

## 当前规划状态

本任务处于 planning 阶段，不应直接实现功能。启动实现前需要用户确认仓库策略和第一阶段范围。

## 前置检查

- [ ] 确认 `agent-notify/` 是作为独立仓库、submodule、fork，还是父仓库普通目录管理。
- [ ] 清理或解释 `agent-notify` 子仓库当前未提交变更。
- [ ] 确认目标运行环境：Codex CLI、Windows 桌面客户端、VS Code 插件，或多环境兼容。
- [ ] 确认第一阶段是否只做 `PermissionRequest` approve/deny。
- [ ] 确认是否把 `Stop` 后回复继续纳入第一阶段。

## 研究任务

- [ ] 查 Codex 官方 hooks 文档，记录 `PermissionRequest` 返回 allow/deny schema。
- [ ] 查 Codex 官方 hooks 文档，记录 `Stop` continuation schema。
- [ ] 本地构造 Codex hook payload，验证 `handle-codex-hook` 当前 stdout/stderr 行为。
- [ ] 查飞书 Go SDK 长连接事件订阅能力。
- [ ] 查飞书 interactive card action 回调能力。
- [ ] 查 `hellolib/client-tools` 飞书扫码绑定保存的配置和权限范围。

## Phase 1 实现切片建议

### 1. 仓库接入整理

- [ ] 选择仓库策略。
- [ ] 确保父仓库和 `agent-notify` 子仓库 Git 状态不会互相误导。
- [ ] 记录后续开发命令应在父仓库还是 `agent-notify/` 子仓库执行。

### 2. Hook 返回协议封装

- [ ] 为 Codex hook 返回值新增小模块，例如 `internal/codexhooks/response.go`。
- [ ] 增加 `Allow(reason)`, `Deny(reason)`, `Continue(reason)` 等结构化输出函数。
- [ ] 增加单元测试覆盖 JSON 输出。

### 3. Pending action store

- [ ] 新增 pending action 数据结构。
- [ ] 支持 create、resolve、consume、expire。
- [ ] 防止重复消费同一 request id。
- [ ] 增加文件锁或明确 MVP 并发限制。

### 4. 飞书交互卡片

- [ ] `permission_required` 卡片增加批准/拒绝按钮。
- [ ] 按钮携带 request id 和 action。
- [ ] 卡片不展示完整敏感 payload。
- [ ] 测试卡片 JSON 构造。

### 5. 飞书事件接收

二选一后再实现：

- [ ] 长连接监听：新增本地等待器或 `serve` 子命令。
- [ ] 公网回调：新增 HTTP handler 和部署说明。

### 6. PermissionRequest 闭环

- [ ] hook 创建 pending action。
- [ ] hook 发送飞书卡片。
- [ ] hook 等待 approve/deny 到超时。
- [ ] approve 输出 Codex allow。
- [ ] deny 输出 Codex deny。
- [ ] timeout 不默认批准。

### 7. Stop 回复继续

- [ ] 仅在用户确认纳入第一阶段后实施。
- [ ] `run_completed` 卡片提示可短时间回复。
- [ ] 收到绑定用户文本后输出 continuation。
- [ ] 未收到回复时正常结束。

## 验证命令

在 `agent-notify/` 子仓库内：

```bash
go test ./...
```

如果本机没有 Go，需要先安装 Go 或使用项目已有 CI/构建环境。

手工验证：

```bash
agent-notify test feishu
agent-notify handle-codex-hook < testdata/codex-hooks/permission_request.json
agent-notify handle-codex-hook < testdata/codex-hooks/stop.json
```

Codex 集成验证：

```text
/hooks
```

确认 `PermissionRequest` 和 `Stop` hook 已安装、已信任、已启用。

## 回滚方案

- 保留现有单向通知逻辑作为默认路径。
- 双向能力默认关闭，通过配置项启用。
- 如果飞书事件接收不可用，自动退回单向通知。
- 如果 hook 等待超时，不能默认批准，应退出不决策或拒绝。

## 评审检查点

- [ ] 不破坏现有飞书单向通知。
- [ ] 不破坏企业微信、钉钉、Bark、ntfy、Slack 等渠道。
- [ ] 不把双向能力耦合进通用 `notify.Sender` 接口。
- [ ] 不在日志中输出 secrets 或完整敏感 payload。
- [ ] 新增配置默认保持关闭。
- [ ] README 明确区分单向通知、飞书审批、飞书发布新任务。

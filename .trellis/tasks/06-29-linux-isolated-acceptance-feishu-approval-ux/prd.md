# Linux 隔离验收与飞书审批体验增强 PRD

## 背景

上一轮 `feishu-codex-remote-actions` 任务已经实现了 Codex `PermissionRequest`
触发飞书远程审批的基础能力，并在 Windows + Go 1.26.4 环境完成了核心 Go
验收：

- `go test ./...` 通过。
- `go build ./cmd/agent-notify` 通过。
- 默认关闭远程审批时，`PermissionRequest` 和 `Stop` hook 会回到原有单向通知路径，stdout 不输出 Codex 决策 JSON。
- `internal/codexhooks`、`internal/state`、`internal/notify` 的远程审批核心单测通过。
- 测试过程中发现 Windows 下 Go 的 `os.UserHomeDir()` 会读取 `USERPROFILE`，只设置 `HOME` 会污染真实用户目录；该约定已记录到后端质量规范。

当前仍需要一个从干净 Linux 环境继续的完整验收方案。该 Linux 环境假设一开始没有 Go，并且验收过程不得污染宿主机已有的 `HOME`、Go 模块缓存、npm 全局目录、Codex 配置、Feishu CLI 配置或 agent-notify 用户状态。

同时，飞书消息体验需要升级：当前通知信息太短，无法完整判断权限请求或运行结束上下文。下一步必须让权限请求和回复结束通知都展示完整信息，或者提供可展开的完整信息；需要审批权限时，用户应能在飞书侧只选一次，就完成与 Codex 本地 1、2、3 选项等价的决策。

## 目标

1. 规划一套 Linux 从零开始的隔离验收流程：
   - Linux 初始状态没有 Go。
   - 所有工具、缓存、配置、构建产物和验收状态都写入临时隔离目录。
   - 验收完成后可以删除隔离目录，不影响宿主机。
2. 明确下一步飞书审批体验增强需求：
   - `PermissionRequest` 通知展示完整或可展开的请求信息。
   - `Stop` / 回复结束通知展示完整或可展开的最终回复信息。
   - 权限审批卡提供同意、拒绝两个入口，并提供输入框或等价输入控件来选择/填写 Codex 的 1、2、3 选项。
   - 用户在飞书侧选择一次即可完成审批，不需要回到电脑上再选。
3. 形成可实现、可验证、可回滚的业务实现方案和验收清单。

## 用户价值

- 用户可以在一台干净 Linux 机器或 CI-like 临时环境里复现完整验收，不依赖本机已经装好的 Go、npm、Codex 或 Feishu 状态。
- 用户在飞书上看到的是足够完整的权限请求和最终回复，不需要因为消息过短回到电脑上确认上下文。
- 用户在飞书上能表达与 Codex 本地审批选项一致的决策，减少误批、错批和二次确认成本。

## 已确认事实

- 仓库是 Go CLI 项目，Go module 位于 `agent-notify/go.mod`，声明 `go 1.25.0`。
- 当前 Windows 验收使用 `C:\Program Files\Go\bin\go.exe` 运行成功。
- 当前远程审批实现默认关闭，通过 `interactive.codex.permission_approval.enabled` 显式开启。
- 当前飞书审批卡已有批准和拒绝两个 URL 按钮，但没有输入框，也没有 Codex 1、2、3 选项的完整映射。
- 当前 `PermissionRequest` 消息正文只包含很短的工具名和授权提示。
- 当前 `Stop` 消息最多截断 `last_assistant_message` 到 200 字符。
- 当前 Codex hook 响应 helper 输出 `hookSpecificOutput.hookEventName`、`permissionDecision` 和 `permissionDecisionReason`。
- `npx` 子包不是本次主线，但当前 `npm test` 会因为缺少 `node_modules/tar` 和 `npx/bin/agent-notify.js` 失败；该问题应单独处理，不阻塞本任务的 Go/Codex/Feishu 主链路验收。

## 需求

### Linux 隔离验收

- 验收必须从没有 Go 的 Linux 环境开始。
- 不允许使用会污染宿主机的全局安装路径作为默认方案，例如 `/usr/local/go`、`~/.cache/go-build`、`~/go/pkg/mod`、`~/.agent-notify`、`~/.codex`、`~/.claude`、全局 npm prefix。
- Go 安装、Go build cache、Go module cache、GOPATH、npm cache、npm prefix、agent-notify config/state/log、Feishu CLI 状态、Codex hook 配置都必须放入同一个隔离根目录。
- 验收命令必须显式导出 `HOME`、`USERPROFILE`、`XDG_CONFIG_HOME`、`XDG_CACHE_HOME`、`GOPATH`、`GOMODCACHE`、`GOCACHE`、`NPM_CONFIG_CACHE` 和 `NPM_CONFIG_PREFIX`。
- 验收必须包含：
  - Go 版本安装和校验。
  - `go test ./...`。
  - `go build`。
  - 默认关闭远程审批时的本地 hook 回归。
  - 开启远程审批后的本地 callback approve / deny / replay / timeout 验证。
  - 至少一次真实飞书消息发送验证。
  - 至少一次真实 Codex `PermissionRequest` 端到端验证。
- 验收结束必须给出清理命令，并验证真实用户目录没有新增 `.agent-notify`、`.codex`、`.claude` 或 Go/npm 缓存污染。

### 飞书消息完整性

- `PermissionRequest` 通知必须展示或可展开展示：
  - agent、event、model、permission mode。
  - session id、turn id。
  - workspace/cwd。
  - tool name。
  - tool input 的完整 JSON 或安全摘要 + 可展开完整内容。
  - 过期时间、审批请求 ID。
  - 当前 callback base URL 或其安全摘要。
- `Stop` / 回复结束通知必须展示或可展开展示：
  - session id、turn id、workspace/cwd、model。
  - 完整 `last_assistant_message`，或短摘要 + 可展开完整内容。
  - 完成时间。
- 飞书卡片不得把 secrets、一次性 token、app secret、完整 bearer token 等敏感信息直接展示在正文或日志中。

### 权限审批交互

- 需要审批权限时，飞书侧必须提供：
  - 同意入口。
  - 拒绝入口。
  - 输入框或等价输入控件，用于表达 Codex 的 1、2、3 选项或拒绝原因。
- 业务上必须支持 Codex 本地 1、2、3 选项的一一映射；实现前需要通过真实 Codex 验证当前版本的精确选项含义和 hook 返回 schema。
- 用户在飞书侧只需要选择一次，不应再被要求回到电脑上进行第二次选择。
- 拒绝时应允许填写原因；如果没有填写原因，使用默认拒绝原因。
- 如果飞书输入框能力需要飞书事件订阅才能在卡片内提交，则方案必须明确：
  - MVP 是否使用“按钮打开一次性审批网页，网页中提供输入框”的方式。
  - 或者直接升级到飞书事件回调模式。
  - 两种方案的安全边界、部署成本和验收方式。

## 非目标

- 不在本规划任务中直接修改业务代码。
- 不实现长期后台控制器或完整远程 Codex 会话管理。
- 不允许 `Stop` hook 阻塞等待用户回复。
- 不允许手机端发起新 Codex 任务。
- 不把真实用户的个人配置或凭据提交到仓库。
- 不把 `npx` 包装层修复混入本任务；如需修复 `npx/bin/agent-notify.js` 缺失，应另开任务。

## 验收标准

- [ ] 新任务包含完整 `prd.md`、`design.md`、`implement.md`。
- [ ] Linux 验收方案从无 Go 环境开始，并且所有安装、缓存、状态、配置都位于隔离目录。
- [ ] 方案包含不污染真实 HOME、Go cache、npm cache、Codex 配置和 Feishu CLI 配置的验证步骤。
- [ ] 方案覆盖 `go test ./...`、构建、本地 hook 回归、callback approve/deny/replay/timeout、真实飞书发送、真实 Codex 端到端审批。
- [ ] PRD 明确要求权限请求和完成通知必须完整或可展开。
- [ ] PRD 明确要求审批交互必须包含同意、拒绝和输入框/等价输入控件，并映射 Codex 1、2、3 选项。
- [ ] design 明确 Codex 1、2、3 选项在实现前必须通过真实环境验证，不硬编码未经验证的含义。
- [ ] implement.md 给出可复制执行的 Linux 验收命令骨架和风险回滚点。

## 开放问题

- 当前目标 Codex 版本中，权限审批 1、2、3 选项的精确语义和 hook 返回 schema 是什么？
- 飞书移动端是否支持本项目需要的 in-card 输入提交；如果不支持，是否接受一次性审批网页承载输入框？
- 真实验收优先使用哪种 callback base URL：局域网地址、Tailscale、Cloudflare Tunnel、frp，还是公司内网代理？
- Linux 验收是否需要覆盖没有 npm 的环境，还是允许隔离目录中使用临时 npm prefix/cache？

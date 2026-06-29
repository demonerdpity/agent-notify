# Linux 隔离验收与飞书审批体验增强设计

## 总体边界

本任务是下一步验收与实现规划，不直接改业务代码。后续实现应分成两个可独立验收的切片：

1. Linux 隔离验收切片：证明现有远程审批实现可以在干净 Linux 环境中从零构建、测试、运行，并且不会污染宿主机。
2. 飞书审批体验增强切片：扩展消息内容和审批交互，使权限请求、完成通知和 Codex 三选项审批体验达到产品要求。

## 当前架构摘要

当前链路：

```text
Codex PermissionRequest
  -> agent-notify handle-codex-hook
  -> parse hook stdin
  -> create approval request when remote approval enabled
  -> send Feishu card
  -> wait for callback approve/deny/timeout
  -> write Codex allow/deny JSON to stdout
```

当前模块边界：

- `internal/codexhooks/event.go`：解析 Codex hook payload，生成 `notify.Message`。
- `internal/codexhooks/response.go`：输出 Codex hook decision JSON。
- `internal/codexhooks/handler.go`：处理远程审批主闭环和临时 callback server。
- `internal/state/approval.go`：审批状态存储、过期、防重放、一次性消费。
- `internal/notify/message.go`：通知消息结构。
- `internal/notify/feishu.go`：飞书 interactive card 构建和发送。
- `internal/app/setup/flow.go`：初始化时配置 Codex 远程审批。

## Linux 隔离验收设计

### 隔离根目录

验收流程以一个临时根目录为唯一写入区域：

```text
<run_root>/
  home/
    .agent-notify/
    .codex/
    .claude/
  xdg-config/
  xdg-cache/
  go/
    path/
    mod/
    build/
  npm/
    cache/
    prefix/
  tools/
    go/
  bin/
  logs/
  artifacts/
```

所有命令都通过环境变量绑定到该目录：

- `HOME=<run_root>/home`
- `USERPROFILE=<run_root>/home`
- `XDG_CONFIG_HOME=<run_root>/xdg-config`
- `XDG_CACHE_HOME=<run_root>/xdg-cache`
- `GOPATH=<run_root>/go/path`
- `GOMODCACHE=<run_root>/go/mod`
- `GOCACHE=<run_root>/go/build`
- `NPM_CONFIG_CACHE=<run_root>/npm/cache`
- `NPM_CONFIG_PREFIX=<run_root>/npm/prefix`
- `PATH=<run_root>/tools/go/bin:<run_root>/npm/prefix/bin:$PATH`

### Go 安装策略

默认验收方案不使用 `sudo`、`apt install golang`、`snap install go` 或 `/usr/local/go`。从 Go 官方 tarball 或公司镜像下载 Linux amd64/arm64 包，解压到 `<run_root>/tools/go`，只在当前 shell 的 `PATH` 中使用。

这样验收结束后删除 `<run_root>` 即可回滚 Go 安装、模块缓存和构建缓存。

### 依赖下载策略

Go 模块下载必须使用隔离的 `GOMODCACHE`。如果默认 `proxy.golang.org` 不可用，允许在验收命令中临时设置：

```bash
export GOPROXY=https://goproxy.cn,direct
```

该设置只在当前 shell 有效，不写入用户全局 Go 配置。

### 飞书 CLI / npm 隔离

如果 `agent-notify test feishu` 或 Feishu CLI preparation 需要 npm，必须使用隔离 npm 配置：

- `NPM_CONFIG_CACHE=<run_root>/npm/cache`
- `NPM_CONFIG_PREFIX=<run_root>/npm/prefix`
- `PATH=<run_root>/npm/prefix/bin:$PATH`

不允许写入全局 Node 安装目录或真实用户 npm cache。

### 不污染验证

验收前记录真实用户目录关键路径状态，验收后对比：

- `~/.agent-notify`
- `~/.codex`
- `~/.claude`
- `~/go`
- `~/.cache/go-build`
- npm global prefix 和 npm cache

验收命令不应创建或修改这些真实路径。

## 飞书消息体验增强设计

### 数据模型扩展方向

后续实现应让 `notify.Message` 或其 Codex 专用扩展携带完整上下文，而不是只放短 `Body` 字符串。建议引入可选结构：

```go
type CodexContext struct {
	HookEventName string
	SessionID     string
	TurnID        string
	CWD           string
	Model         string
	PermissionMode string
	ToolName      string
	ToolInputJSON string
	LastAssistantMessage string
}
```

`ParseMessage` 可以继续生成通用 `Title` / `Body`，同时填充 Codex 上下文。飞书卡片根据上下文决定展示完整内容或摘要 + 可展开内容。

### 完整 / 可展开展示

Feishu interactive card 可用以下形态之一：

- 短摘要字段：工具、工作目录、事件类型、过期时间。
- 可展开完整字段：`tool_input` JSON、`last_assistant_message`、session/turn/model。
- 如果飞书卡片组件无法真正折叠长文本，则使用“摘要 + 代码块完整内容”的布局，并限制 secrets 展示。

敏感字段处理：

- URL query 中的 `token` 不展示。
- app secret、bearer token、`sk-` 风格密钥必须脱敏。
- 日志只记录 request id、状态和错误摘要，不记录完整敏感 payload。

### Codex 1、2、3 选项映射

实现前必须先通过真实 Codex CLI / Desktop 验证当前版本 PermissionRequest 的本地 1、2、3 选项语义，以及 hook 返回 schema 是否只接受 `allow` / `deny`，还是支持更细粒度的 permission decision。

设计上先引入内部枚举，不直接把飞书按钮绑定到未经验证的字符串：

```go
type CodexPermissionChoice string

const (
	CodexChoice1 CodexPermissionChoice = "1"
	CodexChoice2 CodexPermissionChoice = "2"
	CodexChoice3 CodexPermissionChoice = "3"
)
```

验收确认后，再将三选项映射到实际 hook output：

```text
choice=1 -> verified Codex decision payload for option 1
choice=2 -> verified Codex decision payload for option 2
choice=3 -> verified Codex decision payload for option 3
```

如果 Codex hook 当前只支持 allow/deny，则必须在 design 中说明无法完全等价三选项，并选择可实现的退化策略，例如：

- option 1 / option 2 都映射为 allow，但 reason 中记录用户选择。
- option 3 映射为 deny。
- 后续等待 Codex hook schema 支持更细粒度决策再扩展。

### 飞书输入框方案选择

有两种实现路径：

#### 方案 A：一次性审批网页承载输入框

继续使用当前 URL callback 模型。飞书卡片提供：

- 同意按钮：打开一次性审批网页，默认同意。
- 拒绝按钮：打开一次性审批网页，默认拒绝。
- 审批网页包含：
  - 完整权限上下文。
  - Codex 1、2、3 选项输入框或 radio/select。
  - 拒绝原因输入框。
  - 提交按钮。

优点：

- 不需要飞书事件订阅。
- 复用当前一次性 token、过期、防重放模型。
- MVP 改动较小。

缺点：

- 输入框不在飞书卡片内，而在打开的审批页面内。
- 需要保证 `callback_base_url` 手机可达。

#### 方案 B：飞书卡片内输入 + 事件回调

改用飞书 interactive card form / action callback。飞书卡片内直接放输入框或选择器，提交后由服务端处理飞书事件。

优点：

- 用户体验更接近“在飞书消息里直接选一次”。
- 可校验飞书 open_id，安全边界更强。

缺点：

- 需要常驻或可达的事件回调服务。
- 超出当前“hook 临时 callback server”架构，接近 `agent-notify serve` 或云端 relay。
- 配置和部署成本更高。

建议 MVP 采用方案 A，并在 PRD 中明确如果产品必须要求“卡片内输入框”，则需要升级为方案 B 并另行评估后台服务。

## 验收数据流

### 默认关闭回归

```text
PermissionRequest payload
  -> handle-codex-hook
  -> remote approval disabled
  -> Dispatch one-way notification
  -> stdout empty
  -> log contains no sender / dispatch result
```

### 开启远程审批

```text
PermissionRequest payload
  -> handle-codex-hook
  -> create approval request
  -> start temporary callback server
  -> send Feishu approval card
  -> user chooses option
  -> callback validates id/token/action/expiry
  -> approval store resolves once
  -> hook consumes result once
  -> stdout contains verified Codex decision JSON
```

### 运行结束通知

```text
Stop payload
  -> handle-codex-hook
  -> ParseMessage includes full completion context
  -> Dispatch one-way notification
  -> stdout empty
```

`Stop` 不等待用户回复。

## 兼容性与回滚

- 远程审批保持默认关闭。
- 消息完整性增强不应改变 `notify.Sender` 的通用接口，除非必须；优先通过可选上下文结构扩展 `notify.Message`。
- 如果飞书完整卡片渲染失败，应回退为短摘要 + 安全文本，不影响 hook 决策。
- 如果审批 callback 启动、发送或等待失败，仍然默认不批准。
- Linux 验收目录可直接删除回滚。

## 风险

- Codex 当前版本的 1、2、3 选项 hook schema 可能不可完整表达。
- 飞书卡片内输入框可能需要事件订阅，和当前 URL-only MVP 不兼容。
- Linux 环境没有 Go、npm、curl、tar 中任一工具时，需要补充离线或镜像下载策略。
- callback base URL 如果手机不可达，真实端到端审批无法完成。
- 长消息可能超过飞书卡片字段限制，需要摘要 + 文件/网页展开策略。

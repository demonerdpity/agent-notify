# 实施与验收计划：Linux 隔离验收 + 飞书审批体验增强

## 阶段 0：准备原则

- 本任务已经开启；先补齐隔离验收与飞书 1/2/3 审批体验方案，再按独立切片实施。
- 后续执行前必须确认使用的 Linux 机器或容器是可销毁环境，且初始状态没有 Go。
- 所有命令都必须从仓库根目录或 `agent-notify/` Go module 目录执行，并显式设置隔离环境变量。
- 不要使用 `sudo` 安装 Go，不要写入 `/usr/local/go`，不要写入真实用户 HOME。
- 真实飞书和真实 Codex 验收必须先确认凭据与 Codex 二进制来源；不能把宿主机真实状态当成默认依赖。

## 阶段 1：Linux 隔离环境从零启动

在 Linux 仓库根目录执行：

```bash
set -euo pipefail

RUN_ROOT="$(pwd)/.trellis/workspace/acceptance/linux-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$RUN_ROOT"/{home,xdg-config,xdg-cache,tools,bin,logs,artifacts}
mkdir -p "$RUN_ROOT"/manifests
mkdir -p "$RUN_ROOT"/go/{path,mod,build}
mkdir -p "$RUN_ROOT"/npm/{cache,prefix}

export HOME="$RUN_ROOT/home"
export USERPROFILE="$RUN_ROOT/home"
export XDG_CONFIG_HOME="$RUN_ROOT/xdg-config"
export XDG_CACHE_HOME="$RUN_ROOT/xdg-cache"
export GOPATH="$RUN_ROOT/go/path"
export GOMODCACHE="$RUN_ROOT/go/mod"
export GOCACHE="$RUN_ROOT/go/build"
export NPM_CONFIG_CACHE="$RUN_ROOT/npm/cache"
export NPM_CONFIG_PREFIX="$RUN_ROOT/npm/prefix"
export PATH="$RUN_ROOT/tools/go/bin:$RUN_ROOT/npm/prefix/bin:$PATH"

printf 'RUN_ROOT=%s\n' "$RUN_ROOT" | tee "$RUN_ROOT/logs/env.txt"
```

记录真实用户目录基线：

```bash
REAL_HOME="${SUDO_USER:+$(getent passwd "$SUDO_USER" | cut -d: -f6)}"
REAL_HOME="${REAL_HOME:-$(getent passwd "$(id -un)" | cut -d: -f6)}"

manifest_path() {
  label="$1"
  path="$2"
  out="$RUN_ROOT/manifests/${label}.txt"
  if [ -e "$path" ]; then
    find "$path" -xdev -printf '%y\t%p\t%s\t%T@\n' 2>/dev/null | sort > "$out"
  else
    printf 'missing\t%s\n' "$path" > "$out"
  fi
}

manifest_path before-agent-notify "$REAL_HOME/.agent-notify"
manifest_path before-codex "$REAL_HOME/.codex"
manifest_path before-claude "$REAL_HOME/.claude"
manifest_path before-go "$REAL_HOME/go"
manifest_path before-go-build "$REAL_HOME/.cache/go-build"

npm config get cache 2>/dev/null | tee "$RUN_ROOT/logs/real-npm-cache-before.txt" || true
npm config get prefix 2>/dev/null | tee "$RUN_ROOT/logs/real-npm-prefix-before.txt" || true
```

## 阶段 2：隔离安装 Go

根据 Linux 架构选择 Go 包：

```bash
uname -s
uname -m
```

amd64 示例：

```bash
GO_VERSION="1.26.4"
GO_TARBALL="go${GO_VERSION}.linux-amd64.tar.gz"
GO_URL="https://go.dev/dl/${GO_TARBALL}"
GO_SHA256="<fill-from-official-download-page-or-company-mirror>"

curl -L "$GO_URL" -o "$RUN_ROOT/artifacts/$GO_TARBALL"
printf '%s  %s\n' "$GO_SHA256" "$RUN_ROOT/artifacts/$GO_TARBALL" | sha256sum -c -
tar -C "$RUN_ROOT/tools" -xzf "$RUN_ROOT/artifacts/$GO_TARBALL"
go version | tee "$RUN_ROOT/logs/go-version.txt"
go env GOPATH GOMODCACHE GOCACHE | tee "$RUN_ROOT/logs/go-env.txt"
```

验收点：

- `GO_SHA256` 不能留空或使用占位符。
- `go env GOPATH GOMODCACHE GOCACHE` 全部位于 `$RUN_ROOT`。
- 不运行 `go env -w`。

如果默认 Go proxy 不可用：

```bash
export GOPROXY=https://goproxy.cn,direct
```

## 阶段 2.5：Feishu CLI / keyring 写入位置确认

真实飞书验收前，必须确认 `hellolib/client-tools` 在 Linux 下保存飞书 app 凭据的位置：

```bash
rg "PrepareLarkCLI|ParseCliConfig|keyring|Secret Service|XDG|HOME" "$(go env GOMODCACHE)/github.com/hellolib/client-tools@"* -n \
  | tee "$RUN_ROOT/logs/client-tools-storage-search.txt"
```

验收点：

- 如果配置只写入 `$HOME` / `$XDG_CONFIG_HOME` / `$XDG_CACHE_HOME`，继续使用隔离环境。
- 如果使用系统 keyring / Secret Service，必须记录隔离方案；不能直接在真实宿主 keyring 中写入验收凭据。
- 如果无法确认存储位置，真实飞书发送验收暂停，只保留 mock / 单测验证。

## 阶段 3：Go 全量测试与构建

```bash
cd agent-notify
go test ./... | tee "$RUN_ROOT/logs/go-test.txt"
go build -o "$RUN_ROOT/bin/agent-notify" ./cmd/agent-notify
"$RUN_ROOT/bin/agent-notify" --version | tee "$RUN_ROOT/logs/agent-notify-version.txt"
```

验收点：

- `go test ./...` 退出码为 0。
- 构建产物只在 `$RUN_ROOT/bin/agent-notify`。
- 仓库目录没有新增 `agent-notify.exe`、`agent-notify` 或其他未跟踪构建产物。

## 阶段 4：默认关闭远程审批回归

PermissionRequest：

```bash
HOOK_HOME="$RUN_ROOT/home-default-permission"
mkdir -p "$HOOK_HOME"

HOME="$HOOK_HOME" \
USERPROFILE="$HOOK_HOME" \
XDG_CONFIG_HOME="$RUN_ROOT/xdg-config-default-permission" \
XDG_CACHE_HOME="$RUN_ROOT/xdg-cache-default-permission" \
"$RUN_ROOT/bin/agent-notify" handle-codex-hook \
  < testdata/codex-hooks/permission_request.json \
  > "$RUN_ROOT/logs/default-permission.stdout" \
  2> "$RUN_ROOT/logs/default-permission.stderr"

cat "$RUN_ROOT/logs/default-permission.stdout"
cat "$HOOK_HOME/.agent-notify/agent-notify.log" || true
```

Stop：

```bash
HOOK_HOME="$RUN_ROOT/home-default-stop"
mkdir -p "$HOOK_HOME"

printf '%s\n' '{"hook_event_name":"Stop","session_id":"sess","cwd":"/tmp/demo","last_assistant_message":"done"}' \
  | HOME="$HOOK_HOME" \
    USERPROFILE="$HOOK_HOME" \
    XDG_CONFIG_HOME="$RUN_ROOT/xdg-config-default-stop" \
    XDG_CACHE_HOME="$RUN_ROOT/xdg-cache-default-stop" \
    "$RUN_ROOT/bin/agent-notify" handle-codex-hook \
    > "$RUN_ROOT/logs/default-stop.stdout" \
    2> "$RUN_ROOT/logs/default-stop.stderr"

cat "$RUN_ROOT/logs/default-stop.stdout"
cat "$HOOK_HOME/.agent-notify/agent-notify.log" || true
```

验收点：

- stdout 为空。
- 不输出 Codex approval decision JSON。
- 不等待用户输入。
- 日志不包含 secrets。

## 阶段 5：本地 callback 行为验证

后续实现或补充测试时，至少覆盖：

- approve URL 返回 200，store 状态变为 approved，hook 输出 allow 或已验证的 option 1/2 decision。
- deny URL 返回 200，store 状态变为 denied，hook 输出 deny 或已验证的 option 3 decision。
- 重放同一 URL 返回 409。
- 过期后访问返回 409。
- 无效 token 返回 403。
- 无效 action 返回 400。

当前已有 `internal/codexhooks` 和 `internal/state` 单测覆盖 approve/replay/expire 的部分行为；体验增强实现后需要补充三选项和输入原因测试。

## 阶段 6：真实飞书发送验证

使用隔离 HOME 准备 Feishu CLI 状态：

```bash
FEISHU_HOME="$RUN_ROOT/home-feishu"
mkdir -p "$FEISHU_HOME"

HOME="$FEISHU_HOME" \
USERPROFILE="$FEISHU_HOME" \
XDG_CONFIG_HOME="$RUN_ROOT/xdg-config-feishu" \
XDG_CACHE_HOME="$RUN_ROOT/xdg-cache-feishu" \
NPM_CONFIG_CACHE="$RUN_ROOT/npm/cache" \
NPM_CONFIG_PREFIX="$RUN_ROOT/npm/prefix" \
PATH="$RUN_ROOT/tools/go/bin:$RUN_ROOT/npm/prefix/bin:$PATH" \
"$RUN_ROOT/bin/agent-notify" test feishu \
  > "$RUN_ROOT/logs/feishu-test.stdout" \
  2> "$RUN_ROOT/logs/feishu-test.stderr"
```

验收点：

- 飞书收到测试消息。
- npm 全局安装位置在 `$RUN_ROOT/npm/prefix`。
- npm cache 在 `$RUN_ROOT/npm/cache`。
- Feishu CLI 配置或 keyring 写入位置符合阶段 2.5 的隔离结论。
- 真实用户目录没有新增 Feishu CLI 配置。

## 阶段 7：真实 Codex PermissionRequest 端到端验收

### 7.1 安装 hook 到隔离 Codex HOME

先明确 Codex 二进制来源：

```bash
command -v codex | tee "$RUN_ROOT/logs/codex-binary.txt"
codex --version | tee "$RUN_ROOT/logs/codex-version.txt"
```

验收点：

- 如果使用宿主 `codex`，必须记录为只读外部前置依赖。
- 如果需要“完全从零”，必须补充 Codex CLI / Desktop 的隔离安装步骤。
- 不允许读取或写入真实 `~/.codex`。

```bash
CODEX_HOME="$RUN_ROOT/home-codex"
mkdir -p "$CODEX_HOME"

HOME="$CODEX_HOME" \
USERPROFILE="$CODEX_HOME" \
XDG_CONFIG_HOME="$RUN_ROOT/xdg-config-codex" \
XDG_CACHE_HOME="$RUN_ROOT/xdg-cache-codex" \
"$RUN_ROOT/bin/agent-notify" init
```

初始化时选择：

- Agent: Codex
- Channel: Feishu
- Events: `permission_required`, `run_completed`
- Enable remote approval: yes
- Callback base URL: 手机可访问地址

如果不能交互初始化，可手工写入 `$CODEX_HOME/.agent-notify/config.yaml` 和 `$CODEX_HOME/.codex/hooks.json`，但不得写入真实 `~/.codex`。

### 7.2 准备 callback base URL

可选方案：

- 同一局域网：`http://<linux-host-ip>:39281`
- Tailscale：`http://<tailscale-ip>:39281`
- Cloudflare Tunnel：临时 tunnel 指向 `http://127.0.0.1:39281`
- frp：临时 client 配置放在 `$RUN_ROOT`

验收点：

- 手机浏览器能访问 callback base URL。
- callback server 只在 hook 等待期间临时存在。

### 7.3 触发 Codex 权限请求

在同一个隔离 HOME 环境下启动 Codex，使其读取隔离 `.codex/hooks.json`。触发一个需要审批的命令，例如会请求 shell 权限的操作。

记录：

- Codex 本地显示的 1、2、3 选项文本，并确认产品语义为：1 同意、2 不同意、3 发表新的指导。
- 选项 1 / 2 / 3 分别需要的 hook stdout schema。
- 飞书收到的审批消息内容。
- 点击 1 同意、2 不同意、3 编辑指导并发送后的 Codex 行为。

验收点：

- 选项 1/2/3 的真实 hook schema 被记录到任务 research 或 design。
- 飞书侧选择一次即可完成审批。
- approve / deny / timeout 都不会默认批准。
- Codex 继续或拒绝行为与本地选项一致。

## 阶段 8：飞书审批体验增强实现清单

后续实现时建议按以下顺序：

1. 扩展 Codex hook payload 到 notify message 的完整上下文传递。
2. 为 `PermissionRequest` 构建完整/可展开飞书卡片。
3. 为 `Stop` 构建完整/可展开完成通知。
4. 引入 `CodexPermissionChoice` 内部模型：
   - `1` / approve / 同意。
   - `2` / deny / 不同意。
   - `3` / instruction / 发表新的指导。
5. 验证 Codex 1、2、3 精确 schema，并补充 response helper。
6. 优先验证飞书卡片内输入实现路径：
   - 目标：卡片内 1 / 2 一键完成，3 输入指导并发送。
   - 如果飞书卡片输入必须固定事件回调或长连接，单独评估事件回调切片。
   - 降级 MVP：1 / 2 卡片按钮一键完成，3 打开一次性审批网页填写指导。
7. 扩展 approval store，记录 choice、instruction、reason、actor、resolved_at、consumed_at。
8. 补充单测：
   - 完整 payload 展示。
   - 长文本/可展开内容。
   - secrets 脱敏。
   - choice 1/2/3 映射：1 allow，2 deny，3 instruction。
   - 指导语句输入。
   - callback validate / replay / timeout。
9. 跑 Linux 隔离验收全流程。

### 当前实现切片状态（2026-06-30）

- [x] 扩展 Codex hook payload 到 `notify.Message.Codex`，传递 session、turn、workspace、model、permission mode、tool name、tool input、last assistant message。
- [x] 飞书卡片展示 Codex 上下文、完整工具输入/完整回复，并对 token、secret、password、api key、bearer token、`sk-` 风格密钥做脱敏。
- [x] 审批卡从“批准 / 拒绝”升级为 `1 同意`、`2 不同意`、`3 新指导`。
- [x] `1` / `2` 继续使用一次性 URL 一键完成。
- [x] `3` 使用一次性审批网页承载指导输入框；提交后记录 choice、instruction、reason，并以 deny + reason 的方式回写当前 Codex hook。
- [x] 扩展 approval store，记录 choice、instruction、reason、actor、resolved_at、consumed_at。
- [x] 补充本地单测覆盖三选项按钮、指导提交、choice/instruction 落库、完整 Stop 消息、上下文展示和敏感字段脱敏。
- [ ] 在具备 Go 的 Linux 隔离环境中运行 `go test ./...` 和真实 Codex/Feishu 端到端验收。

## 阶段 9：清理与污染检查

验收结束：

```bash
manifest_path after-agent-notify "$REAL_HOME/.agent-notify"
manifest_path after-codex "$REAL_HOME/.codex"
manifest_path after-claude "$REAL_HOME/.claude"
manifest_path after-go "$REAL_HOME/go"
manifest_path after-go-build "$REAL_HOME/.cache/go-build"

diff -u "$RUN_ROOT/manifests/before-agent-notify.txt" "$RUN_ROOT/manifests/after-agent-notify.txt"
diff -u "$RUN_ROOT/manifests/before-codex.txt" "$RUN_ROOT/manifests/after-codex.txt"
diff -u "$RUN_ROOT/manifests/before-claude.txt" "$RUN_ROOT/manifests/after-claude.txt"
diff -u "$RUN_ROOT/manifests/before-go.txt" "$RUN_ROOT/manifests/after-go.txt"
diff -u "$RUN_ROOT/manifests/before-go-build.txt" "$RUN_ROOT/manifests/after-go-build.txt"
```

如果验收目录不再需要：

```bash
rm -rf "$RUN_ROOT"
```

不要删除真实用户目录中的任何文件。

## 回滚点

- Go 安装回滚：删除 `$RUN_ROOT/tools/go`。
- Go cache 回滚：删除 `$RUN_ROOT/go`。
- npm 回滚：删除 `$RUN_ROOT/npm`。
- agent-notify 状态回滚：删除 `$RUN_ROOT/home*`。
- callback/tunnel 回滚：停止临时进程，删除 `$RUN_ROOT` 下配置。
- Feishu 凭据回滚：按阶段 2.5 记录的存储位置删除隔离目录内凭据；如果误写真实 keyring，立即停止并人工确认后清理。
- 代码回滚：后续实现应独立提交，失败时 revert 对应实现提交。

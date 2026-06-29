# 实施与验收计划：Linux 隔离验收 + 飞书审批体验增强

## 阶段 0：准备原则

- 本任务当前只做规划，不启动代码实现。
- 后续执行前必须确认使用的 Linux 机器或容器是可销毁环境，且初始状态没有 Go。
- 所有命令都必须从仓库根目录或 `agent-notify/` Go module 目录执行，并显式设置隔离环境变量。
- 不要使用 `sudo` 安装 Go，不要写入 `/usr/local/go`，不要写入真实用户 HOME。

## 阶段 1：Linux 隔离环境从零启动

在 Linux 仓库根目录执行：

```bash
set -euo pipefail

RUN_ROOT="$(pwd)/.trellis/workspace/acceptance/linux-$(date +%Y%m%d-%H%M%S)"
mkdir -p "$RUN_ROOT"/{home,xdg-config,xdg-cache,tools,bin,logs,artifacts}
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

for p in "$REAL_HOME/.agent-notify" "$REAL_HOME/.codex" "$REAL_HOME/.claude" "$REAL_HOME/go" "$REAL_HOME/.cache/go-build"; do
  if [ -e "$p" ]; then
    stat "$p"
  else
    echo "missing $p"
  fi
done | tee "$RUN_ROOT/logs/real-home-before.txt"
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

curl -L "$GO_URL" -o "$RUN_ROOT/artifacts/$GO_TARBALL"
tar -C "$RUN_ROOT/tools" -xzf "$RUN_ROOT/artifacts/$GO_TARBALL"
go version | tee "$RUN_ROOT/logs/go-version.txt"
go env GOPATH GOMODCACHE GOCACHE | tee "$RUN_ROOT/logs/go-env.txt"
```

如果默认 Go proxy 不可用：

```bash
export GOPROXY=https://goproxy.cn,direct
```

不要运行 `go env -w`。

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
- 真实用户目录没有新增 Feishu CLI 配置。

## 阶段 7：真实 Codex PermissionRequest 端到端验收

### 7.1 安装 hook 到隔离 Codex HOME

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

- Codex 本地显示的 1、2、3 选项文本。
- 选择每个选项后，Codex 期望的 hook stdout schema。
- 飞书收到的审批消息内容。
- 点击同意/拒绝/输入选项后的 Codex 行为。

验收点：

- 选项 1/2/3 的真实含义被记录到任务 research 或 design。
- 飞书侧选择一次即可完成审批。
- approve / deny / timeout 都不会默认批准。
- Codex 继续或拒绝行为与本地选项一致。

## 阶段 8：飞书审批体验增强实现清单

后续实现时建议按以下顺序：

1. 扩展 Codex hook payload 到 notify message 的完整上下文传递。
2. 为 `PermissionRequest` 构建完整/可展开飞书卡片。
3. 为 `Stop` 构建完整/可展开完成通知。
4. 引入 `CodexPermissionChoice` 内部模型，先不硬编码未经验证的 hook output。
5. 验证 Codex 1、2、3 精确 schema，并补充 response helper。
6. 选择输入框实现路径：
   - MVP：一次性审批网页含 input/radio/select。
   - 高级：飞书卡片内 input + 事件回调。
7. 扩展 approval store，记录 choice、reason、actor、resolved_at、consumed_at。
8. 补充单测：
   - 完整 payload 展示。
   - 长文本/可展开内容。
   - secrets 脱敏。
   - choice 1/2/3 映射。
   - 输入原因。
   - callback validate / replay / timeout。
9. 跑 Linux 隔离验收全流程。

## 阶段 9：清理与污染检查

验收结束：

```bash
for p in "$REAL_HOME/.agent-notify" "$REAL_HOME/.codex" "$REAL_HOME/.claude" "$REAL_HOME/go" "$REAL_HOME/.cache/go-build"; do
  if [ -e "$p" ]; then
    stat "$p"
  else
    echo "missing $p"
  fi
done | tee "$RUN_ROOT/logs/real-home-after.txt"

diff -u "$RUN_ROOT/logs/real-home-before.txt" "$RUN_ROOT/logs/real-home-after.txt" || true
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
- 代码回滚：本任务当前只提交 planning artifacts；后续实现应独立提交，失败时 revert 对应实现提交。

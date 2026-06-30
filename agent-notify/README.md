<div align="center">

# Agent Notify

<p align="center"><b>Stop babysitting your AI coding agent.</b><br/>Get pinged on your phone the moment Claude Code needs you — or finishes.</p>

[![Go Version](https://img.shields.io/badge/Go-%3E%3D1.25-blue.svg)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Release](https://img.shields.io/github/v/release/hellolib/agent-notify.svg)](https://github.com/hellolib/agent-notify/releases)

<p align="center"><b>English</b> | <a href="README.zh-CN.md">简体中文</a></p>

</div>

## Overview

Agent Notify hooks into the lifecycle events of AI coding agents (Claude Code, Codex, etc.) and pushes them to your phone and desktop. Get notified the moment your agent needs permission, is waiting for input, finishes a task, or fails — so you never have to babysit a running agent.

Supported delivery channels: **OS-native system notifications**, **Feishu/Lark**, **WeChat Work (企业微信)**, **DingTalk (钉钉)**, **Bark (iOS)**, and **ntfy**.

## Features

### Supported Channel

| Channel | Description | Setup   |
|:--------|------|---------|
| 🖥️ System Notification | Native notifications on macOS, Linux, and Windows | Default |
| <img src="assist/logo/feishu.png" width="24" align="absmiddle"> Feishu / Lark | One-click QR-code binding; push via Feishu bot messages | QR scan |
| <img src="assist/logo/qiyeweixin.png" width="24" align="absmiddle"> WeChat Work | Push notifications via a WeChat Work group bot webhook | Webhook |
| <img src="assist/logo/dingding.png" width="24" align="absmiddle"> DingTalk | Push notifications via a DingTalk group bot webhook | Webhook |
| <img src="assist/logo/bark.png" width="24" align="absmiddle"> Bark | Push to iOS devices via a Bark webhook URL | Webhook |
| <img src="assist/logo/ntfy.png" width="24" align="absmiddle"> ntfy | Push via ntfy.sh or self-hosted ntfy server; | Topic |
| <img src="assist/logo/slack.png" width="24" align="absmiddle"> Slack | Push via Slack Incoming Webhook | Webhook |
| <img src="assist/logo/discord.png" width="24" align="absmiddle"> Discord | Push via Discord channel webhook | 🚧 Webhook |
| <img src="assist/logo/telegram.png" width="24" align="absmiddle"> Telegram | Push via Telegram Bot API | 🚧 Bot token |

### Supported Events

| Event | Description | Claude Code | Codex |
|------|------|:---:|:---:|
| `permission_required` | Agent needs authorization (e.g. to run a command) | ✅ | ✅ |
| `input_required` | Agent is waiting for user input | ✅ | — |
| `run_completed` | Task finished | ✅ | ✅ |
| `run_failed` | Task failed | ✅ | — |

Notes:

- Claude Code subscribes to all four events via hooks in `~/.claude/settings.json` (`PermissionRequest`, `Notification`, `Stop`, `PostToolUseFailure`).
- Codex subscribes to `PermissionRequest` and `Stop` via `~/.codex/hooks.json`, mapped to `permission_required` and `run_completed` respectively. `input_required` and `run_failed` have no corresponding Codex hook yet, so they are not supported.

### Supported Platforms

| Platform | Architecture | Status |
|:---:|:---:|:---:|
| macOS | amd64 / arm64 | ✅ |
| Linux | amd64 / arm64 | ✅ |
| Windows | amd64 | ✅ |

## Quick Start

```bash
npx agent-notify
```

On first run, the launcher downloads the platform-specific binary matching the current npm package version from GitHub Releases and installs it to:

- macOS / Linux: `~/.agent-notify/agent-notify`
- Windows: `~/.agent-notify/agent-notify.exe`

On every subsequent run it checks the local binary version: it downloads if missing, updates if outdated, and otherwise runs directly. The launcher never persistently modifies `PATH` — it always executes via an absolute path.

> **Note**: Codex integrates through the official hooks system in `~/.codex/hooks.json` and currently subscribes only to `PermissionRequest` and `Stop`. After first install, run `/hooks` inside Codex to complete the trust review.

### Codex Feishu Remote Approval

When configuring Codex with Feishu notifications, you can optionally enable remote approval. When Codex emits `PermissionRequest`, the Feishu card includes three actions: `1 Approve`, `2 Deny`, and `3 New instruction`. Actions `1` / `2` send the decision back to the waiting Codex hook; action `3` opens a one-time approval page where you can enter and submit a new instruction.

The current MVP still uses the temporary URL callback model, so it does not require a long-running server or Feishu event callbacks. Because of that, `3 New instruction` uses a one-time web page instead of a native in-card input field. A future Feishu event-callback service can upgrade this to true in-card input.

This feature is disabled by default. To enable it, provide an approval callback base URL that is reachable from your phone, for example through Tailscale, Cloudflare Tunnel, frp, or the same LAN. If you do not have a reachable callback URL, keep this disabled and use regular notifications only.

The default local listener is `127.0.0.1:39281`. If you use Cloudflare Tunnel, frp, or a reverse proxy, route the public URL to that local address, or override `callback_listen` manually.

Configuration lives in `~/.agent-notify/config.yaml`:

```yaml
interactive:
  codex:
    permission_approval:
      enabled: true
      timeout_seconds: 300
      default_on_timeout: deny
      callback_listen: 127.0.0.1:39281
      callback_base_url: https://your-reachable-host.example.com
```

Safety behavior:

- Each approval request has a one-time link and expiry.
- Timeout or errors never approve by default.
- Approval results can only be consumed once.
- The MVP does not verify the clicker's Feishu open_id; do not forward approval links.
- `Stop` notifications do not wait for Feishu replies and do not block continued desktop use.

## Configuration

> You don't need to edit config files by hand — this section is for reference only.

Agent Notify's own config lives at `~/.agent-notify/config.yaml`. Agent integration config locations:

- Claude Code: `~/.claude/settings.json` (writes hooks → command `agent-notify handle-claude-hook`)
- Codex: `~/.codex/hooks.json` (writes hooks → command `agent-notify handle-codex-hook`; run `/hooks` inside Codex to complete trust)

### WeChat Work Bot Binding Tip

1. **Create a single-person notification group**: start a group chat in WeChat Work (pull in a few colleagues). After it's created, **do not post anything**, then remove the others — the group becomes your personal notification channel.
2. **Add a bot**: "Group Settings" → "Message Push" → "Add" → "Custom Message Push", name it and save.
3. **Get the webhook URL**: copy the generated URL, which looks like `https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=xxx`.
4. **Bind it**: run `npx agent-notify`, enable the WeChat Work channel in the setup wizard, and paste the webhook URL.
> Older WeChat Work versions: "Group Settings" → "Group Bots" → "Add Bot" → "New Bot", name it and save.

### Bark Setup

1. **Copy the Bark URL**: in the Bark app, copy the test URL, e.g. `https://api.day.app/<key>/your-push-content`.
2. **Bind it**: run `npx agent-notify`, go to "Channel Config" → "Init Bark", and paste the Bark URL.
3. **Codex completion notifications**: in `~/.agent-notify/config.yaml`, keep Codex's `run_completed` event and enable `notify.codex.channels.bark`.

The Bark URL is saved as local config; notifications are sent using Bark's POST JSON parameters `title` and `body`.

## Workflow

<p align="center">
  <img src="assist/workflow.png" alt="Workflow diagram" />
</p>

## Screenshots

| |                                                              |
|:---:|:------------------------------------------------------------:|
| <img src="assist/launch-setting.png" alt="Setup" width="75%"> |  <img src="assist/feishu-bind.png" alt="Feishu binding" width="75%">   |
| **Setup** |                           **Feishu Binding**                           |
| <img src="assist/feishu-notify-phone.png" alt="Feishu notification" width="50%"> | <img src="assist/wecom-notify.jpg" alt="WeChat Work notification" width="55%"> |
| **Feishu Notification** |                          **WeChat Work Notification**                          |
| ![System notification](assist/system-notify.png) |                                                              |
| **System Notification** |                                                              |

## Friendship Link

Thanks for the support and feedback from the friends at [LINUX DO](https://linux.do/).

## ❤️ Sponsor

Thanks to **[DDS (呆呆兽)](https://www.ddshub.cc/register?aff=E7N6PDYWW4N5)** for sponsoring this project! DDS is a reliable, high-performance Claude and Codex API relay, offering cost-effective, accelerated Claude / Codex API access in China for both individuals and enterprises. It supports full-strength models including Claude Haiku / Opus / Sonnet, and enterprise customers can enjoy customized groupings and technical support.

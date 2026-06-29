# Windows 桌面客户端 Codex 飞书通知配置

目标：让 Windows 桌面版 Codex 在需要审批或回复结束时，通过飞书提醒你。

## 适用场景

- 你在 Windows 上使用 Codex 桌面客户端。
- 你希望用 `agent-notify` 配置飞书通知。
- 你不想单独使用 Codex 命令行。

## 1. 在 Windows PowerShell 运行配置工具

打开 PowerShell，运行：

```powershell
$env:npm_config_registry="https://registry.npmmirror.com"
npx -y agent-notify@0.11.0
```

如果网络很好，也可以直接运行：

```powershell
npx -y agent-notify@0.11.0
```

## 2. 配置飞书

进入菜单后依次选择：

```text
消息渠道配置
飞书 / Feishu / Lark
```

然后用手机飞书扫码绑定。

## 3. 配置 Codex

回到主菜单后选择：

```text
Agent通知配置
Codex
```

按提示安装 / 启用 Codex hooks。

## 4. 测试通知

回到主菜单后选择：

```text
测试通知
```

如果手机飞书收到测试消息，说明飞书通道已经配置成功。

## 5. 重启 Codex 桌面客户端

关闭并重新打开 Windows 桌面版 Codex。

之后 Codex 触发这些事件时应能通知飞书：

- 需要权限审批
- 本轮回复 / 任务结束

## 常见问题

### PowerShell 里报 socket hang up

一般是 npm 网络问题，优先使用镜像命令：

```powershell
$env:npm_config_registry="https://registry.npmmirror.com"
npx -y agent-notify@0.11.0
```

### 桌面客户端没有通知，但命令行有通知

通常是配置写到了不同环境。

Windows 桌面客户端默认读取：

```text
C:\Users\<你的用户名>\.codex
```

如果你是在 WSL 里运行 `agent-notify`，它默认写到：

```text
/home/<你的用户名>/.codex
```

这两份配置不是同一个。配置 Windows 桌面客户端时，优先在 Windows PowerShell 里运行 `agent-notify`。

### 需要信任 hooks

如果 Codex 提示 hooks 需要信任，在 Codex 里打开 hooks 管理界面，将 `agent-notify` 相关 hooks 设为信任 / 启用。

如果桌面客户端没有提供 hooks 管理入口，可以临时安装 Codex CLI，只用于执行 `/hooks` 信任配置；日常仍然继续使用桌面客户端。

## 最短流程

```text
PowerShell 运行 npx agent-notify
-> 飞书扫码
-> Agent通知配置选择 Codex
-> 测试通知
-> 重启 Codex 桌面客户端
```

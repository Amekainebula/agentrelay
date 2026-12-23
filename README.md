# AgentRelay

<p align="center">
  <img src="assets/icon.png" alt="AgentRelay Logo" width="96" />
</p>

轻量级、配对码风格的**自建中继远程命令与文件传输工具**（Go 编写，单文件、零运行时依赖），专为 AI Agent（MCP）和日常跨网络远程操作设计。

无需在目标机配置 OpenSSH、公网 IP 或内网穿透；在自己的服务器上部署一个轻量 `relay-server`（常驻内存约 1 MB），两台电脑打开 `AgentRelay.exe` 填入**中继地址**、**识别码**和**验证码**即可开始协作。

---

## 核心特性

- **单文件统一应用 (`AgentRelay.exe`)**：内嵌图标、**原生独立 WebView2 桌面窗口**（纯 Go 零 CGO、无需外部 DLL、独立任务栏图标与标题栏、不打开浏览器）、命令行 CLI 与 stdio **MCP Server**。
- **开箱可配、无硬编码地址**：首次打开界面直接填写你自己的中继服务器地址（保存在 `%APPDATA%\AgentRelay\settings.json`），远程控制页也可按次切换不同中继服务器。
- **命令执行**：支持 `pwsh` / `powershell` / `cmd` / `bash` / `sh`，UTF-8 输出、超时控制、取消任务与进程树清理。
- **文件读写与传输**：浏览目录、查看/编辑文本、原子写入/追加、创建目录、删除、分块上传下载（256 KiB 分块 + SHA-256 校验）。
- **安全机制**：
  - 9 位识别码 + 8 位随机验证码（排除易混淆字符 `0O1Il`）
  - 挑战-响应认证：`HMAC-SHA256(SHA256(id:code), nonce)`，中继服务端**不存储、不传输明文验证码**
  - 防爆破：单设备连续输错 5 次锁定 60 秒 + 单 IP 每分钟限流 15 次
  - 可选私有中继密钥（`-server-key`）、目录沙盒（`-root`）、只读模式（`-readonly`）、首次连入本机弹窗确认（允许/拒绝）
  - 本机回环 UI API 受每次启动随机生成的 Token 保护
- **AI Agent 接入 (MCP Server)**：内置标准 JSON-RPC 2.0 stdio MCP Server，提供 12 个工具（`remote_connect`、`remote_exec`、`remote_list_dir`、`remote_read_file`、`remote_write_file`、`remote_upload_file`、`remote_download_file` 等）。

---

## 快速构建

环境要求：Go 1.22+（无 CGO 依赖）。

```powershell
# 1. 编译 Linux 中继服务端（部署到你的 VPS / 云服务器）
$env:GOOS = "linux"; $env:GOARCH = "amd64"
go build -trimpath -ldflags="-s -w" -o dist/relay-server-linux-amd64 ./cmd/relay-server

# 2. 编译 Windows 单文件桌面应用（通用版，首次打开在界面中填写你的中继地址）
$env:GOOS = "windows"; $env:GOARCH = "amd64"
go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist/AgentRelay.exe ./cmd/agentrelay
```

> **可选：编译时预置自己的中继地址**
> 如果你想分发给自己的多台电脑直接双击上线，可以通过 `-ldflags` 注入默认地址（不会修改源码）：
> ```powershell
> go build -trimpath -ldflags="-s -w -H=windowsgui -X agentrelay/internal/gui.DefaultServerURL=wss://relay.example.com:9443 -X agentrelay/internal/gui.DefaultInsecureTLS=false" -o dist/AgentRelay.exe ./cmd/agentrelay
> ```
> 若使用自签证书，可将 `DefaultInsecureTLS` 设为 `true`（更推荐绑定域名并使用 Caddy/Let's Encrypt 正式证书）。

---

## 1. 部署中继服务端 (`relay-server`)

### 方式 A：使用 Caddy + 域名自动 HTTPS/WSS（推荐）

1. 将域名（如 `relay.example.com`）解析到你的服务器公网 IP，防火墙放行 `80` / `443`。
2. 在服务器上运行 `relay-server`（仅监听本机回环）：
   ```bash
   ./relay-server -addr 127.0.0.1:8080
   ```
3. 参考 [deploy/Caddyfile.example](deploy/Caddyfile.example) 反向代理到 `127.0.0.1:8080`。
4. 客户端中继地址填：`wss://relay.example.com`（**无需**勾选“信任自签 TLS 证书”）。

### 方式 B：无域名、直接用 IP + 自签 TLS（快速自用）

1. 在云服务器防火墙放行一个自定义 TCP 端口（例如 `9443`）。
2. 上传 `dist/relay-server-linux-amd64` 和 [deploy/install-on-aws.sh](deploy/install-on-aws.sh) 到服务器，执行：
   ```bash
   PUBLIC_IP=<你的服务器公网IP> LISTEN_ADDR=:9443 bash install-on-aws.sh /tmp/relay-server-linux-amd64
   ```
   如需加一层私有中继密码，可同时传入：
   ```bash
   PUBLIC_IP=<你的服务器公网IP> AGENTRELAY_SERVER_KEY="你的长随机密钥" bash install-on-aws.sh /tmp/relay-server-linux-amd64
   ```
3. 检查健康状态：
   ```bash
   curl -sk https://<你的服务器公网IP>:9443/healthz
   ```
4. 客户端中继地址填：`wss://<你的服务器公网IP>:9443`，并勾选“信任自签 TLS 证书”。

---

## 2. 使用图形界面 (`AgentRelay.exe`)

1. 双击 `AgentRelay.exe`，打开独立应用窗口。
2. 首次使用在 **本机被控 → 安全与连接设置** 中填入你的中继服务器地址（例如 `wss://relay.example.com`），点击 **保存并应用**。
3. 本机上线后会显示 **9 位识别码** + **8 位临时验证码**。
4. 在另一台电脑切换到 **远程控制** 标签页，输入识别码与验证码点击 **连接**，即可使用：
   - **命令终端**：远程执行命令、指定 Shell / 工作目录 / 超时
   - **文件管理与传输**：浏览目录、查看/编辑文本、拖拽上传、下载、新建文件夹与删除
   - **MCP 接入配置**：一键复制 JSON 配置

> 如果目标机需要在连接前人工确认，开启“连接需本机确认”，连入时界面顶部会弹出 **允许 / 拒绝** 提示条。

---

## 3. 作为 MCP Server 接入 AI Agent

在你的 MCP 客户端配置中加入（也可直接在软件的 **远程控制 → MCP 接入配置** 一键复制）：

```json
{
  "mcpServers": {
    "agentrelay": {
      "command": "C:\\path\\to\\AgentRelay.exe",
      "args": ["mcp", "--server", "wss://relay.example.com"]
    }
  }
}
```

如果中继使用自签证书，在 `args` 中追加 `"--insecure"`；如果设置了私有密钥，追加 `"--server-key", "你的密钥"`。

---

## 4. 命令行 CLI 用法

同一个 `AgentRelay.exe` 也支持无界面 CLI 调用：

```powershell
# 配对并保存配置到 ~/.agentrelay/config.json
.\AgentRelay.exe login --server wss://relay.example.com --id "482 917 305" --code K7M9-P4X2

# 执行命令 & 文件操作
.\AgentRelay.exe info
.\AgentRelay.exe exec "whoami"
.\AgentRelay.exe ls "C:\Users"
.\AgentRelay.exe cat "C:\temp\notes.txt"
.\AgentRelay.exe write "C:\temp\hi.txt" --content "hello"
.\AgentRelay.exe push .\local.zip "C:\temp\local.zip"
.\AgentRelay.exe pull "C:\temp\local.zip" .\downloaded.zip

# 无界面被控端（适合 Linux / 树莓派 / 已 root 安卓手机）
.\AgentRelay.exe agent -server wss://relay.example.com -root C:\workspace -readonly
```

### Android（已 root / Termux，ARM64）

```bash
# 下载 Release 中的 agentrelay-agent-linux-arm64 放到手机（如 /data/local/tmp 或 Termux）
chmod +x agentrelay-agent-linux-arm64
./agentrelay-agent-linux-arm64 -server wss://relay.example.com:9443
```
> 若中继使用自签证书，追加 `-insecure`；在无 Termux 环境的原生 Android root shell 中，程序会自动回退使用 `/system/bin/sh`。

---

## 预编译安装包

前往本仓库的 **Releases** 页面下载：
- `AgentRelay-windows-amd64.exe`：Windows 统一单文件应用（图形界面 + CLI + MCP Server，通用版，首次打开填写你的中继地址）
- `agentrelay-agent-linux-arm64`：Linux / Android ARM64 无界面被控端
- `agentrelay-agent-linux-amd64`：Linux x86_64 无界面被控端
- `relay-server-linux-amd64` / `relay-server-linux-arm64`：中继服务端
- `SHA256SUMS.txt`：各文件 SHA-256 校验值

---

## 安全提示

- 切勿将你的私钥、`.pem` 文件、`settings.json` 或私有 `-server-key` 提交到公开仓库。
- 面向公网部署时，强烈建议使用域名 + 正式 TLS 证书（Caddy/Nginx），并开启 `-server-key` 私有中继密钥。
- 让 AI Agent 控制本机时，建议按需开启 **目录沙盒限制**、**只读模式** 或 **连接需本机确认**。

---

## 开源协议

[MIT + NO CLAUDE License (MITNC-1.0)](LICENSE)（`SPDX-License-Identifier: LicenseRef-MITNC-1.0`）—— 基于 MIT 条款，额外排除了 Anthropic / Claude 相关主体与用途（属于 source-available 自定义许可，非 OSI 标准开源协议）。

<div align="center">
  <img src="assets/icon.png" alt="AgentRelay Logo" width="96" />
  <h1>AgentRelay</h1>
  <p>轻量级、配对码风格的<b>自建中继远程命令与文件传输工具</b> · 专为 AI Agent (MCP) 设计</p>
  <p>
    <a href="https://github.com/Amekainebula/agentrelay/releases/latest"><img src="https://img.shields.io/github/v/release/Amekainebula/agentrelay?style=flat-square&color=1559ed&label=Release" alt="Release" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/github/license/Amekainebula/agentrelay?style=flat-square&color=12b54b&label=License" alt="License" /></a>
    <img src="https://img.shields.io/badge/Go-1.26.4-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.26.4" />
    <img src="https://img.shields.io/badge/Platform-Windows%20%7C%20Linux%20%7C%20Android-172033?style=flat-square" alt="Platform" />
  </p>
  <p>
    <a href="README.md"><img src="https://img.shields.io/badge/%E7%AE%80%E4%BD%93%E4%B8%AD%E6%96%87-1559ed?style=for-the-badge" alt="简体中文" /></a>
    &nbsp;
    <a href="README_EN.md"><img src="https://img.shields.io/badge/English-334155?style=for-the-badge" alt="English" /></a>
  </p>
</div>

Go 编写、单文件、零运行时依赖。无需在目标机配置 OpenSSH、公网 IP 或内网穿透；在自己的服务器上部署一个轻量 `relay-server`（常驻内存约 1 MB），两台电脑打开 `AgentRelay.exe` 填入**中继地址**、**识别码**和**验证码**即可开始协作。

---

## 核心特性

- **单文件统一应用 (`AgentRelay.exe`)**：内嵌全新星芒中继图标、**原生独立 WebView2 桌面窗口**（纯 Go 零 CGO、无需外部 DLL、独立任务栏/托盘图标与标题栏、支持浅色/深色/跟随系统主题）、命令行 CLI 与 stdio **MCP Server**。
- **中继地址可配置与最近连接**：首次打开填写中继服务器地址（保存在 `%APPDATA%\AgentRelay\settings.json`），连接页可按次切换中继；本机仅保存最近连接设备名与识别码，**绝不保存验证码**，随时可一键清除。
- **命令执行**：独立终端页面，支持 `pwsh` / `powershell` / `cmd` / `bash` / `sh`，UTF-8 输出、超时控制、取消任务与进程树清理，并支持折叠输出与查看 AI MCP 事件摘要。
- **文件管理与传输**：默认全宽远程目录（支持面包屑导航、`Ctrl+L` 路径直达、排序与搜索），按需展开本机文件对比栏；支持查看/编辑文本、拖拽上传、点「下载」进入勾选批量下载、行内快捷下载、暂停/继续传输、1–16 路并发与 SHA-256 校验，右键删除默认移入 Windows 回收站。
- **安全机制**：
  - 9 位识别码 + 8 位随机验证码（排除易混淆字符 `0O1Il`）
  - 挑战-响应认证：`HMAC-SHA256(SHA256(id:code), nonce)`，中继服务端**不存储、不传输明文验证码**
  - 防爆破：单设备连续输错 5 次锁定 60 秒 + 单 IP 每分钟限流 15 次
  - 可选私有中继密钥（`-server-key`）、文件管理根目录（`-root`，同时禁止执行命令）、只读模式（`-readonly`）、首次连入本机弹窗确认（允许/拒绝）
  - 本机回环 UI API 受每次启动随机生成的 Token 保护
- **AI Agent 接入 (MCP Server)**：内置标准 JSON-RPC 2.0 stdio MCP Server，提供 18 个工具（`remote_connect`、`remote_exec`、`remote_list_dir`、`remote_read_file`、`remote_write_file`、`remote_upload_file`、`remote_download_file`，以及桌面操控工具 `remote_screens`、`remote_screenshot`、`remote_mouse`、`remote_keyboard`、`remote_desktop_batch`、`remote_ui_tree` 等）。

---

## 自启动和手机远控

Windows 在设置中分别配置登录自启、静默启动、最小化到托盘、打开程序时启动被控。登录自启使用当前用户的启动项，注册时记录当前 EXE 的路径，移动程序后请关掉再重新开启此项。静默启动后可点托盘图标或重新打开程序。关闭按钮行为单独设置。暂停被控会取消下次自动启动被控。

Android 在「设置 → 连接与安全设置」里可选开机解锁后启动被控，或打开应用时启动被控，然后点「保存并应用」。后台服务保留系统通知。厂商系统可能需要单独允许自启动和后台运行。手动停止服务不会清除已保存的选项。

两端均默认关闭新增的自启选项。启用前请核对权限、连接确认以及手机 Root 模式。自动启动不会自动批准配对。

手机远控中点悬浮球 → 键盘，先在本机编辑，点「发送」提交文本。「退格」和「回车」直接作用于远端。若横屏输入法占用过多空间，手机会临时转为竖屏，点「收起」恢复远控方向。双指捏合以手指中点缩放。

## 白名单与临时授权

- 旧白名单默认为普通设备，保留原有授权并受主机设置限制。一键信任默认仅允许文件只读，每次连接需本机确认。
- 普通设备只能访问主机目录与设备目录的交集。目录不可用时会禁用文件访问，修正后重新连接。临时提权也遵守主机上限，断开或修改设备权限后失效。
- “完全信赖”允许不限目录读写、执行系统命令和平台支持的桌面操作，可覆盖主机的只读、目录和功能限制。操作系统权限和应用保护路径仍然适用。免确认直连需另行勾选。完全信赖绑定码只能交给目标设备。
- 命令和交互式桌面均能通过操作系统修改文件。独立的文件读写选项仅约束文件管理接口。
- 请同步升级中继与客户端，旧中继无法显示完整授权范围，也不支持需要本机确认的绑定。

## 快速构建

环境要求：Go 1.26.4（无 CGO 依赖）。

```powershell
# 1. 编译 Linux 中继服务端（部署到你的 VPS / 云服务器）
$env:GOOS = "linux"; $env:GOARCH = "amd64"
go build -trimpath -ldflags="-s -w" -o dist/relay-server-linux-amd64 ./cmd/relay-server

# 2. 编译 Windows 单文件桌面应用
$env:GOOS = "windows"; $env:GOARCH = "amd64"
go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist/AgentRelay.exe ./cmd/agentrelay
```

> **可选：编译时预置默认中继地址**
> 可通过 `-ldflags` 注入默认地址：
> ```powershell
> go build -trimpath -ldflags="-s -w -H=windowsgui -X agentrelay/internal/gui.DefaultServerURL=wss://relay.example.com:9443" -o dist/AgentRelay.exe ./cmd/agentrelay
> ```
> 自签证书请在客户端填写管理员核对过的 SHA-256 证书指纹。旧的 `DefaultInsecureTLS`、`--insecure` 和 `insecure_tls` 不能再关闭校验。

---

## 1. 部署中继服务端 (`relay-server`)

### 方式 A：使用 Caddy + 域名自动 HTTPS/WSS（推荐）

1. 将域名（如 `relay.example.com`）解析到你的服务器公网 IP，防火墙放行 `80` / `443`。
2. 在服务器上运行 `relay-server`（仅监听本机回环）：
   ```bash
   ./relay-server -addr 127.0.0.1:8080
   ```
3. 参考 [deploy/Caddyfile.example](deploy/Caddyfile.example) 反向代理到 `127.0.0.1:8080`。
4. 客户端中继地址填：`wss://relay.example.com`（证书指纹留空）。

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
3. 脚本会用 OpenSSL 生成并保留 `/opt/agentrelay/relay.crt` 与 `relay.key`，并打印证书指纹和到期日。可在可信服务器终端重新查看：
   ```bash
   sudo openssl x509 -in /opt/agentrelay/relay.crt -noout -sha256 -fingerprint -enddate
   ```
4. 两端填 `wss://<你的服务器公网IP>:9443` 和核对过的证书指纹。证书更新后需重新核对。直接使用 `-self-signed-ip` 启动的旧服务每次重启都会换证，建议改用固定的 `-tls-cert`、`-tls-key`。更换中继时需为新地址单独配置密钥及指纹。


---

## 2. 使用图形界面 (`AgentRelay.exe`)

1. 双击 `AgentRelay.exe`，打开独立应用窗口。
2. 在首屏填写中继地址。可选填证书指纹和中继密钥。**测试连接**检查中继可达性和证书，密钥在实际连接时验证。
3. 默认选择**仅控制其他设备**。临时协助会启动被控并要求本机确认。无人值守会在以后打开应用时启动被控，持有配对码的主控无需本机确认。三种角色默认均未开启命令执行。暂停会取消自动启动。被控就绪后才显示 9 位识别码，验证码默认遮挡，可按需点击眼睛图标查看。
4. 在另一台电脑的**首页**填入目标识别码与验证码（支持一键粘贴整段配对信息）并点击**连接设备**，即可通过左侧导航使用：
   - **设备**：查看本机连接记录、传输历史与实时日志
   - **远程桌面**：实时查看与操控目标机桌面（支持多屏切换、流畅/均衡/高清画质、适应窗口与 1:1 缩放、全屏、仅查看/控制切换、拖拽滚轮、全键盘/中文输入法与常用快捷键栏）
   - **文件**：浏览远程目录、按需展开本机文件栏、查看/编辑文本、拖拽上传、点击「下载」勾选批量下载文件或文件夹、新建文件夹与右键删除
   - **终端**：在目标允许执行命令时，远程执行命令并指定 Shell / 工作目录 / 超时
   - **传输**：管理上传/下载队列、调整传输并发路数（1–16 路）、暂停/继续与断点续传
   - **AI 接管**：一键复制 MCP JSON 配置、CLI 命令、带短期授权的接管指令，以及一键安装内置 `SKILL.md`
   - **设置**：切换浅色 / 深色 / 跟随系统外观，配置默认下载目录、代理、被控安全选项与关闭窗口行为

> 编辑器仅允许保存完整加载的文本。超过 1 MiB 或旧版被控端未返回文件版本时，请下载完整文件。远端内容已改变时请重新打开。

---

## 3. 作为 MCP Server 接入 AI Agent

在你的 MCP 客户端配置中加入（也可直接在软件的 **AI 接管** 页面一键复制）：

```json
{
  "mcpServers": {
    "agentrelay": {
      "command": "C:\\path\\to\\AgentRelay.exe",
      "args": ["mcp", "--desktop-profile", "--server", "wss://relay.example.com"]
    }
  }
}
```

`--desktop-profile` 仅供统一版 `AgentRelay.exe` 使用。先在本机保存匹配该中继的密钥和证书指纹。导出的 JSON、PowerShell 命令和提示词共用参数，均不包含密钥。修改配置后重新启动 MCP 客户端。该模式不会自动登录 CLI 上次配对的设备。

在桌面控制端填好目标信息，点击**复制接管指令**。请保持桌面窗口开启，仅将指令发给可信的本机 MCP 客户端。授权绑定中继，10 分钟有效，仅能为一次配对生成验证响应。重新生成或撤销会使未使用的授权失效。已配对会话需要另行断开。若目标要求本机确认，接管仍需确认。

### 记录与传输

- Windows 桌面设置与 CLI 登录配置用当前用户的 DPAPI 保护凭据，Android 使用 Keystore。旧明文设置在成功迁移后改写。非 Windows Go 客户端保存秘密需要可用的系统密钥环与 `secret-tool`。手工编写的 `agent.json`、旧备份、终端命令行和外部 AI 客户端历史不在迁移范围内。
- MCP 默认只记录事件摘要，终端输入历史仅在当前页面保留。**清空视图**不删除磁盘文件。**删除本地历史及副本**同时删除 MCP 历史和 `.old`，保留被控端独立审计日志。
- 上传、下载完成前校验大小和 SHA-256。传输按连续进展计时，2 分钟无进展会中止，调用方的主动取消或更短期限仍有效。速度和剩余时间为估算值。
- 桌面队列中断后，在 30 分钟内重新连接同一中继和设备并点击**重试 / 续传**。MCP 在原进程内重复同一对路径即可。两端应使用支持续传的版本，不能跨进程恢复。源文件变化会停止续传，旧版对端可能需要从头传输。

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
.\AgentRelay.exe write --content "hello" "C:\temp\hi.txt"
.\AgentRelay.exe push .\local.zip "C:\temp\local.zip"
.\AgentRelay.exe pull "C:\temp\local.zip" .\downloaded.zip

# 桌面画面与键鼠操控（需目标端开启 -allow-desktop 或设置页「桌面画面与键鼠操控」）
.\AgentRelay.exe screens
.\AgentRelay.exe screenshot --out screen.jpg
.\AgentRelay.exe mouse -op click -x 640 -y 360 -space image -ref-w 1280 -ref-h 720
.\AgentRelay.exe key -op press -key "ctrl+s"

# 安装或输出内置 AI Skill（默认写入 ~/.agents/skills/agentrelay/SKILL.md）
.\AgentRelay.exe skill install
.\AgentRelay.exe skill print

# 无界面被控端（适合 Linux / 树莓派 / 已 root 安卓手机）
.\AgentRelay.exe agent -server wss://relay.example.com -root C:\workspace -readonly
```

`write` 选项放在路径前，使用 `--content` 或 `--stdin`，显式清空使用 `--content=`。命令行被控端默认仅文件管理且连接需要本机确认。执行命令须显式开启 `-allow-exec`，无人值守须显式开启 `-unattended`。独立 agent 的配置项分别为 `allow_exec` 和 `unattended`。原有禁止选项优先，配置文件存在但读取或解析失败时停止启动。客户端从环境变量读取 `AGENTRELAY_SERVER_KEY` 时必须用 `AGENTRELAY_SERVER` 指定对应地址。

### Android（ARM64）

- **桌面应用模式（推荐）**：直接下载 Release 中的 `AgentRelay-android-arm64.apk` 安装，提供底部导航界面、浅色/深色主题、默认遮挡验证码、底部弹窗连接确认、默认 `/sdcard/Download/` 文件传输目录、已传输记录、可选 Root 模式，以及**「远控」页控制其他设备屏幕（触控板/直触切换、双指缩放、横屏全屏、输入法与快捷键）和远程文件浏览/下载/上传**。
- **命令行模式（Termux / `/data/local/tmp`）**：
```bash
chmod +x agentrelay-agent-linux-arm64
./agentrelay-agent-linux-arm64 -server wss://relay.example.com:9443
```
> 若中继使用自签证书，追加 `-tls-pin <证书 SHA-256 指纹>`；在无 Termux 环境的原生 Android root shell 中，程序会自动回退使用 `/system/bin/sh`。

---

## 预编译安装包

前往本仓库的 **Releases** 页面下载：
- `AgentRelay-windows-amd64.exe`：Windows 统一单文件应用（原生 WebView2 窗口 + CLI + MCP Server）
- `AgentRelay-android-arm64.apk`：Android ARM64 客户端（带图标、界面、文件传输记录与可选 Root 模式）
- `agentrelay-agent-linux-arm64`：Linux / Android ARM64 无界面被控端
- `agentrelay-agent-linux-amd64`：Linux x86_64 无界面被控端
- `relay-server-linux-amd64` / `relay-server-linux-arm64`：中继服务端
- `SHA256SUMS.txt`：各文件 SHA-256 校验值

---

## 开源协议

[MIT License](LICENSE)

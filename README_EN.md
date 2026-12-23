<div align="center">
  <img src="assets/icon.png" alt="AgentRelay Logo" width="96" />
  <h1>AgentRelay</h1>
  <p>Lightweight, pairing-code <b>self-hosted relay tool for remote commands &amp; file transfer</b> · Built for AI Agents (MCP)</p>
  <p>
    <a href="https://github.com/Amekainebula/agentrelay/releases/latest"><img src="https://img.shields.io/github/v/release/Amekainebula/agentrelay?style=flat-square&color=0ea5e9&label=Release" alt="Release" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/github/license/Amekainebula/agentrelay?style=flat-square&color=10b981&label=License" alt="License" /></a>
    <img src="https://img.shields.io/badge/Go-1.22+-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.22+" />
    <img src="https://img.shields.io/badge/Platform-Windows%20%7C%20Linux%20%7C%20Android-334155?style=flat-square" alt="Platform" />
  </p>
  <p>
    <a href="README.md"><img src="https://img.shields.io/badge/%E7%AE%80%E4%BD%93%E4%B8%AD%E6%96%87-334155?style=for-the-badge" alt="简体中文" /></a>
    &nbsp;
    <a href="README_EN.md"><img src="https://img.shields.io/badge/English-0ea5e9?style=for-the-badge" alt="English" /></a>
  </p>
</div>

Written in pure Go as a single binary with zero runtime dependencies. No OpenSSH setup, public IP on the target, or port forwarding required. Deploy a tiny `relay-server` (~1 MB idle RAM) on your own server, open `AgentRelay.exe` on both machines, enter the **relay URL**, **device ID**, and **access code**, and start working.

---

## Features

- **Single-file unified app (`AgentRelay.exe`)**: Bundles the app icon, a **native standalone WebView2 desktop window** (pure Go, zero CGO, no external DLLs, no browser window), CLI client, and stdio **MCP Server**.
- **Configurable relay URL**: Set your relay server on first launch (stored in `%APPDATA%\AgentRelay\settings.json`), or switch relays per session from the Remote Control tab. The relay URL under the pairing ID is masked with asterisks by default with an eye toggle to reveal it.
- **Command execution**: Supports `pwsh`, `powershell`, `cmd`, `bash`, and `sh` with UTF-8 output, timeouts, cancellation, and process-tree cleanup. The terminal panel and individual command outputs are collapsible, and live AI MCP command executions appear in the same view.
- **File management & transfer**:
  - Browse directories, view/edit text files, atomic write/append, mkdir, and delete.
  - Separate upload queue, remote file browser, and download queue with progress bars, real-time speed, cancellation, configurable concurrency (1–16 streams, default 1), and confirmation prompts for folders or large batches (≥ 50 MB or > 20 files).
  - Chunked transfers (`512 KiB` chunks with `256 KiB` fallback for older agents) verified with SHA-256.
  - Custom right-click delete menu; Windows deletes go to the Recycle Bin by default, with guards against filesystem roots, sandbox root, and non-empty directories without recursive confirmation.
  - Optional egress settings (`default` / `direct` / `http` / `https` / `socks5` proxy and local bind address).
- **Security**:
  - 9-digit device ID + 8-character random access code (excludes ambiguous `0O1Il`).
  - Challenge-response auth: `HMAC-SHA256(SHA256(id:code), nonce)` — the relay server **never stores or forwards plaintext access codes**.
  - Brute-force protection: 60s lockout after 5 consecutive failures per device + 15 attempts/min per IP.
  - Optional private relay key (`-server-key`), directory sandbox (`-root`), read-only mode (`-readonly`), local approve/reject prompt on incoming connections, and persistent audit logging (`%APPDATA%\AgentRelay\audit.log`).
  - Local loopback UI API protected by a random per-launch token.
- **AI Agent integration (MCP Server)**: Built-in JSON-RPC 2.0 stdio MCP server exposing 12 tools (`remote_connect`, `remote_disconnect`, `remote_status`, `remote_exec`, `remote_list_dir`, `remote_stat`, `remote_read_file`, `remote_write_file`, `remote_mkdir`, `remote_delete`, `remote_upload_file`, `remote_download_file`), with one-click setup and handoff prompt copy cards in the GUI.

---

## Build from Source

Requires Go 1.22+ (no CGO needed).

```powershell
# 1. Build Linux relay server (deploy to your VPS / cloud server)
$env:GOOS = "linux"; $env:GOARCH = "amd64"
go build -trimpath -ldflags="-s -w" -o dist/relay-server-linux-amd64 ./cmd/relay-server

# 2. Build Windows single-file desktop app
$env:GOOS = "windows"; $env:GOARCH = "amd64"
go build -trimpath -ldflags="-s -w -H=windowsgui" -o dist/AgentRelay.exe ./cmd/agentrelay
```

> **Optional: pre-configure a default relay URL at build time**
> ```powershell
> go build -trimpath -ldflags="-s -w -H=windowsgui -X agentrelay/internal/gui.DefaultServerURL=wss://relay.example.com:9443 -X agentrelay/internal/gui.DefaultInsecureTLS=false" -o dist/AgentRelay.exe ./cmd/agentrelay
> ```
> Set `DefaultInsecureTLS=true` if your relay uses a self-signed certificate.

---

## 1. Deploy the Relay Server (`relay-server`)

### Option A: Caddy + domain with automatic HTTPS/WSS (recommended)

1. Point a domain (e.g. `relay.example.com`) to your server's public IP and allow ports `80` / `443`.
2. Run `relay-server` on loopback:
   ```bash
   ./relay-server -addr 127.0.0.1:8080
   ```
3. Reverse-proxy it using [deploy/Caddyfile.example](deploy/Caddyfile.example).
4. Set client relay URL to `wss://relay.example.com` (no need to enable self-signed TLS trust).

### Option B: Direct IP + self-signed TLS

1. Open a custom TCP port (e.g. `9443`) in your server firewall.
2. Upload `relay-server-linux-amd64` and [deploy/install-on-aws.sh](deploy/install-on-aws.sh), then run:
   ```bash
   PUBLIC_IP=<your-server-ip> LISTEN_ADDR=:9443 bash install-on-aws.sh /tmp/relay-server-linux-amd64
   ```
   To require a shared private relay key, add:
   ```bash
   PUBLIC_IP=<your-server-ip> AGENTRELAY_SERVER_KEY="your-long-random-key" bash install-on-aws.sh /tmp/relay-server-linux-amd64
   ```
3. Verify health:
   ```bash
   curl -sk https://<your-server-ip>:9443/healthz
   ```
4. Set client relay URL to `wss://<your-server-ip>:9443` and enable "Trust self-signed TLS certificates".

---

## 2. Desktop GUI (`AgentRelay.exe`)

1. Run `AgentRelay.exe` to open the standalone window.
2. Configure your relay server URL in **Host (被控) → Settings** (or via the top-right gear icon) and save.
3. Once online, the host displays a **9-digit device ID** and an **8-character temporary access code**.
4. On the controller machine, switch to **Remote Control (远程控制)**, enter the ID and access code (paste buttons support pasting the whole pairing snippet), and click **Connect**:
   - **Terminal**: Run commands with custom shell, working directory, timeout, collapsible output, and live AI MCP logs.
   - **Files & Transfers**: Browse remote folders, edit text files, drag-and-drop uploads, queued downloads, and Recycle Bin deletion via right-click menu.
   - **AI Handoff (MCP)**: Copy MCP config JSON, CLI command, or ready-to-send takeover prompts.

---

## 3. MCP Server Integration

Add AgentRelay to your MCP client configuration (or copy it directly from **Remote Control → AI Handoff (MCP)**):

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

Append `"--insecure"` for self-signed TLS, or `"--server-key", "your-key"` if the relay requires a private key.

---

## 4. CLI Usage

The same `AgentRelay.exe` binary also provides a headless CLI:

```powershell
# Pair and save credentials to ~/.agentrelay/config.json
.\AgentRelay.exe login --server wss://relay.example.com --id "482 917 305" --code K7M9-P4X2

# Execute commands & manage files
.\AgentRelay.exe info
.\AgentRelay.exe exec "whoami"
.\AgentRelay.exe ls "C:\Users"
.\AgentRelay.exe cat "C:\temp\notes.txt"
.\AgentRelay.exe write "C:\temp\hi.txt" --content "hello"
.\AgentRelay.exe push .\local.zip "C:\temp\local.zip"
.\AgentRelay.exe pull "C:\temp\local.zip" .\downloaded.zip

# Headless host agent (Linux / Raspberry Pi / rooted Android)
.\AgentRelay.exe agent -server wss://relay.example.com -root C:\workspace -readonly
```

### Android (ARM64)

- **App (recommended)**: Install `AgentRelay-android-arm64.apk` from Releases for the GUI, foreground service, customizable transfer directory (default `/sdcard/Download/`), deleted-file status tracking, and optional Root mode.
- **CLI (Termux / `/data/local/tmp`)**:
  ```bash
  chmod +x agentrelay-agent-linux-arm64
  ./agentrelay-agent-linux-arm64 -server wss://relay.example.com:9443
  ```
  Append `-insecure` for self-signed TLS. In a bare Android root shell without Termux, the agent falls back to `/system/bin/sh`.

---

## Prebuilt Releases

Download binaries from the [Releases](../../releases) page:

- `AgentRelay-windows-amd64.exe` — Windows single-file app (WebView2 GUI + CLI + MCP Server)
- `AgentRelay-android-arm64.apk` — Android ARM64 app
- `agentrelay-agent-linux-arm64` / `agentrelay-agent-linux-amd64` — Linux headless host agent
- `relay-server-linux-amd64` / `relay-server-linux-arm64` — Relay server
- `SHA256SUMS.txt` — SHA-256 checksums

---

## License

[MIT License](LICENSE)

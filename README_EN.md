<div align="center">
  <img src="assets/icon.png" alt="AgentRelay Logo" width="96" />
  <h1>AgentRelay</h1>
  <p>Lightweight, pairing-code <b>self-hosted relay tool for remote commands &amp; file transfer</b> · Built for AI Agents (MCP)</p>
  <p>
    <a href="https://github.com/Amekainebula/agentrelay/releases/latest"><img src="https://img.shields.io/github/v/release/Amekainebula/agentrelay?style=flat-square&color=1559ed&label=Release" alt="Release" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/github/license/Amekainebula/agentrelay?style=flat-square&color=12b54b&label=License" alt="License" /></a>
    <img src="https://img.shields.io/badge/Go-1.26.4-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.26.4" />
    <img src="https://img.shields.io/badge/Platform-Windows%20%7C%20Linux%20%7C%20Android-172033?style=flat-square" alt="Platform" />
  </p>
  <p>
    <a href="README.md"><img src="https://img.shields.io/badge/%E7%AE%80%E4%BD%93%E4%B8%AD%E6%96%87-334155?style=for-the-badge" alt="简体中文" /></a>
    &nbsp;
    <a href="README_EN.md"><img src="https://img.shields.io/badge/English-1559ed?style=for-the-badge" alt="English" /></a>
  </p>
</div>

Written in pure Go as a single binary with zero runtime dependencies. No OpenSSH setup, public IP on the target, or port forwarding required. Deploy a tiny `relay-server` (~1 MB idle RAM) on your own server, open `AgentRelay.exe` on both machines, enter the **relay URL**, **device ID**, and **access code**, and start working.

---

## Features

- **Single-file unified app (`AgentRelay.exe`)**: Bundles the new Agent relay icon, a **native standalone WebView2 desktop window** (pure Go, zero CGO, no external DLLs, light/dark/system themes, custom tray & window chrome), CLI client, and stdio **MCP Server**.
- **Configurable relay URL & recent devices**: Set your relay server on first launch (stored in `%APPDATA%\AgentRelay\settings.json`), or switch relays per session. Recent history stores device names and IDs locally — **never pairing codes** — and can be cleared anytime.
- **Command execution**: Dedicated Terminal page supporting `pwsh`, `powershell`, `cmd`, `bash`, and `sh` with UTF-8 output, timeouts, cancellation, process-tree cleanup, collapsible output, and live AI MCP event summaries.
- **File management & transfer**:
  - Full-width remote browser with breadcrumb navigation, `Ctrl+L` path editing, sorting, search, and a toggleable local file pane.
  - On-demand multi-select batch download (click **Download** to reveal checkboxes for files & folders), hover quick-download, inline text viewer/editor, atomic write/append, mkdir, and drag-and-drop uploads.
  - Dedicated Transfers page with upload/download queues, pause/resume controls, real-time speed, configurable concurrency (1–16 streams, default 1), and confirmation prompts for folders or large batches (≥ 50 MB or > 20 files).
  - Chunked binary transfers (`512 KiB` chunks with `256 KiB` fallback for older agents) verified with SHA-256.
  - Custom right-click delete menu; Windows deletes go to the Recycle Bin by default, with guards against filesystem roots, sandbox root, and non-empty directories without recursive confirmation.
  - Optional egress settings (`default` / `direct` / `http` / `https` / `socks5` proxy, Windows system proxy detection, and local bind address).
- **Security**:
  - 9-digit device ID + 8-character random access code (excludes ambiguous `0O1Il`).
  - Challenge-response auth: `HMAC-SHA256(SHA256(id:code), nonce)` — the relay server **never stores or forwards plaintext access codes**.
  - Brute-force protection: 60s lockout after 5 consecutive failures per device + 15 attempts/min per IP.
  - Optional private relay key (`-server-key`), file root (`-root`, disables commands), read-only mode (`-readonly`), local approve/reject prompt on incoming connections, and persistent audit logging (`%APPDATA%\AgentRelay\audit.log`).
  - Local loopback UI API protected by a random per-launch token.
- **AI Agent integration (MCP Server)**: Built-in JSON-RPC 2.0 stdio MCP server exposing 18 tools (`remote_connect`, `remote_disconnect`, `remote_status`, `remote_exec`, `remote_list_dir`, `remote_stat`, `remote_read_file`, `remote_write_file`, `remote_mkdir`, `remote_delete`, `remote_upload_file`, `remote_download_file`, plus desktop control tools `remote_screens`, `remote_screenshot`, `remote_mouse`, `remote_keyboard`, `remote_desktop_batch`, `remote_ui_tree`), with one-click setup, handoff prompt copy cards, and bundled `SKILL.md` installation in the GUI.

---

## Autostart & Mobile Remote Control

- **Windows**: Configure login autostart (`HKCU\...\Run`), silent start, minimize to tray, and auto-start host mode separately in Settings. Login autostart records the current `.exe` path — if you move the binary, toggle it off and back on. Click the tray icon or reopen the app to restore a silent-started instance. Pausing host mode cancels auto-start on the next launch.
- **Android**: In **Settings → Connection & Security**, optionally enable starting host mode after boot unlock or on app open, then tap **Save & Apply**. The foreground service keeps its system notification; vendor ROMs may require allowing autostart/background execution. Manually stopping the service preserves saved options.
- All new autostart toggles default to **off**. Verify permissions, connection confirmation, and Android Root mode before enabling; autostart never auto-approves incoming pairings.
- **Mobile Remote Desktop Input**: Open the floating ball → **Keyboard** to compose text locally (including Chinese IME) in a bottom single-line bar, then tap **Send**; **Backspace** and **Enter** act directly on the remote host. If a landscape soft keyboard leaves too little vertical space on a phone, it temporarily switches to portrait while typing and restores landscape on dismiss. Two-finger pinch zooms around the pinch midpoint.

## Whitelist & Temporary Elevation

- Existing whitelisted peers default to ordinary devices capped by host settings. One-click trust defaults to read-only file access with per-connection local confirmation.
- Ordinary peers can only access the intersection of host and per-device root directories; temporary elevations also obey host caps and reset on disconnect or permission edits.
- **Full Trust** explicitly grants unrestricted file read/write, command execution, and supported desktop control (OS permissions and protected config paths still apply). Skipping confirmation is toggled separately.
- Upgrade both the relay server and clients together so full authorization scopes and confirmed bind invites work properly.

---

## Build from Source

Requires Go 1.26.4 (no CGO needed).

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
> go build -trimpath -ldflags="-s -w -H=windowsgui -X agentrelay/internal/gui.DefaultServerURL=wss://relay.example.com:9443" -o dist/AgentRelay.exe ./cmd/agentrelay
> ```
> Use a verified SHA-256 certificate fingerprint for self-signed TLS. Legacy `DefaultInsecureTLS`, `--insecure` and `insecure_tls` cannot disable verification.

---

## 1. Deploy the Relay Server (`relay-server`)

### Option A: Caddy + domain with automatic HTTPS/WSS (recommended)

1. Point a domain (e.g. `relay.example.com`) to your server's public IP and allow ports `80` / `443`.
2. Run `relay-server` on loopback:
   ```bash
   ./relay-server -addr 127.0.0.1:8080
   ```
3. Reverse-proxy it using [deploy/Caddyfile.example](deploy/Caddyfile.example).
4. Set client relay URL to `wss://relay.example.com` (leave the fingerprint blank).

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
3. The installer uses OpenSSL to persist `/opt/agentrelay/relay.crt` and `relay.key`. Verify the fingerprint and expiry from a trusted server console.
   ```bash
   sudo openssl x509 -in /opt/agentrelay/relay.crt -noout -sha256 -fingerprint -enddate
   ```
4. Configure both clients with `wss://<your-server-ip>:9443` and the verified certificate fingerprint. Recheck the fingerprint after renewal. Legacy `-self-signed-ip` changes the certificate on each restart. Use persistent `-tls-cert` and `-tls-key` instead. Configure keys and pins separately for each relay.


---

## 2. Desktop GUI (`AgentRelay.exe`)

1. Run `AgentRelay.exe` to open the standalone window.
2. Enter the relay URL on the first screen. The connection test checks reachability and TLS. The relay checks your key during connection.
3. Choose controller only (default), temporary assistance with local approval, or unattended hosting. Unattended mode starts hosting when you reopen the app and accepts a valid pairing code without local approval. Pausing disables automatic startup. Command execution is off by default. Access codes stay masked until toggled.
4. On the **Home** page of the controller machine, enter the device ID and access code (paste buttons support pasting the whole pairing snippet) and click **Connect**, then navigate via the sidebar:
   - **Devices**: View host connection history, transfer history, and live logs.
   - **Remote Desktop**: Live interactive desktop view & control (multi-monitor switch, Smooth/Balanced/HD presets, Fit/1:1 zoom, fullscreen, View-only/Control toggle, drag & wheel, full keyboard/IME & shortcut bar).
   - **Files**: Browse remote folders, toggle the local pane on demand, edit text files, drag-and-drop uploads, click **Download** to select multiple files/folders, and delete to the Recycle Bin via right-click menu.
   - **Terminal**: Run commands (when permitted by the host) with custom shell, working directory, timeout, collapsible output, and live AI MCP event summaries.
   - **Transfers**: Monitor queues, pause/resume active transfers, retry resumable items, and tune concurrency (1–16 streams).
   - **AI Handoff**: Copy MCP config JSON, CLI command, short-lived takeover prompts, or install the bundled `SKILL.md`.
   - **Settings**: Switch Light / Dark / System theme, download directory, proxy, security options, and close-to-tray behavior.

---

## 3. MCP Server Integration

Add AgentRelay to your MCP client configuration (or copy it directly from the **AI Handoff** page):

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

The unified `AgentRelay.exe` reads the matching desktop relay key and certificate pin locally with `--desktop-profile`. The exported JSON, PowerShell command and setup prompt share one argument list and omit secrets. Restart the MCP client after changing settings. This mode ignores saved CLI pairing credentials.

Enter the target information in the desktop controller and copy the handoff prompt only to a trusted local client. Keep the desktop window running. The grant is bound to the relay, expires after ten minutes and authorizes one pairing proof. Revoking or replacing a grant invalidates unused grants. Disconnect established sessions separately. Local approval is still required when enabled.

### Privacy and transfer recovery

- Windows uses per-user DPAPI for desktop and CLI credentials. Android uses Keystore. Legacy plaintext settings are rewritten on successful migration. Other Go clients need a working system keyring and `secret-tool` to persist secrets. Manually managed `agent.json`, older backups, shell history and external AI history are outside this migration.
- MCP stores event summaries. Command input history lasts only for the current page. Clearing the view leaves files intact. Deleting local history removes the MCP file and its `.old` copy, preserving the separate host audit log.
- Transfers check size and SHA-256 before reporting success. Two minutes without progress stops a transfer. Cancellation and shorter caller deadlines still apply. Speed and time remaining are estimates.
- Reconnect to the same relay and device within 30 minutes and retry the queue item. In MCP, repeat the same paths in the same process. Recovery requires compatible peers and does not survive process restarts. A changed source stops recovery. Older peers may need a fresh transfer.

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
.\AgentRelay.exe write --content "hello" "C:\temp\hi.txt"
.\AgentRelay.exe push .\local.zip "C:\temp\local.zip"
.\AgentRelay.exe pull "C:\temp\local.zip" .\downloaded.zip

# Desktop capture & input control (requires target -allow-desktop or GUI desktop control enabled)
.\AgentRelay.exe screens
.\AgentRelay.exe screenshot --out screen.jpg
.\AgentRelay.exe mouse -op click -x 640 -y 360 -space image -ref-w 1280 -ref-h 720
.\AgentRelay.exe key -op press -key "ctrl+s"

# Install or print the bundled AI Skill (defaults to ~/.agents/skills/agentrelay/SKILL.md)
.\AgentRelay.exe skill install
.\AgentRelay.exe skill print

# Headless host agent (Linux / Raspberry Pi / rooted Android)
.\AgentRelay.exe agent -server wss://relay.example.com -root C:\workspace -readonly
```

Only fully loaded, versioned text can be saved. Download larger files (over 1 MiB) and files from older hosts. Reopen the file if its contents changed.

Pass `write` options before the path, with exactly one of `--content` and `--stdin`. Use `--content=` for intentional truncation. Command-line hosts default to file management with local confirmation. Opt into commands with `-allow-exec` and unattended access with `-unattended`. Restrictions take priority. Ordinary whitelist permissions and temporary elevations are capped by the host. Full trust explicitly grants all available capabilities, including shell and unrestricted file scope. Skipping confirmation is separate. Upgrade the relay and clients together. Clients only read `AGENTRELAY_SERVER_KEY` for the relay specified by `AGENTRELAY_SERVER`.

### Android (ARM64)

- **App (recommended)**: Install `AgentRelay-android-arm64.apk` from Releases for the bottom-tab GUI, Light/Dark/System themes, masked pairing code, bottom-sheet incoming connection approval, customizable transfer directory (default `/sdcard/Download/`), optional Root mode, plus the **Remote** tab to control another device's desktop (switchable Trackpad / Direct Touch, pinch-zoom, landscape fullscreen, IME & shortcuts) and browse/download/upload remote files.
- **CLI (Termux / `/data/local/tmp`)**:
  ```bash
  chmod +x agentrelay-agent-linux-arm64
  ./agentrelay-agent-linux-arm64 -server wss://relay.example.com:9443
  ```
  Append `-tls-pin <verified SHA-256 fingerprint>` for self-signed TLS. In a bare Android root shell without Termux, the agent falls back to `/system/bin/sh`.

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

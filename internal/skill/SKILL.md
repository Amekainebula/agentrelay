---
name: agentrelay
description: >-
  AgentRelay remote control workflow. Use when connecting via `agentrelay` MCP
  (single-use `authorization` grant or pairing `id`/`code`), running remote
  shell/file operations, or automating the target GUI via screen capture, UI
  tree, mouse, and keyboard.
---

# AgentRelay Remote Control

Follow this tight loop using the native `agentrelay` MCP tools. Tool parameter
schemas come from MCP itself; this skill captures only workflow order and
field-tested pitfalls.

## 1. Connect and inspect capabilities

1. Connect with `remote_connect` using the provided single-use `authorization`
   (valid for 10 minutes, consume once) or `id` + `code`.
2. Immediately call `remote_status` and read `sys_info`:
   - `os`, `shell`, `username`, `home_dir`, `cwd`
   - `files_only`, `read_only`, `allow_desktop`
3. Wait for instructions if the user only asked to connect; otherwise proceed
   only along lanes permitted by `sys_info`.

Completion: target identity and capability flags are confirmed before any
mutation.

## 2. Choose the lowest-cost lane

- **File / command lane (default)**: Prefer `remote_stat`, `remote_read_file`,
  `remote_write_file`, `remote_upload_file`, `remote_download_file`, and
  `remote_exec` for headless work. Faster, exact, and avoids screenshot tokens.
- **Desktop lane**: Switch to `remote_screens`, `remote_screenshot`,
  `remote_ui_tree`, `remote_mouse`, `remote_keyboard`, and
  `remote_desktop_batch` when interacting with GUI apps or when the user asks
  for screen reading / mouse control.

## 3. Desktop automation loop

Keep round-trips minimal and coordinates exact:

1. Call `remote_screens` once per session to capture `bounds` and `dpi_scale`.
2. Remember that `coord_space: "image"` maps to the **most recent**
   `remote_screenshot` (full display or cropped `region`).
3. Prefer `remote_desktop_batch` (up to 30 steps) with a trailing `screenshot`
   to execute click → wait → shortcut → type → save in a single RPC.
4. For small icons or dense controls, take a tight lossless `format: "png"`
   `region` crop first, inspect it at high resolution, and double-click the
   visual center.
5. When windows occlude targets, inspect `remote_ui_tree` to get `window_hwnd`
   for `focus_window` or element coordinates; use the taskbar Show Desktop
   corner (or `win+d`) to reach desktop icons.
6. Inject text with `keyboard` `op: "type"` (Unicode `SendInput`, bypasses
   active Chinese/CJK IME); reserve `op: "press"` for keys and shortcuts
   (`ctrl+a`, `ctrl+s`, `enter`).
7. If desktop actions are rejected after a session starts, re-check
   `remote_status`: physical `Esc` on the target pauses desktop control only
   while keeping the main connection alive.

Completion: the trailing screenshot shows the expected UI state with no
unsaved indicator.

## 4. Path safety and verification

- On Windows, resolve redirected special folders dynamically (e.g.
  `[Environment]::GetFolderPath('Desktop')`) and check whether a target file
  exists before overwriting.
- After saving via GUI or writing files, read the final content back from disk
  (`remote_read_file` or `remote_exec` `Get-Content -Raw`) to verify persisted
  bytes.
- Leave opened user apps visible unless the user asks to close or restore them.

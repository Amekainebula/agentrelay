# AgentRelay

## Platform
Windows WebView2 desktop and Android WebView. The desktop client can control or host. Android can host a device or act as a mobile controller for remote desktop viewing/control and remote file transfer/download. Both use a self-hosted relay.

## Workflows
Users pair by ID and code, approve an incoming request, manage files, or explicitly enable commands, interactive remote desktop control, and AI handoff. Make the device, permission level, connection state, transfer direction and cancellation action clear. During active desktop control, the host shows a neutral desktop-in-use overlay that can be paused locally via Esc (and resumed locally by the host) without dropping the main connection, and hides immediately when the controller stops streaming. Store only recent device metadata locally, never a pairing code in recent history. Allow users to clear it. Avoid guessing online state.

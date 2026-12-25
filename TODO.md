# AgentRelay 待办清单

## 2026-12-26 待办

### 1. 降低远程桌面「鼠标先完成、画面稍后才更新」的视觉延迟
- **现象**：鼠标点击/移动指令（~0.5 RTT）在电脑端先完成，画面反馈因拉取请求 + GDI 抓屏 + 软件 JPEG 编码 + 中继回传 + WebView 解码而滞后约 1.5~2 RTT + 30~80ms。
- **候选优化路线**：
  - [ ] **Push 主动推流 + Windows DXGI Desktop Duplication**：由被控端 GPU 监听脏区变化并主动推送帧，省去控制端每次拉取的 0.5 RTT，抓屏耗时降至 1~3ms。
  - [ ] **硬件视频编码（H.264 / H.265）替代逐帧 JPEG**：Windows 端接入 NVENC / QuickSync / AMF / Media Foundation 硬编，移动端/桌面端接入 WebCodecs 或 Android `MediaCodec` 硬解，同画质码率降低 5~10 倍。
  - [ ] **低延迟链路（P2P WebRTC UDP 或国内/家宽 IPv6 中继）**：消除跨境中继高 RTT 与 TCP 队头阻塞。
  - [ ] **客户端独立光标层**：画面流关闭绘制系统光标，单独同步光标坐标与形状，本地 0 延迟渲染光标。

### 2. 防止远程控制端「自我授权」（禁止通过远控操作 AgentRelay 自身安全设置）
- **现象 / 风险**：当控制端拥有远程桌面键鼠操控权限时，可以直接把鼠标移动到被控端电脑的 AgentRelay 窗口上，自行点击「一键信任设备」、在白名单中「改权限」（甚至给自己勾选命令执行）、点击「生成一次性绑定码」或替本机用户批准「单次会话提权」。
- **加固方案**：
  - [ ] **屏蔽针对本进程窗口的远程键鼠注入**：在 `desktop.MouseAction` / `desktop.KeyboardAction` 注入前检测目标坐标下的窗口（`WindowFromPoint`）及当前前台焦点窗口（`GetForegroundWindow`）是否属于本进程 `AgentRelay.exe`；若命中则直接拒绝远程鼠标点击与键盘输入，彻底阻断远端通过 GUI 操作 AgentRelay。
  - [ ] **截屏隐藏敏感窗口与凭据**：对 AgentRelay 主窗口的安全页面/弹窗（验证码、一次性绑定码、提权确认、白名单编辑）启用 Windows `SetWindowDisplayAffinity(WDA_EXCLUDEFROMCAPTURE)`，防止远端在画面中读取敏感码或定位按钮。
  - [ ] **本机物理身份二次校验**：对加入白名单、修改白名单权限、生成绑定码、批准单次提权、开启命令执行等高危操作，强制校验 Windows Hello / 本机登录凭证（`CredUIPromptForWindowsCredentials`）或物理输入来源（低级键鼠钩子过滤 `LLMHF_INJECTED` / `LLKHF_INJECTED` 注入事件）。
  - [ ] **保护本地安全配置文件防远控改写**：在被控端 `fsutil` 文件管理层禁止远程读写/删除 `%APPDATA%\AgentRelay\` 下的 `trusted_peers.json`、`settings.json`、`identity.json`。


### 3. 补齐手机被控端白名单与单次提权弹窗 + 修复电脑端提权按钮布局
- **电脑端「申请本次提权」按钮错位修复**：
  - [ ] 修复电脑端首页右侧「连接远程设备」卡片中 `#btnCtrlElevate` 与 `#btnCtrlDisconnect` 紧贴/错位的问题（改为合理间距并排或整齐双按钮布局，避免与断开按钮挤压）。
- **手机端（Android 被控模式）提权弹窗与白名单完整支持**：
  - [ ] **`cmd/agent` 协议桥接扩展**：在 Android 被控子进程的 JSON-lines stdin/stdout 通道中新增白名单（增删改、一键信任、生成/作废绑定码）与单次提权（推送 `pending_elevation`、接收 `respond_elevation` / `revoke_elevation`）指令。
  - [ ] **Android 被控端单次提权弹窗**：当电脑端或其他主控端向手机发起「申请本次提权」时，手机端实时弹出提权审批弹窗 + 前台通知提醒，支持「批准本次提权 / 拒绝」以及随时「收回提权」（断开自动重置）。
  - [ ] **Android 被控端设备白名单**：支持在手机端管理信任设备白名单（持久化存储）、支持「一键信任当前连接（5 秒倒计时确认 + 默认权限）」和「生成一次性绑定码」，允许白名单电脑/设备免验证码、免确认直连手机。

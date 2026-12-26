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
  - [x] **屏蔽针对本进程窗口的远程键鼠注入**：在 `desktop.MouseAction` / `desktop.KeyboardAction` 注入前检测目标坐标下的窗口（`WindowFromPoint`）及当前前台焦点窗口（`GetForegroundWindow`）是否属于本进程 `AgentRelay.exe`（含 WebView2 子窗口的 `GA_ROOT` / `GA_ROOTOWNER`）；若命中则直接拒绝远程鼠标点击与键盘输入，彻底阻断远端通过 GUI 操作 AgentRelay。
  - [x] **截屏隐藏敏感窗口与凭据**：当有远端连接时自动对 AgentRelay 主窗口启用 Windows `SetWindowDisplayAffinity(WDA_EXCLUDEFROMCAPTURE)`（低版本回退 `WDA_MONITOR`），断开后自动恢复，防止远端在画面中读取绑定码/验证码或定位按钮。
  - [x] **本机物理输入来源校验**：在 Windows GUI 线程安装低级键鼠钩子（`WH_MOUSE_LL` / `WH_KEYBOARD_LL`），区分真实物理输入与 `SendInput` 注入事件（`LLMHF_INJECTED` / `LLKHF_INJECTED`），在存在远程连接时对白名单增删改、一键信任、生成绑定码、批准单次提权强制校验必须来自本机物理键鼠输入。
  - [x] **保护本地安全配置文件防远控改写**：在被控端 `fsutil` 文件管理层禁止远程读写/列表/删除 `%APPDATA%\AgentRelay\` 及 Android 私有白名单目录（含禁止递归删除父目录）。

### 3. 补齐手机被控端白名单与单次提权弹窗 + 修复电脑端提权按钮布局
- **电脑端「申请本次提权」按钮错位修复**：
  - [x] 修复电脑端首页右侧「连接远程设备」卡片中 `#btnCtrlElevate` 与 `#btnCtrlDisconnect` 紧贴/错位的问题（改为 `flex` 并排 + 10px 间距与独立着色）。
- **手机端（Android 被控模式）提权弹窗与白名单完整支持**：
  - [x] **`cmd/agent` 协议桥接扩展**：在 Android 被控子进程的 JSON-lines stdin/stdout 通道中新增白名单（增删改、一键信任、生成/作废绑定码、持久化 `-trusted-file`）与单次提权（推送 `pending_elevation`、接收 `elevation_respond` / `elevation_revoke`）指令。
  - [x] **Android 被控端单次提权弹窗**：当电脑端或其他主控端向手机发起「申请本次提权」时，手机端实时弹出提权审批底部弹窗（`#elevateBox`）+ 高优先级系统通知提醒，支持「允许本次提权 / 拒绝」以及首页随时「收回本次提权」（断开自动重置）。
  - [x] **Android 被控端设备白名单**：支持在手机端管理信任设备白名单（持久化存储在私有目录 `trusted_peers.json`）、支持「一键信任当前设备（5 秒倒计时确认 + 默认权限）」和「生成一次性绑定码」，允许白名单电脑/设备免验证码、免确认直连手机。

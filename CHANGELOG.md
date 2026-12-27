# Changelog

本文件记录 AgentRelay 每次功能添加、重要修复与分支合并的留痕（日期、分支、变更摘要、关键文件与验证记录）。

## [v0.6.0] - 2026-12-27

### 2026-12-27 · `feat/v0.6.0-architecture` → `main` · v0.6.0 拉取基线固定与 P1 帧序修复

- **P1 主控帧序与基线修复**　`internal/controller/client.go` 新增 `beginCaptureScreen` 复用 `beginBinary` 先写后等语义；`internal/controller/desktop_stream.go` 保留 `pipelineDepth = 3` 并发等待并将请求写出顺序与 `inflight` 结果槽绑定，引入 `frameBaselineState` 确保仅成功交付的非空图像帧推进 `lastSentFrameID`、`Unchanged` 绝不推进基线也不冒充已绘制、保留迟到可接续增量帧并在真断链时合并补帧请求。新增 [desktop_frame_order_test.go](internal/controller/desktop_frame_order_test.go) 覆盖 5 组单元与真实 `ServeWS` 集成回归。
- **Android 版本号升级**　`android/AndroidManifest.xml` 升级至 `versionCode="7"`、`versionName="0.6.0"`。
- **实机验收与基线结论**　在 Redmi K30 5G（Android 12，真实 WebView）与 Windows 11 主机完成四轮定向实机验收并离线复算（`diffs = 0`）：
  - **R1 单击对照（1,800 次）**：80 ms P95 `292.4 ms`（v0.5.1 `286.1 ms`，`−2.20%`），150 ms P95 `359.6 ms`（v0.5.1 `362.2 ms`，`+0.72%`）；确认仅靠现有拉取管线未达原定 `−25%` 单击 P95 目标，固定为拉取基线，延迟优化转由后续 v0.6.2 推流、v0.7.0 直连与 v0.9.0 DXGI/H.264 推进。
  - **R2 失焦释放与长尾定位**：候选主控 10/10 失焦 100 ms 内释放左键与 Shift（旧主控保留既有拖放锁限制）；定位并修复 80 ms `>500 ms` 慢点击根因。
  - **P1 修复后 80 ms 长尾复测（400 次正式单击）**：`400/400` 命中，`>400 ms` 尖刺降至 **`0`**（关闭/开启独立光标 P95 `296.2 / 295.0 ms`，Max `320.8 / 305.7 ms`），零意外完整帧、零补帧/恢复/丢帧。
  - **R3 弱网清晰帧在途基线（500 kbps / 80 ms RTT，AB/BA 30+30）**：静止态 ACK / 标记 P50 `110.6 / 622.0 ms`，清晰帧在途态 `1,742.8 / 3,149.7 ms`（单连接队头阻塞 + `maxDebtSeconds=0.95s` 硬节拍，留作后续优化基线）。
  - **剩余兼容性与功能实机矩阵（4/4 Suite 全通过，走旧 `v0.5.1` 中继）**：直触、中文输入、横竖屏旋转、仅查看/恢复、音频开关、并发 2 MiB 上传/下载 SHA-256 + 点击、PC 桌面主控 → Windows 被控、PC 桌面主控 → Android 被控（`1080×2400` 竖屏真机帧 + 1 MiB 往返）、新旧双向混合版本均实机通过。物理多屏负坐标仅由 Go 单测覆盖。

### 2026-12-27 · feat/v0.6.0-architecture → main · 版本路线与 JPEG 推流设计

- [ROADMAP.md](ROADMAP.md) 和 [TODO.md](TODO.md) 将 JPEG 主动推流实验排在 v0.6.2，先于直连和硬件编码。v0.6.0 验收条件保持不变。
- 新增[架构提案](docs/v0.6.2/jpeg-push.md)及[对照实验方案](docs/v0.6.2/jpeg-push-experiment.md)，记录配对归属、旧端回退、增量帧恢复、低码率预算及三组实验。
- 仅文档变更。检查 Markdown 本地链接、表格、`git diff --check` 和验收快照差异。等待 Gemini 完成 v0.6.0 验收后再开始实现，尚无推流实测结果。

### 2026-12-27 · feat/v0.6.0-architecture → main（待合入）· D3 收尾与 v0.6.0 整体验收首轮

- [D3 两项 P1](docs/v0.6.0/d3-p1-validation.md)通过 Redmi K30 5G 共存包及桥接复测。用 `python ../../checks/codex-d3-p1-review/recompute.py` 复核 23 组 2771 条记录。延迟和缺省配置各 3 轮无超时，14 次停滚各补 1 张清晰帧。保留短时超出目标码率和小字需缩放的说明。
- 新增[版本验收表](docs/v0.6.0/acceptance.md)，更新 ROADMAP.md、TODO.md 和交互设计。通过 `go test -count=1 -json ./...`、`go vet ./...`、五包竞态检测、28 项 Node 测试、Chromium 回放、2400 条离线光标样本和跨平台编译。Windows GUI、Windows agent 和 Android arm64 Go 二进制与复测件逐字节一致。
- 单击至画布标记的 P95、当前混合版本实机回归、真实登录和签名包升级待验。未启用提前抓屏。

### 2026-12-27 · feat/v0.6.0-architecture → main（待合入）· D3 弱网预览与停滚恢复

- `internal/controller/desktop_stream.go` 在首份视频配置到达前只允许一张小预览在途。客户端显式选择不限速仍按原配置运行。
- `internal/controller/desktop_bitrate.go` 在持续运动转静止、码率预算足够时请求一次清晰帧，采纳编码器返回的实际宽度并记录画面字节。新增诊断标记 `preview` 和 `idle_refresh`。
- `internal/controller/desktop_bitrate_test.go` 和 `internal/relay/desktop_control_test.go` 覆盖静止预算、重复滚动和预览切换。控制器与中继测试、合成画面回放通过。[复现命令与数据](docs/v0.6.0/d3-p1-validation.md)。后续手机定向复测通过，见上方收尾记录。

### 2026-12-27 · feat/v0.6.0-architecture → main（待合入）· D3 低码率

- 在 `internal/controller/desktop_bitrate.go`、`desktop_stream.go` 和 `internal/desktop/capture_windows.go` 集成按画面负载调节码率、从原帧重新采样和独立首份视频配置通知。对持续的大帧调节 JPEG 质量。
- `android/assets/interaction.js`、`mobile.js`、`internal/gui/ui/desktop.js` 分开显示收帧、解码完成和画布提交时间。
- 全量 Go 测试、四包竞态检测、go vet、28 项 Node 测试和双端 Chromium 回放通过。500 kbps 离线文字回放在起始宽 1280、质量 60 下从 2.72 提高到 3.82 FPS。后续手机验收发现两项 P1，见上方修复记录。命令、条件与局限见 [D3 验证记录](docs/v0.6.0/d3-validation.md)。

### 2026-12-27 · feat/v0.6.0-architecture · Windows 静默启动白屏修复

- `internal/gui/launch_windows.go` 在静默启动和收回托盘期间同步隐藏主窗口和 WebView2，阻止单独显示外层窗口。用户主动恢复时等待对应的绘制确认。托盘注册失败仍打开主界面。
- `internal/gui/ui/index.html` 在首次内容绘制后等待两次动画帧，回传本次显示序号。首次显示缺少绘制确认时最多等待 6 秒，已确认绘制过的窗口保留 600 毫秒兜底。
- `internal/gui/launch_windows_test.go` 和 `internal/gui/interaction.test.cjs` 覆盖隐式显示、过期回调与开关顺序。通过 `go vet ./...`、`go test -count=1 ./...`、`go test -race -count=1 ./internal/gui`、27 项 Node 测试、Chromium 模拟绘制、Windows GUI 编译及 8 组隔离 WebView2 测试。尚未重新登录 Windows 验证正式开机项。

### 2026-12-27 · feat/v0.6.0-architecture · C1/C2 本地开发中

- C1 在 `internal/{agent,controller}/desktop_input.go`、`internal/protocol/messages.go` 与 `internal/controller/desktop_stream.go` 接入有序输入、释放预留、撤权及断开清理。旧端串行兼容。Android 中断时取消未完成的模拟手势。
- C2 在 `internal/controller/client.go` 分离写出和等待。Windows 和 Android 的 `internal/gui/ui/`、`android/assets/` 提供实验选项。默认窗口 1，双方支持且主动选择时上限为 2。
- 两阶段依次通过 `go vet ./...`、`go test -count=1 ./...`、五包竞态检查、Node、Chromium 与 Windows/Android arm64 编译。[复现及验证边界](docs/v0.6.0/c-validation.md)列出命令与构建来源。后续手机桥接测试显示窗口 2 改善连续输入，单击耗时接近窗口 1。

### 2026-12-27 · feat/v0.6.0-architecture · A/B 本地开发中

- 在 `internal/agent`、`internal/controller`、`internal/desktop` 和 `internal/protocol` 中增加会话、输入、截图与编码计时。沿用 v0.5.1 的取消与权限判断。
- 桌面端和安卓端复用 `android/assets/interaction.js`，提供交互统计与 Windows 独立光标，切屏时清理旧输入和解码结果。保留串行输入。
- [验证与复现](docs/v0.6.0/ab-validation.md)记录 Go、Node、Chromium、本机回环、Android 交叉编译和 Windows 合成回放。该轮本地验证未安装 APK 或验证公网延迟。

---

## [v0.5.1] - 2026-12-27

### 2026-12-27 · `fix/v0.5.1-integrity` → `main`（`de13e30`）

- **文件完整性**　复制和移动均在提交前复核最终路径，禁止覆盖源的祖先目录，且支持 `AutoRename` 安全重命名保存与 `target_exists` 冲突返回；恢复 `copyRegularFile` 零权限（`0000`）回退为 `0644`。仅在跨卷错误时转为复制，逐项核对源文件的身份、时间、大小和内容摘要，再清理已复制的原件。出现新增、改写或未清空的目录时保留现场，并报告目标已保存、源尚未清理完。
- **取消与冲突**　两端停止派发新任务并取消在途请求；修复取消触发 `AbortError` 误计入失败/进度的问题。被控端在分块复制、提交前和跨卷源清理时检查取消，已提交的项目不回滚。补齐 PC 端 `/api/ctrl/{copy,move}` 返回 `protocol.FileErrorResponse(err)`（`error_code: "target_exists"`）并兼容旧端提示。双端同名冲突弹窗统一升级为「覆盖 / 保留两者 / 跳过」（点空白或 Esc 安全跳过，修复此前移动端「取消」按钮误触发自动改名继续执行的问题）。手机端不因网络异常重发复制或移动。
- **白名单**　Shizuku 模式下由 Java 写盘后按序号确认，成功后才更新名单。保存失败或回执超时会提示并停止被控（修复重复 `cmd_error` 与停机快照覆盖 `sLastError` 的问题；`trustCurrentPeer` 同步增加 stdin 就绪保护与「正在保存」非乐观提示），用户应在重启前核对名单并重试。独立处理回执，避免持有客户端状态锁等待外部写入，状态快照与输出锁分离。
- **工程文档与细项**　同步 [AGENTS.md](AGENTS.md) 中的本地 Android 工具链路径与 `javac -bootclasspath` 要求；移动端白名单弹窗文案更新为「Shizuku / Root 屏幕操控」，并补齐移动端弹窗 `Escape` 键安全跳过支持。
- **关键路径**　文件逻辑位于 `internal/fsutil/{fsutil,file_ops_test}.go`、`internal/protocol/file_error.go`、`internal/{agent,controller}/client.go`、`internal/gui/server.go`、`internal/mobilebridge/bridge.go`、`internal/gui/ui/{desktop.js,index.html}`、`android/assets/{index.html,mobile.js}`。白名单涉及 `cmd/agent/{main,trust_sync,trust_sync_test}.go`、`internal/agent/{trust,trust_sync_test}.go`、`android/src/com/agentrelay/app/{AgentRelayService,TrustedPeerStore}.java`。新增回归用例并同步 [版本路线](ROADMAP.md)、[待办](TODO.md) 与 [AGENTS.md](AGENTS.md)。
- **本地验证**　Windows 的 `go test -count=1 ./...`、`go test -race -count=1 ./...`、`go vet ./...` 和 Windows GUI 构建通过。Android arm64 交叉构建、`go vet ./...`、JDK 17 编译和 D8 转换通过。两端 JS 语法检查和 `node --test internal/gui/permissions.test.cjs`（11/11，覆盖三选项冲突与取消）通过。额外 C → D 盘实测确认移动期间新增文件留在源目录，系统报告部分完成。
- **双端界面与 Android 12 实机**　Redmi K30 5G 已完成 `v0.5.1`（`versionCode=6`）正式签名 APK 覆盖安装验收：完整 4 页界面无错位无报错、Shizuku Binder 握手与系统授权回调（`allowed=true`）、Shizuku 模式拉起被控并上线、白名单改权限写盘回执（`正在保存白名单`）与冷重启持久化均通过。PC 端 WebUI 与移动端 WebUI（真实 `cmd/agent -ctrl-bridge` + 隔离 `v0.5.1` 被控端）均实测通过同名冲突三选项（`全部跳过` / `全部保留两者` / `全部覆盖`）与 24 × 80 MB 批量复制中途点「取消」（中止 4 路在途请求、停止后续排队、零 `.agentrelay-copy-*` 残留、零控制台报错）。


---

## [v0.5.0] - 2026-12-26

### 2026-12-26 · `feat/android-shizuku` → `main`（`ee388ff`）
- **Android 零 Gradle Shizuku 模式**：
  - 新增纯 Java Binder 客户端（`BinderContainer`、`ShizukuProvider`、`ShizukuClient`），完整实现 Shizuku v13 握手、权限请求与 `newProcess` 提权启动，无需 Gradle 依赖。
  - 运行模式升级为三选一：**普通模式（免 Root） / Shizuku 模式（免 Root ADB 权限） / Root 模式**，支持实时状态展示与一键授权。
  - 通过 `-trusted-stdio` + `-trusted-file` 解决 UID 2000 隔离下的白名单私有持久化与 `ProtectedPaths` 防篡改保护；`desktop_linux.go` 支持 UID 2000 远程画面与触控注入，并在小米/HyperOS 缺失 `INJECT_EVENTS` 时给出明确引导；支持通过 Shizuku 安全中转预览受限目录（如 `Android/data`）文件。
- **移动端与平板端远程桌面窗口适配**：
  - 修复 PC 端远程桌面 CSS Grid 导致竖屏手机画面底部裁切的问题，改用 Flexbox + `rdLayoutCanvas()` 等比缩放。
  - 新增可拖拽、可缩放、可折叠的安卓快捷操作栏（`#rdAndroidRail`）与画布移屏/缩放工具（`操控 / 移屏`、`− / 1× / +`、`Ctrl+滚轮`）。
  - 修复手机/平板远控目标端屏幕旋转策略与 `android`/`linux` 目标系统识别。
- **Android 远控悬浮提示窗（`ControlOverlay`）**：
  - 新增紧凑半透明悬浮指示胶囊，受控时常驻提示并支持一键断开；3.2 秒无操作自动半透明贴边收纳（`alpha 0.42`），点击展开/收起，支持拖动与横竖屏旋转适配。
- **Android 后台防杀保活设置**：
  - 声明 `REQUEST_IGNORE_BATTERY_OPTIMIZATIONS`，首页与设置页实时展示电池优化与悬浮窗状态，提供一键申请忽略电池优化及主流厂商（小米/HyperOS、华为、OPPO、vivo）自启动/后台策略快捷跳转。
- **关键文件**：
  - 新增：`android/src/moe/shizuku/api/BinderContainer.java`、`android/src/com/agentrelay/app/{ShizukuProvider,ShizukuClient,ControlOverlay}.java`
  - 修改：`cmd/agent/main.go`、`internal/agent/client.go`、`internal/desktop/desktop_linux.go`、`android/AndroidManifest.xml`、`android/src/com/agentrelay/app/{AgentRelayService,MainActivity}.java`、`android/assets/{index.html,mobile.js,mobile.css}`、`internal/gui/ui/{index.html,desktop.js,desktop.css}`
- **验证与审查**：
  - 完成双轴（Standards + Spec）代码审查并修复全部 12 项问题。
  - 通过 `go vet ./...`（Windows + `GOOS=android GOARCH=arm64`）、`go test -count=1 ./...`（12/12 包）、`node --test internal/gui/permissions.test.cjs`（6/6）及前端 JS 语法检查。
  - 实机验证：非 Root Android 16（`58c0ccbc`）验证 Shizuku UID 2000 握手、`Android/data` 浏览与远控推流；Root Android 12（`7673e00d`）验证最终版 APK 安装运行、Shizuku 握手、悬浮窗与窗口适配。

### 2026-12-26 · `feat/file-ops-and-storage` → `main`（`5605f4f`）
- **Android 11–16 所有文件访问权限**：声明 `MANAGE_EXTERNAL_STORAGE`，增加首页/设置权限状态展示、一键跳转授权与授权后自动重启被控服务，修复非 Root Android 16 目录列表为空的问题。
- **远程文件复制 / 剪切 / 移动 / 重命名与批量交互**：新增 `copy_path` / `move_path` RPC（100% 在被控端本地执行），支持 4 路并发批量管线、进度条与取消、冲突策略、PC 端框选与 `Ctrl+A`/`Ctrl+C`/`Ctrl+X`/`Ctrl+V`/`F2`、右键菜单与移动端多选操作表。
- **安全加固**：修复相对符号链接跨沙箱复制、覆盖替换原子性及批量目录竞态；新增 `TestCopyAndMove` 单元测试。
- **补记**　关键路径包括 `internal/fsutil/{fsutil,fsutil_test}.go`、`internal/{agent,controller}/client.go`、`internal/protocol/messages.go`、`internal/gui/server.go`、`internal/mobilebridge/bridge.go`、`internal/gui/ui/`、`android/AndroidManifest.xml`、`android/assets/` 及 `android/src/com/agentrelay/app/{AgentRelayService,MainActivity}.java`。v0.5.0 复查时原有 `go test -count=1 ./...` 通过，新增覆盖祖先、跨卷并发写入用例失败，后续修复见 Unreleased。

### 2026-12-26 · `da60ac3`（Android 非 Root `SIGSYS` 修复）
- Android 端 `libagentrelay.so` 切换为 `GOOS=android GOARCH=arm64` 编译，解决非 Root Android 16 下 `faccessat2` 触发 `SIGSYS` 崩溃的问题，并在被控端 UI 透出真实 stderr 输出。
- **补记**　源码路径为 `android/src/com/agentrelay/app/AgentRelayService.java`。用 `go version -m` 复核 v0.5.0 APK 中的子进程为 Android 构建，在 Android 12 上可启动并配对。原提交未单列 Android 16 的验证命令。

---

## [v0.4.0] - 2026-12-26 (`029e1da`)

### `feat/android-root-screen` → `main`（`029e1da`）
- Android Root 屏幕采集与触控注入、双端下载文件点击直接打开、Windows 托盘快捷操作（暂停被控/断开控制）与防白屏优化、移动端远程桌面滚轮与快捷键面板整理。

### `3f32771`
- 被控端远程桌面启用时自动隐藏至托盘、独立自启动设置分组、修复 Android 白名单完全信赖徽章对齐。

### `feat/android-remote-desktop` → `main`（`a4f3f0e`）
- 移动端远程桌面（触控板/直触、自定义帧率码率、平板端适配）、WASAPI 系统声音传输、Ed25519 设备白名单与免密直连、单次会话提权与收回、防远程自我授权加固、Android 被控端白名单与提权弹窗、开机自启动支持。

### `feat/human-remote-desktop` → `main`（`cfe9533`）
- 交互式人工远程桌面（脏块增量 JPEG 更新、流水线传输、中性桌面使用提示 HUD、控制端释放画面同步隐藏被控端 HUD）。

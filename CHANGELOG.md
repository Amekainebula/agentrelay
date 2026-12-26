# Changelog

本文件记录 AgentRelay 每次功能添加、重要修复与分支合并的留痕（日期、分支、变更摘要、关键文件与验证记录）。

## [Unreleased]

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

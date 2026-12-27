# AgentRelay v0.6.0 整体验收

2026-12-27 · `feat/v0.6.0-architecture` · 基线为本地 v0.5.1 标签 `b00256c535a0cf8d6a0b6c4473642d1fd66922e6`

**结论**　v0.6.0 整体验收（R1/R2/R3 + P1 帧序修复 + 剩余兼容矩阵）已完成并固定为本地拉取基线。R1 证实仅靠现有拉取管线未达 80/150 ms 单击 P95 降 25% 的初定目标（实际与 v0.5.1 基本持平），经确认先固定 v0.6.0 基线并更新本地双端应用，延迟实质优化转由 v0.6.2 JPEG 推流、v0.7.0 直连与 v0.9.0 DXGI/H.264 推进。

## 验收表

| 项目 | 状态 | 判据与证据 |
|---|---|---|
| [A/B 计时与光标](ab-validation.md) | 通过 | 独立光标减少纯移动图像载荷 100%（含元数据 78.8%），局部变化 54.9%；实机独立光标生效，本机 DOM P95 `1.6 ms` / rAF `14.1 ms` |
| [C1 有序输入、C2 可选双请求](c-validation.md) | 通过 | C 阶段 5,760 次输入、R2 20 轮失焦释放（新主控 10/10 释放）及混合版本回落验证通过；默认窗口 1 |
| [D3 预览与停滚恢复](d3-p1-validation.md) | 通过 | 23 组共 2,771 条记录，晚发与无配置零超时，14/14 次停滚各补 1 次清晰帧；低码率小字需缩放 |
| P1 主控帧序与基线修复 | 通过 | `beginCaptureScreen` 同步写序绑定 + `frameBaselineState` 修复完成；5 轮 `-race` 回归通过，真机 80 ms 400 次单击 `>400 ms` 尖刺从 `537.7 ms` 降至 `0`（Max `305.7 / 320.8 ms`） |
| Windows 静默启动 | 隔离通过 | 8 组 WebView2 场景通过；正式开机项随本地更新后待下次真实重登复核 |
| 单击到标记绘制 | 未达 −25%（已知固定基线） | R1 1,800 次正式单击：80 ms `292.4 vs 286.1 ms`（`−2.20%`）、150 ms `359.6 vs 362.2 ms`（`+0.72%`）；转由 v0.6.2+ 推进 |
| 兼容与体验 | 实机通过（缺物理双屏） | Suite A–D 4/4 全通过：PC 主控、Android 被控、直触、中文输入、横竖屏旋转、仅查看/恢复、音频、并发 2 MiB 文件及双向混合版本（旧中继）；负坐标由 Go 单测覆盖 |
| 弱网清晰帧在途输入（R3） | 基线已建立 | 500 kbps / 80 ms RTT AB/BA 30+30：静止态 ACK/标记 `110.6 / 622.0 ms` vs 在途态 `1,742.8 / 3,149.7 ms`（单连接 HoL + `0.95 s` 码率债节拍），列为后续优化项 |
| 安装与版本清单 | 本轮更新 | `AndroidManifest.xml` 升级至 `0.6.0 (7)`，使用匹配证书本地签名覆盖安装 `com.agentrelay.app` 并更新本地电脑端 `AgentRelay.exe` |

初始[设计矩阵](desktop-interaction.md)中的 D 是提前抓屏，仍未实现。[场景清单](desktop-interaction-cases.json)是设计规格，不计入测试通过数。公网 IPv6 按[路线图](../../ROADMAP.md)在 v0.7.0 直连试点开展。

## 第一轮实机怎么判定

1. **固定三组**　基准为 v0.5.1 双端。候选双端用窗口 1，分别关闭和开启独立光标。使用 Windows 被控与手机触控板控制模式，核实实际配置及帧元数据。关闭光标分离仍保留新版本的 FIFO 和码率调度，只能隔离光标开关的作用。窗口 2 可追加观察，不能替代窗口 1。
2. **固定条件**　同一合成场景、分辨率、画质、帧率、码率和中继。只给测试流量加延迟，按整条会话实测 RTT 校准。先跑本机基线、30 和 250 ms 冒烟，再测 80 和 150 ms。每档三组交错运行 3 轮，每组每轮预热 10 次、正式 100 次。两档共应有 1800 次正式单击。
3. **统一计时**　在 WebView 用同一单调时钟，起点为采样到点击、尚未发出输入，终点为实际画布首次绘出对应唯一标记。按点击编号核对测试窗口真实命中和像素。回执、首张任意帧、元数据、解码结束、物理屏显分别标注。不得跨设备相减时间戳。
4. **统计**　保留每轮原始记录，预热单列。正式成功样本升序排列，分位点取第 ceil(p×n) 个。每轮和同档三轮合并均从原始样本计算 P50、P95，列出尝试数、成功数、失败、超时、丢样、CPU、实际码率和完整帧比例。报告实际 RTT 分布。缺少证据记为未测。
5. **判定**　每档按三轮合并 P95 计算 (1 − 候选独立光标开启组 / v0.5.1) × 100%。逐轮列出差异和异常，不能靠剔除失败得出通过。两档均达标且正确性通过才可声称达到单击目标。重复、卡键、离散事件乱序、撤权后新动作仍执行或错误拼帧均阻止默认开启。性能未达标时保留计时，按分段结果复核瓶颈及默认开关。

### 历史数据的适用范围

工作区 `checks/v0.6.0-c-device-validation/v0.6.0-c-device-report.md` 记录 5760 次输入。30–250 ms RTT 下窗口 2 相对窗口 1 的成对或突发输入总耗时降低 44.8%–49.4%，孤立单击差异在约 ±2% 内。两个混合版本方向各 10/10 点击命中，旧被控回落窗口 1。这是 C 阶段的手机桥接对照，不能据此判定当前候选相对 v0.5.1 的单击画布延迟。窗口默认 1，窗口 2 保留实验选项。

## 本地验收记录

Windows amd64，Go 1.26.4、Node 24.15.0、Python 3.13。下列命令从独立工作树执行。路径以 AgentRelay-Workspace 为外层目录，检查日志和二进制均位于仓库之外。复跑应使用新的输出目录，保留原记录。

~~~powershell
$out = New-Item -ItemType Directory -Path ("../../checks/acceptance-" + (Get-Date -Format yyyyMMdd-HHmmss))
$env:GOFLAGS = '-mod=readonly -p=4'
go test -count=1 -json ./... > "$out/go-tests.jsonl"
go vet ./...
go test -race -count=1 ./internal/controller ./internal/relay ./internal/agent ./internal/gui ./internal/mobilebridge
node --test internal/gui/interaction.test.cjs internal/gui/permissions.test.cjs
node ../../checks/codex-v0.6.0-acceptance/syntax.cjs
python scripts/interaction_webview_smoke.py
python scripts/cursor_replay.py --save "$out/cursor-replay.json"
go build -trimpath -ldflags="-s -w -H=windowsgui" -o "$out/AgentRelay.exe" ./cmd/agentrelay
go build -trimpath -ldflags="-s -w" -o "$out/agent-win.exe" ./cmd/agent
# 以下交叉编译命令在单独的 PowerShell 会话中运行
$env:CGO_ENABLED = '0'
$env:GOOS = 'android'
$env:GOARCH = 'arm64'
go build -trimpath -ldflags="-s -w" -o "$out/libagentrelay.so" ./cmd/agent
~~~

| 证据（checks/codex-v0.6.0-acceptance/） | 结果 |
|---|---|
| go-tests.jsonl、go-status.txt、vet.txt、race.txt | 12 个含测试包，126 项顶层测试通过，另有 48 条子测试通过。6 个包无测试。常规运行跳过 TestCursorReplay，另行执行。vet 与上述五包竞态检查通过 |
| node.txt、syntax.txt、webview.txt | 28/28 通过。两份 HTML 内联脚本与三个 JS 文件语法通过。无头 Chromium 在模拟传输下验证双端 JPEG、标记、光标及旧解码淘汰 |
| cursor-replay.json、cursor-replay.txt | 四场景 × 两种光标模式 × 三轮 × 100 帧，2400 条通过。每百帧纯移动 242594 → 51520 字节，混合 398454 → 207701，悬停重绘 912706 → 883739，静止 51600 → 51500。按 JPEG、JSON 和 WebSocket 头估算，不代表公网流量或点击延迟 |
| build.txt、android/ | Windows GUI、agent 与 Android arm64 Go 二进制匹配 P1 交付件。Linux arm64、amd64 编译通过。JDK 17、SDK 31、Build Tools 34.0.0 下 aapt2、javac、d8 通过，javac 有弃用提示。资源包 5 个 assets 文件与源码一致。未生成正式签名 APK |
| d3-check.txt、summary.json、SHA256SUMS.txt | 收尾前 D3 独立复算、收尾后源码差异范围及本轮证据校验值 |

Windows 之前的独立测试见 `checks/windows-startup-white/fix-test/results.txt`。D3 候选清单为 `checks/codex-d3-p1/SHA256SUMS.txt`。用于第一轮实机的主控、被控必须先核对下列 SHA-256。

| 文件（相对工作区） | SHA-256 |
|---|---|
| builds/v0.6.0-AB/agent-v0.5.1-windows-amd64.exe | `63e3a8b23bef3886e4a216e290dc5ba737c0976e1ed197645e56b44f1fe0c6db` |
| checks/v0.6.0-c-device-validation/bins/libagentrelay-v051.so | `50c8ca29a8ac1bd1655adf784e4ffdfe7c1b5e53638a24e615137d78f2d7ba3c` |
| checks/codex-d3-p1/agent-win.exe | `335f2cd103e873735585565f274a9bb8bc352b21d63ae41ab196794eb533fd92` |
| checks/codex-d3-p1/libagentrelay.so | `c18d0fbacec658332659d8cb5ac5603b2009b1c991f0fc1c0dcc4ebb706d3aa8` |

# v0.6.0 C 阶段验证与实机交接

2026-12-27 · 独立分支 `feat/v0.6.0-architecture` · 基线 v0.5.1 `b00256c535a0cf8d6a0b6c4473642d1fd66922e6`

**结果**　先完成 C1 单请求有序输入并保存快照，本地验证通过后才实施 C2。C2 默认窗口 1，实验窗口 2 需显式开启。下文记录当时的本地试验。后续 C 阶段实机验证已覆盖混合版本和连续输入，结果与当前候选构建的复验范围见[整体验收](acceptance.md)。D 提前抓屏未启用。详见[架构与验收矩阵](desktop-interaction.md)。

## 实现与指标

- [协议](../../internal/protocol/messages.go#L625)通过 `screen_list` 的 `desktop_caps` 宣告 `input_fifo_v1`。有控制权限的新端在首次输入时通过 `desktop_stream_open` 获得 `stream_id` 和 `max_window`。`desktop_input` 包含流 ID、连续的 `input_seq` 和一个鼠标或键盘事件。缺少能力时用原来的 `mouse_input`、`keyboard_input` 串行发送。已发动作不会在超时后换路径重试。
- [主控](../../internal/controller/desktop_input.go)在合并连续移动后分配序号。离散事件隔开移动，写出有序，等待回执可以并行。第二条先返回时，第一条仍占位，第三条不能提前发出。[被控端](../../internal/agent/desktop_input.go)通过单个执行队列按序调用系统输入，重查授权、取消和流身份。控制权限撤销、暂停和掉线会废弃待执行输入并清理本流按下的键鼠。Android 的异常取消不会主动完成未结束的模拟点击。
- Windows 远程桌面设置和 Android 控制抽屉提供“允许两条输入在途（实验）”。本地 WebSocket 的 `config` 顶层使用 `"metrics":true` 和 `"input_window":1` 或 `2`。对端只支持 1 时维持 1。失焦发送 `input_reset`，窗口或配置代次变更也会中断旧输入流。`desktop_stream_close` 仅清理对应流，整个桌面退出另发 `desktop_release`。
- 测试先等 `screens` 和匹配配置的首个完整帧，再发首条输入。成功开流后才有 `input_state`。首次 `queue_ms` 包含开流往返，冷启动单列。主控的 [input_ack](../../internal/controller/desktop_stream.go#L430) 含 `config_id`、`event_id`、`kind`、`ok`、`coalesced`、`ordered`、`input_window`、`input_depth` 和 `input_seq`。每次开流序号从 1 重启，兼容路径为 0。按测试会话和流分段统计。
- `input_depth` 是调度当前输入时占用的窗口槽数，包含自身和仍待连续确认的前项，不代表被控队列长度。`queue_ms` 从入队到写完，成功时的 `ack_ms` 从写完到该响应返回。两者均不能代替点击到画面更新。诊断通道繁忙时可丢样，必须另存发送计数、目标实际事件和绘制标记。

## 本地验证记录

Windows amd64，Go 1.26.4。C1、C2 分别通过全量 Go 测试和 5 个包的竞态检查，本地日志为 `dist/c1-tests.txt`、`dist/c1-race.txt`、`dist/c2-tests.txt`、`dist/c2-race.txt`。Node 分别通过 25 和 26 项。Chromium 通过桌面及移动脚本的模拟传输、完整 JPEG、标记分块、光标和过期解码检查。Android arm64 为 Go 编译验证，未安装 APK。

[场景文件](desktop-interaction-cases.json)是验收规格。下表为相应行为的本地测试入口，未自动逐条执行 JSON，也未以模拟结果替代系统事件。

| 场景 | 证据 |
|---|---|
| C01、C03 移动屏障与释放预留 | [TestInputBarriersAndReservation](../../internal/controller/desktop_timing_test.go#L76) 与 [GUI 队列测试](../../internal/gui/desktop_ws_test.go#L16) |
| C02、C06、C07、C10 逆序回执、身份、超时、窗口上限 | [主控测试](../../internal/controller/desktop_input_test.go) 使用虚拟时钟和受控回执，也覆盖失焦与开流期间中断 |
| C04、C05、C06、C08、C09 撤权、掉线、迟到关闭、取消、执行中暂停 | [被控测试](../../internal/agent/desktop_input_test.go) 使用记录型执行器，另测重复序号、释放失败时阻止接管 |
| 实际中继、主控、Windows 被控和本地 WebSocket | [回环测试](../../internal/relay/desktop_control_test.go#L247) 检查能力、完整帧、窗口与确认顺序。使用本流未按下的 Shift 松开事件，不产生系统键盘输入 |

### 复跑

在空白测试副本中检出上方基线，将独立工作树 `dist/AgentRelay-v060-C1-local-changes.zip` 或 `dist/AgentRelay-v060-C2-local-changes.zip` 的 `changes/` 下内容覆盖到副本根目录。先核对压缩包内 `manifest.json` 的基线与各文件 SHA-256。两个快照各自含 A/B 改动，无需叠加。测试结果和编译产物留在副本中。以下为 C2 命令，C1 复跑时更换输出名。

```powershell
$env:GOFLAGS = '-p=4 -mod=readonly'
$env:CGO_ENABLED = '1'
New-Item -ItemType Directory -Force dist | Out-Null
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./internal/agent ./internal/controller ./internal/desktop ./internal/gui ./internal/relay
go test -v -count=1 -run '^TestDesktopControlPermissionAndScreenshotOverRelay$' ./internal/relay
node --test internal/gui/permissions.test.cjs internal/gui/interaction.test.cjs
python scripts/interaction_webview_smoke.py
go build -o dist/AgentRelay-v060-c2.exe ./cmd/agentrelay
go build -o dist/agent-v060-c2.exe ./cmd/agent
$env:GOOS = 'android'
$env:GOARCH = 'arm64'
$env:CGO_ENABLED = '0'
go vet ./...
go build -o dist/libagentrelay-c2.so ./cmd/agent
```

本地 C2 测试文件的 SHA-256 用于追溯本轮产物。换路径或编译环境后请另记新哈希。

| 文件 | SHA-256 |
|---|---|
| `dist/AgentRelay-v060-c2.exe` | `DC869C3845D853DB34BD270A2A7D8AB882DE56BC76A0DB63D1440BC752B9C184` |
| `dist/agent-v060-c2.exe` | `F06C1BE590E70049A11459925421AD2726A35058D2AB8BA4268003B68D5CD664` |
| `dist/libagentrelay-c2.so` | `DF0CB5020249EFF377ABB4F76426D77A1679422EFDDE91FA28E3898A6CA5A8CE` |

## C 阶段历史测试提示词（已执行）

请负责 AgentRelay v0.6.0 C 阶段独立验收。只读 `D:\Work\AgentRelay-Workspace\worktrees\v0.6.0-architecture` 和本文件，使用其 dist 快照或已校验产物。所有新增脚本、配置副本、原始数据和报告放在 `D:\Work\AgentRelay-Workspace\checks\v0.6.0-c-device-bench`。不修改源码树、旧报告或日常配置，不覆盖正式安装，不提交、不推送、不发版。仅在已授权的设备及隔离测试窗口操作，结束后清理测试进程、临时连接和测试输入状态。

1. 先测 C1 快照的窗口 1，再用 C2 同一构建交错对比窗口 1 和 2。补测 v0.5.1 基准和新旧双向组合。使用上方协议步骤，确认实际窗口。连续发送成对的离散事件并观察 `input_depth=2`。逐条等确认只能验证串行行为。未观测到双请求同时在途，标明未证实。
2. 先核对 C01–C10。重点测真实拖拽、组合键、失焦、切换配置、取消、暂停、撤权、断线重连和旧流迟到。核对试验窗口的执行顺序、次数和最终按键状态。若有重复点击、卡键、乱序、撤权后执行新动作或错误拼帧，停止对应试验，保存最小复现和证据。单独标注模拟、桥接、真实 WebView 各自覆盖范围。
3. 正确性通过后，同硬件、同画面与参数，实测本地基线及目标会话 RTT 30、80、150、250 ms。只对隔离测试流量施加延迟。每组预热 10 次、正式 100 次、重复 3 轮，交错执行。分别报告冷启动、连续输入、单击到可见标记的 P50/P95，附每轮样本量、失败、超时、丢样、CPU、实际码率及完整帧比例。记录真实 RTT 和测量时钟。桥接层收到图像只能算到帧到达。缺少对应环境的项目写明未测和原因，禁止推算填补。
4. 交付 `v0.6.0-c-device-report.md`，附设备、版本、二进制哈希、运行命令、原始样本和统计脚本。分别判断 C1 能否保留、C2 是否有可复现收益、是否适合进入 D。不要用 A/B 的字节降幅或回执耗时代替点击到绘制的实测收益。

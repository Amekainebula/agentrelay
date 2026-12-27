# v0.6.0 A/B 实现与复现实验

2026-12-27 · 独立分支 `feat/v0.6.0-architecture` · 基线 `b00256c535a0cf8d6a0b6c4473642d1fd66922e6`（v0.5.1）

**结论**　同一套 Windows JPEG 差分编码器在独立光标模式下，移动指针时可以少发图像。应用跟随指针重绘时，收益会大幅缩小。没有实测公网带宽、真实应用的点击响应或物理屏显延迟，不能从以下结果推出它们的改善比例。

## 在哪里查看

- Windows 主控打开远程桌面的“帧率/码率”。安卓主控打开远程桌面抽屉。两端均有“独立光标（支持时）”开关和“交互延迟与样本”折叠面板。默认勾选，当前模式以完整帧生效后的面板为准。
- 被控端只有在 Windows 且允许操控时才声明 `cursor_v1`。界面把 `draw_cursor=true` 留作兼容值。主控收到能力且界面选择独立光标后才把实际截图请求改为 `false`。关闭时仍会收集指标，便于对照。
- Windows 在画布内显示本机指针，移出后显示最后的远端位置。手机触控板先移动本地圆点，等后续截图覆盖最新指针操作后再校正。直触、仅查看和旧版 Windows 被控沿用内嵌模式。安卓被控保留触控板定位点，其记录位置不作为原生系统指针。
- 操控仍逐条等待回执。主控在截图请求发起前记录最近收到成功回执的本地事件编号。编号不等于应用绘制完成。没有引入 C 的多请求窗口或 D 的提前抓屏。

## 数据从哪里来

| 指标 | 直接来源 | 解释与限制 |
|---|---|---|
| 会话往返 | [主控探测](../../internal/controller/desktop_timing.go)与[被控端回显](../../internal/agent/client.go) | 双方支持 `timing_v1` 才启用。主控从调用 `desktop_ping` 到匹配编号返回，包含中继和调度。上次结束至少一秒再发，超时三秒。 |
| 输入排队、确认 | [主控队列](../../internal/controller/desktop_stream.go)与[写入位置](../../internal/controller/client.go) | 排队从主控接收到入队的事件起算，至写出完成，含序列化和等待写锁。确认从写出完成到收到执行结果。排队合并以末个位置为准。失败单列，不进入成功分位数。 |
| 截图往返 | [主控截图循环](../../internal/controller/desktop_stream.go) | `capture_rpc_ms` 含完整 CaptureScreen RPC，原 `rtt_ms` 保持整毫秒。变化帧与静止帧分别统计。 |
| 被控排队、采集、差分与编码 | [被控端](../../internal/agent/client.go)、[Windows](../../internal/desktop/capture_windows.go)、[Android](../../internal/desktop/desktop_linux.go) | 排队从准备请求到执行闭包。采集从调用截图函数到缩放及可选标记结束，含锁和限速。最后一段含哈希、差分、按需 JPEG 与返回清理。单位微秒，界面转换为毫秒。 |
| 绘制排队、解码、画布提交 | [共享统计](../../android/assets/interaction.js)、[桌面入口](../../internal/gui/ui/desktop.js)、[手机入口](../../android/assets/mobile.js) | 浏览器以 `performance.now()` 记录二进制入队、开始解码、解码完成与画布提交。局部图块并行解码，统计整批耗时。安卓本地光标测量从移动处理到更新样式，无法推断系统指针或屏幕点亮时间。 |
| 点击后首帧 | 共享统计中的 `afterClick` | 从界面发送按下或点击到提交首个带对应已确认编号的变化帧。连续点击只有最新编号有独立样本，前序单列为合并。静止帧不算，5 秒未匹配、切配置或中断另计。该帧可能只是无关的动画。 |

所有持续时间都在同一端相减。各段存在重叠。在线统计保留最近 60 秒、每指标最多 8192 个观测，P50/P95 取升序第 ⌈n×p⌉ 项。新视频配置重开耗时窗口，保留近期输入失败和中断等计数。关闭流后清空内存，仅在面板留结算计数。诊断队列容量为 64，拥塞时允许丢弃计时通知，因此面板样本数只代表收到的观测。没有采集输入内容或保存真实截图。

## Windows 离线对照

[原始样本](cursor-replay-windows.json)由[回放脚本](../../scripts/cursor_replay.py)运行 [TestCursorReplay](../../internal/desktop/interaction_windows_test.go#L14) 生成。Windows 11，Go 1.26.4，amd64。样本含完整基线 SHA、CPU 标识、Go 版本、九个输入文件经 LF 归一化后的 SHA-256。这是 A/B 阶段的历史样本。C 已改动协议文件，严格复跑时请在独立的上述基线副本上覆盖 `dist/AgentRelay-v060-AB-local-changes.zip` 的 `changes/` 内容，按 `manifest.json` 校验。

每个场景使用固定 1280×720 合成画面、128 像素图块、JPEG 质量 70。每轮两组分别重置基线，预热 10 帧，再记录 100 帧。两组顺序按轮交替，连续三轮，共 2400 个正式样本，失败或缺失会中止。只切换实际的 `DrawCursor`，两组都使用当前实现。下表按每 100 个采样帧统计字节，三轮各自的字节总数相同。表中箭头表示内嵌切换为独立。

| 合成场景 | JPEG 实测字节 | 本地 WebSocket 模型字节 | 模型降幅 |
|---|---:|---:|---:|
| 画面和指针均静止 | 0 → 0 | 51,600 → 51,500 | 0.19% |
| 静态背景上移动指针 | 182,898 → 0 | 242,594 → 51,520 | 78.76% |
| 另一区域持续改变 96×64 像素 | 332,958 → 150,060 | 398,454 → 207,701 | 47.87% |
| 指针所在的整行随悬停重绘 | 852,014 → 823,333 | 912,706 → 883,739 | 3.17% |

**估算边界**　JPEG 字节取编码器实际返回的 `len(Data)`。[模型](../../internal/desktop/interaction_windows_test.go#L117)调用正式的 [Metadata](../../internal/controller/desktop_timing.go) 构建本地主控到 WebView 的 JSON，含换行。时长、码率、帧率与确认编号固定为零。每条 JSON 和非空 JPEG 分别按一帧、无掩码的 WebSocket 头计算。未计分片、请求、探测、输入、音频、TCP、TLS 或中继链路流量。静止场景的 100 字节差异来自布尔值序列化长度。模型降幅为两组总字节差除以内嵌总字节。

**时间边界**　`post_scale_ns` 从给定缩放后像素到编码函数返回，含可选标记和差分。未计屏幕采集、限速、网络和绘制。脚本逐轮输出 P50/P95，不能挑选最快一轮。静止内嵌组的 P95 在 7.13–16.92 ms 间波动，悬停重绘第三轮的 P95 从 34.14 增至 36.24 ms。本次无法确认稳定的时延收益。

## 复现

在独立工作树根目录用 PowerShell 运行。读取现有 JSON 只需 Python 3。重新生成需 Windows 与 Go 工具链，不需要手机或 IPv6。

```powershell
python scripts/cursor_replay.py --read docs/v0.6.0/cursor-replay-windows.json
python scripts/cursor_replay.py --save dist/replay-local.json
node --test internal/gui/permissions.test.cjs internal/gui/interaction.test.cjs
python scripts/interaction_webview_smoke.py
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./internal/agent ./internal/controller ./internal/desktop ./internal/gui ./internal/relay
```

对比不同运行时先检查哈希、画质和场景。相同工具链下先核对每轮 JPEG 与模型字节，再看各轮计时的离散程度。脚本输出另存到 `dist`，保留原始记录。

## A/B 阶段已验证与未验证

后续构建的复跑结果及手机实测范围见[整体验收](acceptance.md)。

- Windows 全量 Go 测试、上述五包竞态检测、Windows 与 Android arm64 的 `go vet` 和编译通过。两套 Node 测试共 25 项通过。
- [本机回环](../../internal/relay/desktop_control_test.go#L247)通过真实中继、主控和 Windows 被控，验证能力、权限、探测、首帧、图像配对和开关切换。只在内存丢弃测试图像，不注入系统键鼠。
- [Chromium 测试](../../scripts/interaction_webview_smoke.py)使用独立临时配置、实际前端绘制队列、合成 JPEG 和模拟传输。验证首帧、颜色标记局部更新、旧解码淘汰、光标校正与手机拖拽中途重配。可用环境变量 `CHROME` 指定浏览器路径。此测试不计时，不能代替 Android WebView 实机。
- 未覆盖新旧二进制的完整交叉组合、实机旋转、真实 WAN 或公网 IPv6。后续按[设计的验收矩阵](desktop-interaction.md)固定条件，对真实点击触发的唯一视觉标记做闭环测试。25% 的 P95 改善仍是待验证目标。

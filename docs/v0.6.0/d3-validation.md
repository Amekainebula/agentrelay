# v0.6.0 D3 低码率集成与复测

2026-12-27 · feat/v0.6.0-architecture · 基线 b00256c · 开发中，未合入 main

## 实现

- Windows 交互流在单帧超预算时，从该帧的原始 BGRA 重新采样到最终尺寸，统一取整、光标投影和瓦片基线。宽高均至少缩小 5 倍时采用居中的 4×4 像素均值，降低稀疏采样导致的混叠。首帧缩小和后续直接使用该尺寸走相同路径。普通截图不走此滤波。
- 控制端按 JPEG 载荷记账，保留在途预算、5 秒窗口和配置代次隔离。输入可以打断空闲等待，不能直接跳过码率等待。目标为 0 时禁用码率调节。目标值不包含协议头、音频和其他流量。
- 连续 3 张大幅变化的完整帧，每张占用超过 1/4 秒的可用画面预算、相邻不超过 750 ms 且请求至少 4 FPS 时，优先降低 JPEG 质量，每次 10，间隔至少 600 ms，最低 35。这条规则不主动降宽。首帧、增量帧和静止帧不计入连续次数。4 FPS 是调节参考值，不是保证值。
- 首次获取屏幕列表成功后，等待首份视频配置应用完成，读取配置并完成节流器重置后才发布就绪信号。普通控制事件不会代替配置。已提前发配置的客户端无需等计时器。超过 150 ms 仍无视频配置时进入单请求预览。详见 [D3 两项 P1 修复与复测](d3-p1-validation.md)。两端 WebSocket 打开就发送配置。
- 相关文件为 internal/controller/desktop_bitrate.go、desktop_stream.go、internal/desktop/capture_windows.go、android/assets/interaction.js、mobile.js 和 internal/gui/ui/desktop.js。

## 计时定义

计时以同一端的单调时钟为准。两个前端在诊断面板显示建连开始至首帧画布提交，以及每次配置发送到对应首个完整帧的三项累计耗时。

| 显示项 | 终点 |
|---|---|
| 收帧 | WebSocket 二进制图像进入绘制队列 |
| 解码完成 | 同一张有效完整帧的 JPEG 解码完成 |
| 画布提交 | 完成该帧的 Canvas 绘制调用并进入画面就绪回调 |

丢弃的帧、失败的解码、过期配置不占首帧样本。配置切换会重置该配置的首帧指标。建连到首次提交的计时只随连接重置。画布提交后仍有合成和屏幕刷新，不代表人眼看到画面的时间。

历史 Gemini D3 脚本在等待 screens 后发配置，first_frame_ms 与 t_ms 记录在 recv_frame 返回后、canvas.apply 前。旧点击匹配的 marker_bridge_decode_ms 同样使用了接收时刻。历史值只能按接收耗时解释。保留旧数据，不能据此推断解码或物理显示时间。

## 本地复现

Windows amd64，Go 1.26.4。从独立工作树执行以下命令。原始实验在工作区 checks/v0.6.0-bitrate-d3-validation。旧 D3 对照副本在 checks/codex-bitrate-d3-review/src。以下相对路径以工作树根目录为起点。

~~~powershell
$check = '../../checks/codex-d3-integration'
go test -count=1 ./...
go test -race -count=1 ./internal/desktop ./internal/controller ./internal/relay ./internal/agent
go vet ./...
node --test internal/gui/interaction.test.cjs internal/gui/permissions.test.cjs
python scripts/interaction_webview_smoke.py
python "$check/scroll_replay.py"
python "$check/test_timing.py"
~~~

全部通过。Go 中继集成用例经过本机 Windows 采集、Relay 和控制端 WebSocket，检查第一份配置的宽度与画质，并切换限速与不限速。浏览器用例为无头 Chromium、模拟传输和真实 JPEG 绘制队列。28 项 Node 测试全部通过。Windows GUI、Windows agent、Android arm64 的 Go agent 及 Linux amd64 构建通过。本节记录最初的本地验证。后续共存包实测发现两项 P1，均已修复并通过[定向复测](d3-p1-validation.md)。正式签名包升级仍待验收。

### 500 kbps 文字滚动

使用旧 D3 场景的文本和配色，离屏生成 2048×1152 的 Consolas 17 像素文字，行距 18，6 个偏移循环，125 ms 切换一次。Go overlay 仅在测试中暴露真实 Windows 编码入口，分别调用旧和新控制端调度逻辑。模拟单路 RPC 固定 70 ms，运行 60 秒，取第 10 至 60 秒的画面。该实验不含真实网络、系统抓屏、设备解码或显示耗时。复现依赖本机字体和 Pillow。输入 BGRA 哈希为 482db3c82edde10f40c3d3ddd1e27a74fd8456e5019462723b97fedb5cd6e89f。

| 起始宽度和质量 | 版本 | 稳态宽度 | FPS | 平均帧字节 | 平均画面 kbps | 最差 5 秒 kbps | 最长帧间隔 ms |
|---|---|---:|---:|---:|---:|---:|---:|
| 1280 / 60 | 原 D3 | 369 | 2.72 | 21659 | 471.31 | 485.91 | 370.47 |
| 1280 / 60 | 集成版 | 369 | 3.82 | 15342 | 468.87 | 491.09 | 261.86 |
| 1280 / 70 | 原 D3 | 369 | 2.50 | 23532 | 470.65 | 490.03 | 402.66 |
| 1280 / 70 | 集成版 | 369 | 3.82 | 15342 | 468.88 | 491.12 | 261.86 |

每 10 张稳态完整帧抽取一张解码。起始宽 1280、质量 60 的两组分别抽取 14、20 张。亮度与源区域整数均值的平均绝对误差从 27.51 降至 13.55，水平相邻像素的平均亮度差从 39.19 降至 21.38。混叠减少，边缘也会变柔。上述统计不能替代小字号可读性实测。最差 5 秒画面码率略升，两组仍低于本次目标。

### 原集成版验收交接（已执行）

原始回放输出见工作区 checks/codex-d3-integration 下的 old-scroll.txt 和 new-scroll.txt。bench-timing.patch 供 Gemini 应用到新的实验副本。first_config_rx_ms、first_config_decode_ms 和 connect_to_decode_ms 只比较匹配配置并成功解码的首张完整帧。脚本直连桥接不能测量 WebView。后续进展见[两项 P1 复测](d3-p1-validation.md)和[整体验收](acceptance.md)。

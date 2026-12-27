// Shared by the desktop WebView and the Android asset bundle. All UI times
// are local monotonic durations. No wall clocks or raw input enter the samples.
class DesktopInteraction {
  constructor({correct, recover, changed, now = () => performance.now()}) {
    this.now = now
    this.correct = correct
    this.recover = () => { this.record('recoverCount', 1); recover() }
    this.changed = changed
    this.reset()
  }

  reset() {
    this.cancelMove()
    this.config = 0
    this.connectAt = null
    this.configAt = null
    this.firstFrame = null
    this.streamFirstMs = null
    this.event = 0
    this.blocked = false
    this.failedCursor = false
    this.badCoordinates = 0
    this.serial = 0
    this.separate = false
    this.geometry = null
    this.clearWindow()
    this.invalidate()
  }

  clearWindow() {
    this.samples = new Map()
    this.clicks = new Map()
    this.lastReport = -Infinity
    this.session = null
    this.inputMode = '等待输入'
  }

  invalidate() {
    this.cancelMove()
    this.gen = 0
    this.drawn = 0
    this.pointer = 0
    this.lastAck = 0
    this.lastAckSerial = 0
    this.latest = null
    this.awaitFull = true
    this.expireClicks()
    if (this.clicks.size) this.record('interruptedClick', this.clicks.size)
    this.clicks.clear()
  }

  finish(el) {
    this.invalidate()
    const summary = this.report()
    const count = key => summary[key]?.sum || 0
    if (el) el.textContent = '已停止 · 未匹配帧 ' + count('noFrame') +
      ' · 中断点击 ' + count('interruptedClick') + ' · 输入失败 ' + count('inputError')
    this.reset()
  }

  connecting() {
    this.connectAt = this.now()
  }

  configure(want) {
    this.configAt = null
    this.firstFrame = null
    this.geometry = null
    this.blocked = true
    this.invalidate()
    const outcomes = ['interruptedClick','inputError','supersededClick','noFrame']
      .filter(k => this.samples.has(k)).map(k => [k,this.samples.get(k)])
    this.clearWindow()
    this.samples = new Map(outcomes)
    // Only the first request after persistent bad metadata is a fallback.
    // A new user configuration may try again.
    const fallback = this.failedCursor
    this.failedCursor = false
    this.badCoordinates = 0
    return {draw_cursor:true, separate_cursor:want && !fallback,
            metrics:true, config_id:++this.config}
  }

  cancelMove() {
    clearTimeout(this.timer)
    this.trailing = null
  }

  // A move lost to the rate limit must still reach the host after motion stops.
  move(send, delay) {
    this.cancelMove()
    if (delay <= 0) return send()
    this.trailing = send
    this.timer = setTimeout(() => this.flushMove(), delay)
  }

  flushMove() {
    const send = this.trailing
    this.cancelMove()
    if (send) send()
  }

  input(obj) {
    if (obj.type === 'config' && obj.config_id === this.config) {
      this.configAt = this.now() // Just before serializing and sending over this WebSocket.
      return
    }
    if (obj.type !== 'mouse' && obj.type !== 'key') return
    if (obj.op !== 'move') this.flushMove()
    obj.event_id = ++this.event
    if (obj.type !== 'mouse' || obj.x == null || obj.y == null) return
    this.pointer = obj.event_id
    if (obj.op === 'click' || obj.op === 'down') {
      this.expireClicks()
      this.clicks.set(this.pointer, this.now())
    }
  }

  expireClicks() {
    const now = this.now()
    for (const [id, at] of this.clicks) {
      if (now - at < 5000 && this.clicks.size < 512) break
      this.clicks.delete(id)
      this.record('noFrame', 1)
    }
  }

  sample(msg) {
    if ((msg.type === 'input_state' || msg.type === 'input_ack') &&
        (msg.config_id == null || msg.config_id === this.config) && msg.input_window) {
      this.inputMode = msg.ordered ? '有序输入 · 窗口 '+msg.input_window : '兼容输入 · 窗口 1'
    }
    if (msg.type === 'input_cancelled') {
      this.record('cancelled',1)
    } else if (msg.type === 'desktop_probe') {
      this.session = msg.session_rtt_ms ?? null
      this.record(this.session == null ? 'probeError' : 'session', this.session ?? 1)
    } else if (msg.type === 'input_ack') {
      if (msg.config_id != null && msg.config_id !== this.config) return
      if (msg.coalesced) this.record('merged', msg.coalesced)
      if (!msg.ok) {
        this.record('inputError', 1)
        this.clicks.delete(msg.event_id)
        if (this.pointer === msg.event_id) this.pointer = 0
        return
      }
      if (msg.event_id === this.pointer) {
        this.lastAck = msg.event_id
        this.lastAckSerial = this.serial
      }
      this.record(msg.kind+'Queue', msg.queue_ms)
      this.record(msg.kind+'Ack', msg.ack_ms)
    }
  }

  // A changed frame is actionable only once its matching pixels are drawn.
  // An unchanged frame can update the cursor immediately on a valid baseline.
  receive(meta) {
    if (meta.config_id != null && meta.config_id !== this.config) return false
    if (meta.cfg_gen != null && meta.cfg_gen < this.gen) return false
    const rect = meta.capture_rect
    if (rect) {
      const shape = [rect.left, rect.top, rect.width, rect.height, meta.dpi_scale, meta.display_id].join('/')
      if (this.geometry && shape !== this.geometry && meta.config_id != null) {
        this.geometry = shape
        this.changed()
        return false
      }
      this.geometry = shape
    }
    if (meta.cfg_gen > this.gen) {
      if (this.gen) {
        this.invalidate()
        this.correct(null)
      }
      this.gen = meta.cfg_gen
    }
    meta.serial = ++this.serial
    const metric = name => meta.unchanged ? name + 'Idle' : name
    this.record(metric('rpc'), meta.capture_rpc_ms ?? meta.rtt_ms)
    if (!meta.unchanged) this.record('fullFrameRatio', meta.incremental ? 0 : 1)
    this.record('bytes', meta.bytes)
    const t = meta.target_timing
    if (t) {
      this.record(metric('targetQueue'), t.queue_us / 1000)
      this.record(metric('capture'), t.capture_us / 1000)
      this.record(metric('encode'), t.encode_us / 1000)
    }
    this.expireClicks()
    if (meta.unchanged) {
      this.latest = meta
      if (!this.awaitFull && meta.frame_id === this.drawn) this.sync(meta)
    }
    return true
  }

  current(meta) {
    return !!meta && (meta.config_id == null || meta.config_id === this.config) &&
      (meta.cfg_gen == null || meta.cfg_gen === this.gen)
  }

  begin(meta) {
    if (!this.current(meta)) return false
    if (meta.incremental && (this.awaitFull ||
        (meta.base_frame_id != null && meta.base_frame_id !== this.drawn))) {
      this.recover()
      return false
    }
    meta.decodeStart = this.now()
    this.record('uiQueue', meta.decodeStart - meta.received)
    return true
  }

  decoded(meta) {
    if (!this.current(meta)) return false
    meta.drawStart = this.now()
    this.record('decode', meta.drawStart - meta.decodeStart)
  }

  painted(meta) {
    if (!this.current(meta)) return false
    this.expireClicks()
    const now = this.now()
    this.record('draw', now - meta.drawStart)
    // Commit all milestones together. A discarded/failed decode must not be
    // paired with a later successful frame. Canvas submission is not scanout.
    if (!this.firstFrame && this.configAt != null && !meta.incremental && !meta.unchanged &&
        this.configAt <= meta.received && meta.received <= meta.decodeStart &&
        meta.decodeStart <= meta.drawStart && meta.drawStart <= now) {
      this.firstFrame = {
        configID:this.config, frameID:meta.frame_id,
        receiveMs:meta.received - this.configAt,
        decodeMs:meta.drawStart - this.configAt,
        canvasMs:now - this.configAt
      }
      if (this.streamFirstMs == null && this.connectAt != null) this.streamFirstMs = now - this.connectAt
      this.lastReport = -Infinity
    }
    this.drawn = meta.frame_id
    if (!meta.incremental) {
      this.awaitFull = false
      this.blocked = false
      this.separate = !!meta.separate_cursor
    }
    // No claim of visual causality. Only a changed, painted frame whose
    // capture RPC began after the click acknowledgement qualifies.
    const id = meta.confirmed_click
    // With only a high watermark, earlier clicks have no individual frame.
    for (const pending of this.clicks.keys()) {
      if (!(pending < id)) break
      this.record('supersededClick', 1)
      this.clicks.delete(pending)
    }
    if (this.clicks.has(id)) {
      this.record('afterClick', now - this.clicks.get(id))
      this.clicks.delete(id)
    }
    this.sync(this.latest && this.latest.frame_id === this.drawn ? this.latest : meta)
    if (this.latest && this.latest.frame_id <= this.drawn) this.latest = null
  }

  sync(meta) {
    if (!this.separate) return this.correct(null)
    const x = meta.cursor_image_x, y = meta.cursor_image_y
    if (typeof meta.cursor_in_image !== 'boolean' ||
        (meta.cursor_in_image && (!Number.isInteger(x) || !Number.isInteger(y) ||
         x < 0 || y < 0 || x >= meta.image_width || y >= meta.image_height))) {
      if (++this.badCoordinates >= 3 && !this.failedCursor) {
        this.failedCursor = true
        this.changed()
      }
      return
    }
    this.badCoordinates = 0
    if (this.trailing) return
    if (this.pointer) {
      // Current Go controllers always attach confirmed_pointer, even on serial
      // input. For older metadata only accept frames received after the ACK.
      if (meta.confirmed_pointer == null) {
        if (this.lastAck !== this.pointer || !(meta.serial > this.lastAckSerial)) return
      } else if (meta.confirmed_pointer < this.pointer) return
    }
    this.correct(meta.cursor_in_image ? {x, y} : null)
  }

  record(name, value) {
    if (value == null) return
    if (!Number.isFinite(value) || value < 0) return this.record('invalidSample', 1)
    let list = this.samples.get(name)
    if (!list) this.samples.set(name, list = [])
    const now = this.now()
    list.push([now, value])
    while (list.length > 8192 || list[0][0] < now - 60000) list.shift()
  }

  report() {
    this.expireClicks()
    const cutoff = this.now() - 60000
    const result = {}
    for (const [key, list] of this.samples) {
      const sorted = list.filter(([t]) => t >= cutoff).map(([,v]) => v).sort((a,b) => a-b)
      const n = sorted.length
      if (n) result[key] = {n, p50:sorted[Math.ceil(n*.5)-1],
        p95:sorted[Math.ceil(n*.95)-1], sum:sorted.reduce((a,b) => a+b, 0)}
    }
    return result
  }

  render(el) {
    if (!el || this.now() - this.lastReport < 1000) return
    this.lastReport = this.now()
    const data = this.report()
    const rows = {session:'会话往返',rpc:'变化帧往返',targetQueue:'被控排队',capture:'采集含限速',
      encode:'差分与编码',rpcIdle:'静止帧往返',encodeIdle:'静止帧差分',moveQueue:'移动排队',moveAck:'移动确认',mouseQueue:'鼠标排队',
      mouseAck:'鼠标确认',keyQueue:'键盘排队',keyAck:'键盘确认',uiQueue:'绘制排队',
      decode:'解码',draw:'画布提交',localCursor:'本地光标提交',afterClick:'点击后首帧*'}
    const lines = [this.separate ? '独立光标' : '原有光标模式', this.inputMode, '近 60 秒 · P50 / P95 ms · 样本数']
    const first = this.firstFrame
    if (first) {
      const times = [first.receiveMs,first.decodeMs,first.canvasMs].map(x=>x.toFixed(1)).join(' / ')
      const startup = this.streamFirstMs == null ? [] : ['建连开始至首帧画布提交 '+this.streamFirstMs.toFixed(1)+' ms']
      lines.splice(2,0,...startup,'配置 #'+first.configID+' 首帧 #'+first.frameID+' · 从发送配置起',
        '收帧 / 解码完成 / 画布提交 '+times+' ms','画布提交不含屏幕显示耗时')
    }
    for (const [k, label] of Object.entries(rows)) {
      const s = data[k]
      lines.push(label+'  '+(s ? s.p50.toFixed(1)+' / '+s.p95.toFixed(1)+' · '+s.n : '—'))
    }
    const ratio = data.fullFrameRatio
    lines.push('变化帧中完整帧占比 '+(ratio ? (100*ratio.sum/ratio.n).toFixed(1)+'%' : '—'),
      '基线恢复 '+(data.recoverCount?.n || 0)+' · 无效值 '+(data.invalidSample?.n || 0),
      '合并点击 '+(data.supersededClick?.n || 0)+' · 中断 '+(data.interruptedClick?.sum || 0),
      '图像载荷 '+((data.bytes?.sum || 0)/1024).toFixed(1)+' KiB',
      '旧配置取消 '+(data.cancelled?.n || 0),
      '合并移动 '+(data.merged?.sum || 0)+' · 输入失败 '+(data.inputError?.n || 0),
      '探测失败 '+(data.probeError?.n || 0)+' · 未匹配帧 '+(data.noFrame?.n || 0),
      '* 按下确认后发起截图并提交变化帧，未验证应用重绘。')
    el.textContent = lines.join('\n')
  }
}

const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const vm = require('node:vm')
const source = fs.readFileSync('android/assets/interaction.js','utf8')
const Interaction = vm.runInNewContext(source+'\nDesktopInteraction', {setTimeout, clearTimeout})

function setup() {
  const points = [], recoveries = []
  let now = 0
  const ui = new Interaction({
    now: () => now,
    correct: p => points.push(p && [p.x,p.y]),
    recover: () => recoveries.push('full'),
    changed: () => ui.configure(true)
  })
  ui.configure(true)
  const frame = {
    config_id:1, cfg_gen:2, frame_id:1, cursor_image_x:0,cursor_image_y:1,
    cursor_in_image:true,separate_cursor:true,image_width:640,image_height:360
  }
  const draw = m => {
    assert.ok(ui.receive(m))
    m.received=now
    now+=2
    assert.ok(ui.begin(m))
    now+=3
    ui.decoded(m)
    now+=1
    ui.painted(m)
  }
  return {ui,points,frame,draw,recoveries,advance:n=>{now+=n}}
}

test('A01/A02 legacy screenshot times stay distinct from session and UI durations',()=>{
  const {ui,draw}=setup()
  draw({rtt_ms:130})
  assert.equal(ui.report().session,undefined)
  ui.sample({type:'desktop_probe',session_rtt_ms:40})
  draw({capture_rpc_ms:130.9,rtt_ms:130,target_timing:{queue_us:2300,capture_us:14100,encode_us:7600}})
  const stats=ui.report()
  for(const [name,ms] of Object.entries({rpc:130.9,session:40,targetQueue:2.3,capture:14.1,
    encode:7.6,uiQueue:2,decode:3,draw:1})) assert.equal(stats[name].p95,ms)
  assert.equal(ui.separate,false)
  assert.equal(ui.blocked,false)
})

test('rolling statistics use nearest rank, exclude errors and expire on reset',()=>{
  const {ui,advance}=setup()
  for(let i=1;i<=100;i++)ui.sample({type:'input_ack',kind:'key',ok:true,ack_ms:i})
  ui.sample({type:'input_ack',kind:'key',ok:false})
  ui.sample({type:'desktop_probe'})
  ui.sample({type:'input_ack',kind:'key',ok:true,config_id:0,ack_ms:999})
  const stats=ui.report()
  assert.equal(stats.keyAck.n,100)
  assert.equal(stats.keyAck.p50,50)
  assert.equal(stats.keyAck.p95,95)
  assert.equal(stats.inputError.n,1)
  assert.equal(stats.probeError.n,1)
  advance(60001)
  assert.equal(Object.keys(ui.report()).length,0)
  ui.record('rpc',2); ui.reset()
  assert.equal(ui.samples.size,0)
})

test('B01/B02 cursor stays local until a capture started after the newest move',()=>{
  const {ui,frame,draw,points}=setup()
  draw(frame)
  const move=()=>ui.input({type:'mouse',op:'move',x:15,y:3})
  move();move()
  ui.receive({...frame,unchanged:true,confirmed_pointer:1,cursor_image_x:20})
  assert.deepEqual(points,[[0,1]])
  ui.receive({...frame,unchanged:true,confirmed_pointer:2,cursor_image_y:0})
  assert.deepEqual(points,[[0,1],[0,0]])
  assert.equal(ui.report().draw.n,1)
  ui.receive({...frame,unchanged:true,confirmed_pointer:2,cursor_in_image:false})
  assert.equal(points.at(-1),null)
})

test('B03 configuration, rotation and delayed decoder invalidate previous work',()=>{
  const {ui,frame,draw,points}=setup()
  draw(frame)
  const stale={...frame,frame_id:2}
  assert.ok(ui.begin(stale))
  ui.move(()=>assert.fail('old position sent'),100)
  ui.configure(true)
  assert.equal(ui.current(stale),false)
  assert.equal(ui.receive(stale),false)
  assert.equal(ui.trailing,null)
  const fresh={...frame,config_id:2,cfg_gen:3,capture_rect:{width:640,height:360}}
  draw(fresh)
  assert.equal(ui.receive({...fresh,dpi_scale:1.5}),false)
  assert.equal(ui.blocked,true)
  assert.equal(points.length,2)
})

test('B04/B05 fallback, full-frame transition, delayed unchanged message and broken baseline',()=>{
  const {ui,frame,draw,points,recoveries}=setup()
  draw({...frame,separate_cursor:false})
  assert.equal(points.at(-1),null)
  const m={...frame,cfg_gen:3,frame_id:5}
  ui.receive(m)
  assert.ok(ui.begin(m))
  ui.receive({...m,unchanged:true,cursor_image_x:44})
  assert.equal(ui.separate,false)
  ui.decoded(m);ui.painted(m)
  assert.deepEqual(points.at(-1),[44,1])
  assert.equal(ui.begin({...m,incremental:true,base_frame_id:4}),false)
  assert.deepEqual(recoveries,['full'])
  ui.receive({...m,unchanged:true,cursor_image_x:640})
  assert.equal(ui.failedCursor,false)
  ui.receive({...m,unchanged:true,cursor_image_x:640})
  ui.receive({...m,unchanged:true,cursor_image_x:640})
  assert.equal(ui.config,2)
  assert.equal(ui.configure(true).separate_cursor,true)
})

test('coalescing flushes the last position before a button event, without stale correction',()=>{
  const {ui,points,frame,draw}=setup()
  draw(frame)
  const sent=[]
  ui.move(()=>assert.fail('sent superseded move'),50)
  ui.move(()=>{const m={type:'mouse',op:'move',x:0,y:5};ui.input(m);sent.push(m.event_id)},50)
  ui.receive({...frame,unchanged:true,cursor_image_x:80})
  assert.equal(points.length,1)
  const down={type:'mouse',op:'down',x:0,y:5}
  ui.input(down)
  assert.deepEqual(sent,[1])
  assert.equal(down.event_id,2)
  ui.flushMove()
  assert.equal(sent.length,1)
})

test('the click proxy counts only a changed frame captured after confirmation',()=>{
  const {ui,frame,draw,advance}=setup()
  draw(frame)
  const click=()=>ui.input({type:'mouse',op:'click',x:1,y:1})
  click()
  draw({...frame,confirmed_click:0})
  ui.receive({...frame,confirmed_click:1,unchanged:true})
  assert.equal(ui.report().afterClick,undefined)
  advance(80)
  draw({...frame,confirmed_click:1,frame_id:2})
  draw({...frame,confirmed_click:1,frame_id:3})
  assert.equal(ui.report().afterClick.n,1)
  assert.equal(ui.report().afterClick.p50,92)
  click();advance(5001);ui.receive(frame)
  assert.equal(ui.report().noFrame.n,1)
})

for (const mobile of [true,false]) {
  const prefix=mobile?'rm':'rd', root=mobile?'android/assets/':'internal/gui/ui/'
  const file=mobile?'mobile.js':'desktop.js'
  test(root+'WebView loads shared script before binding, opts out in view-only mode',()=>{
    const html=fs.readFileSync(root+'index.html','utf8')
    const src=fs.readFileSync(root+file,'utf8')
    assert.ok(html.includes('src="interaction.js"') && html.indexOf('interaction.js')<html.indexOf(file))
    assert.ok(html.includes('id="'+prefix+'Pipeline" onchange='))
    for(const id of ['Timing','Separate','Pipeline'])assert.ok(html.includes('id="'+prefix+id+'"'))
    const get=()=>({value:'0',checked:true})
    const messages=[]
    const socket={readyState:1,send:v=>messages.push(JSON.parse(v))}
    const ctx=vm.createContext({clearTimeout,setTimeout,performance,ui:get,mobile:get,WebSocket:{OPEN:1},
      rdWS:socket,rmWS:socket,rdReleaseHeldInputs(){},rmReleaseDragLock(){},rmReleaseHardwareInputs(){},
      rdIsStreaming:()=>true,rdStreamCfg:{},rmStreamCfg:{},rdCanvasTool:'control',rmTouchMode:'trackpad',
      state:{controller:{target:{os:'windows'}}},rmTargetOS:'windows',rmDesktopViewOnly:false,rdControlMode:true,rmControlMode:true})
    const begin=src.indexOf('const '+prefix+'Interaction')
    const end=src.indexOf('\n}',src.indexOf('function '+prefix+'Send(',begin))
    const cfg=src.indexOf('function '+prefix+'ApplyConfig(')
    vm.runInContext(source+'\n'+src.slice(begin,end+2)+'\n'+src.slice(cfg,src.indexOf('\n}',cfg)+2),ctx)
    ctx[prefix+'ApplyConfig']()
    assert.equal(messages[0].separate_cursor,true)
    assert.equal(messages[0].draw_cursor,true)
    assert.equal(messages[0].metrics,true)
    assert.equal(messages[0].input_window,2)
    ctx[prefix+'ControlMode']=false
    ctx[prefix+'ApplyConfig']()
    assert.equal(messages[1].separate_cursor,false)
    assert.equal(messages[1].input_window,1)
    if(mobile){
      ctx.rmControlMode=true;ctx.rmTouchMode='direct';ctx.rmApplyConfig()
      assert.equal(messages[2].separate_cursor,false)
      ctx.rmTouchMode='trackpad';ctx.rmTargetOS='android';ctx.rmApplyConfig()
      assert.equal(messages[3].separate_cursor,false)
    } else {
      ctx.rdControlMode=true;ctx.state.controller.sys_info={desktop_view_only:true}
      ctx.rdApplyConfig()
      assert.equal(ctx.rdControlMode,false)
      assert.equal(messages[2].separate_cursor,false)
    }
  })
}

test('stale asynchronous callbacks cannot revive a cleared baseline or send a trailing move',()=>{
  const {ui,frame,draw,points}=setup()
  draw(frame)
  const stale={...frame,frame_id:2}
  assert.ok(ui.begin(stale))
  ui.move(()=>assert.fail('stale move'),50)
  ui.receive({...frame,cfg_gen:3,frame_id:3})
  assert.equal(ui.trailing,null)
  assert.equal(ui.decoded(stale),false)
  assert.equal(ui.painted(stale),false)
  assert.equal(ui.awaitFull,true)
  assert.equal(ui.drawn,0)
  assert.equal(points.at(-1),null)
})

test('failures, interrupted clicks, superseded clicks and timeouts stay outside success quantiles',()=>{
  const {ui,frame,draw,advance}=setup()
  draw(frame)
  for(const ok of [true,false]) for(let i=0;i<50;i++)
    ui.sample({type:'input_ack',kind:'mouse',ok,ack_ms:ok?100:2,queue_ms:ok?40:1})
  const click=()=>ui.input({type:'mouse',op:'click',x:1,y:1})
  click();click();draw({...frame,confirmed_click:2})
  click();advance(5001)
  const stats=ui.report()
  assert.equal(stats.mouseAck.p50,100)
  assert.equal(stats.mouseQueue.p50,40)
  assert.equal(stats.inputError.n,50)
  assert.equal(stats.afterClick.n,1)
  assert.equal(stats.supersededClick.n,1)
  assert.equal(stats.noFrame.n,1)
  click();ui.configure(false)
  assert.equal(ui.report().interruptedClick.sum,1)
  const el={};click();ui.finish(el)
  assert.match(el.textContent,/中断点击 2/)
  assert.equal(ui.samples.size,0)
})

test('unchanged frames do not lower changed-frame quantiles',()=>{
  const {ui,frame}=setup()
  for(let i=0;i<100;i++){
    const idle=i<90
    ui.receive({...frame,unchanged:idle,incremental:i>90,capture_rpc_ms:idle?1:40,
      target_timing:{capture_us:1000,queue_us:20,encode_us:idle?50:25000}})
  }
  ui.record('decode',NaN)
  const stats=ui.report()
  assert.equal(stats.encode.p50,25)
  assert.equal(stats.rpc.p50,40)
  assert.equal(stats.encodeIdle.p50,0.05)
  assert.equal(stats.rpcIdle.n,90)
  assert.equal(stats.fullFrameRatio.sum,1)
  assert.equal(stats.fullFrameRatio.n,10)
  assert.equal(stats.invalidSample.n,1)
})

test('a serial fallback without a watermark requires new metadata after the matching ack',()=>{
  const {ui,points,frame,draw}=setup()
  draw(frame)
  ui.input({type:'mouse',op:'move',x:100,y:1})
  const before={...frame,frame_id:2,cursor_image_x:1}
  ui.receive(before);ui.begin(before)
  ui.sample({type:'input_ack',kind:'move',ok:true,event_id:1})
  ui.decoded(before);ui.painted(before)
  assert.equal(points.length,1)
  ui.receive({...before,unchanged:true,cursor_image_x:101})
  assert.deepEqual(points.at(-1),[101,1])
})

test('metadata received during back-to-back decodes is retained for its own baseline',()=>{
  const {ui,frame,points}=setup()
  const next={...frame,frame_id:2,incremental:true,base_frame_id:1,cursor_image_x:11}
  ui.receive(frame);ui.begin(frame)
  ui.receive(next)
  ui.receive({...next,unchanged:true,cursor_image_x:22})
  ui.decoded(frame);ui.painted(frame)
  ui.begin(next);ui.decoded(next);ui.painted(next)
  assert.deepEqual(points,[[0,1],[22,1]])
})

test('diagnostics show only the effective negotiated input window',()=>{
  const {ui}=setup()
  ui.sample({type:'input_state',ordered:true,input_window:2,config_id:1})
  assert.match(ui.inputMode,/窗口 2/)
  ui.configure(false)
  ui.sample({type:'input_state',ordered:true,input_window:2,config_id:1})
  assert.equal(ui.inputMode,'等待输入')
  ui.sample({type:'input_ack',config_id:2,ordered:false,input_window:1,kind:'move',ok:true})
  assert.equal(ui.inputMode,'兼容输入 · 窗口 1')
})

test('WebView2 reveal waits for content and ignores hidden or superseded frames', () => {
  const html = fs.readFileSync('internal/gui/ui/index.html', 'utf8')
  const messages = [], queue = []
  let painted = false, now = 0
  const ctx = {
    document: {hidden: true},
    window: {chrome: {webview: {postMessage: msg => messages.push(msg)}}},
    performance: {
      now: () => now,
      getEntriesByName: name => painted && name === 'first-contentful-paint' ? [{}] : []
    },
    requestAnimationFrame: fn => queue.push(fn)
  }
  const frame = () => queue.splice(0).forEach(fn => fn())
  vm.runInNewContext(html.slice(html.indexOf('let uiReadySent'), html.indexOf('function render(next)')), ctx)
  ctx.notifyNativeUIReady()
  ctx.notifyNativeUIReady()
  assert.deepEqual(messages, ['ui_ready'])
  ctx.document.hidden = false
  ctx.window.notifyNativePaintReady(1)
  frame()
  frame()
  assert.equal(messages.length, 1)
  painted = true
  frame()
  frame()
  ctx.document.hidden = true
  frame()
  assert.equal(messages.length, 1)
  ctx.document.hidden = false
  ctx.window.notifyNativePaintReady(2)
  frame()
  ctx.window.notifyNativePaintReady(3)
  frame()
  assert.equal(messages.length, 1)
  frame()
  assert.deepEqual(messages, ['ui_ready', 'paint_ready:3'])
  painted = false
  ctx.window.notifyNativePaintReady(4)
  now = 5100
  frame()
  assert.equal(queue.length, 0)
  assert.equal(messages.length, 2)
})

test('first frame uses one submitted full frame, with separate receive, decode and canvas milestones',()=>{
  const {ui,frame,advance,draw}=setup()
  ui.connecting()
  advance(40)
  ui.input({type:'config',config_id:1})
  advance(10)
  const failed={...frame,received:50}
  ui.receive(failed)
  ui.begin(failed)
  advance(11)
  assert.equal(ui.firstFrame,null)
  draw({...frame,frame_id:2})
  const first=ui.firstFrame
  assert.deepEqual({...first},{configID:1,frameID:2,receiveMs:21,decodeMs:26,canvasMs:27})
  assert.equal(ui.streamFirstMs,67)
  draw({...frame,frame_id:3})
  assert.equal(ui.firstFrame,first)
  const config=ui.configure(true)
  ui.input({type:'config',...config})
  assert.equal(ui.painted(failed),false)
  assert.equal(ui.firstFrame,null)
  advance(101)
  draw({...frame,config_id:2,frame_id:4})
  assert.equal(ui.firstFrame.canvasMs,107)
  assert.equal(ui.streamFirstMs,67)
  ui.reset()
  assert.equal(ui.firstFrame,null)
  assert.equal(ui.streamFirstMs,null)
})

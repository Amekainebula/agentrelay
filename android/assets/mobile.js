const paths={
 menu:'M3 5h18M3 12h18M3 19h18',
 home:'M2 11 12 3l10 8M5 9v12h5v-7h4v7h5V9',
 devices:'M4 4h16q2 0 2 2v10q0 2-2 2H4q-2 0-2-2V6q0-2 2-2ZM12 18v3m-5 0h10',
 desktop:'M3 5q0-2 2-2h14q2 0 2 2v10q0 2-2 2H5q-2 0-2-2ZM9 21h6m-3-4v4m-2-11 5 2-2.2.8-.8 2.2Z',
 files:'M2 6q0-2 2-2h6l3 3h7q2 0 2 2v9q0 2-2 2H4q-2 0-2-2Z',
 exec:'M4 4h16q2 0 2 2v12q0 2-2 2H4q-2 0-2-2V6q0-2 2-2ZM6 9l3 3-3 3m6 0h5',
 transfers:'M3 7h17l-4-4m5 14H4l4 4',
 mcp:'M7 5h10q2 0 2 2v10q0 2-2 2H7q-2 0-2-2V7q0-2 2-2ZM9 9h6v6H9ZM9 2v3m6-3v3m-6 14v3m6-3v3M2 9h3m-3 6h3m14-6h3m-3 6h3',
 settings:'M9 3l1-2h4l1 3 3 1 3 1 1 4-2 2 2 3-2 4-3-1-2 2-1 3h-4l-1-3-3-2-3 1-1-4 2-3-2-3 2-4 3 1ZM16 12a4 4 0 1 0-8 0 4 4 0 0 0 8 0',
 copy:'M9 8h11q1 0 1 1v12H9q-1 0-1-1V9q0-1 1-1ZM4 16H3V3h13v1',
 eye:'M2 12Q12-3 22 12 12 27 2 12ZM15 12a3 3 0 1 0-6 0 3 3 0 0 0 6 0',
 refresh:'M20 5v6h-6m6-1a8.5 8.5 0 1 0 0 5',
 paste:'M8 5H5v17h14V5h-3M8 3h8v4H8Z',
 sliders:'M3 7h6m4 0h8M3 17h10m4 0h4M9 5h4v4H9Zm4 10h4v4h-4Z',
 upload:'M12 16V3m-5 5 5-5 5 5M3 16v5h18v-5',
 download:'M12 3v13m-5-5 5 5 5-5M3 16v5h18v-5',
 new:'M2 5h8l3 3h9v12H2Zm10 6v6m-3-3h6',
 up:'M12 21V3m-7 7 7-7 7 7',
 phone:'M7 2h10q2 0 2 2v16q0 2-2 2H7q-2 0-2-2V4q0-2 2-2ZM11 19h2',
 file:'M5 2h9l5 5v15H5ZM14 2v6h5M9 12h6m-6 4h5',
 pause:'M8 5v14m8-14v14',play:'M7 4v16l12-8Z',
 shield:'M12 2 3 6v6q1 6 9 10 8-4 9-10V6ZM8 12l3 3 5-6',
 signal:'M4 20v-4m5 4v-8m5 8V8m5 12V4',
 check:'M21 12a9 9 0 1 0-18 0 9 9 0 1 0 18 0M8 12l3 3 5-6',
 more:'M5 12h.2m6.7 0h.2m6.7 0h.2'
}
function glyph(key){
 return '<svg class="ico" aria-hidden="true" viewBox="0 0 24 24" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" fill="none"><path d="'+paths[key]+'"/></svg>'
}
for(const el of document.querySelectorAll('[data-icon]')){
 el.innerHTML=glyph(el.dataset.icon)
 if(el.title)el.setAttribute('aria-label',el.title)
}

const mobile=id=>document.getElementById(id)
let revealed='',direction='',speedSamples=new Map()
function mobilePage(page){
 for(const btn of document.querySelectorAll('[data-tab]')){
  const match=btn.dataset.tab===page
  btn.classList.toggle('active',match)
  mobile(btn.dataset.tab).classList.toggle('hidden',!match)
 }
 revealed=''
 paintCode()
 window.scrollTo(0,0)
 if(page==='settings')scrollBottom()
 if(page==='remote')rmOnEnterTab()
 else rmOnLeaveTab()
}
function openSecurity(){
 mobilePage('settings')
 mobile('settingsBody').classList.remove('hidden')
 mobile('settingsToggleTxt').textContent='收起'
}
function setAppearance(mode){
 AndroidBridge.setTheme(mode)
 cur.theme=mode
 applyAppearance()
}
function applyAppearance(){
 const mode=cur.theme||'system'
 const night=cur.system_dark??matchMedia('(prefers-color-scheme: dark)').matches
 document.documentElement.dataset.theme=(mode==='dark'||mode==='system'&&night)?'dark':'light'
 mobile('theme').value=mode
}
function paintCode(){
 if(!cur.ready||revealed!==cur.access_code)revealed=''
 mobile('devCode').textContent=revealed||'•••• ••••'
 mobile('reveal').title=revealed?'隐藏验证码':'显示验证码'
 mobile('reveal').setAttribute('aria-label',mobile('reveal').title)
}
function showCode(){
 revealed=revealed?'':cur.access_code
 paintCode()
}
document.addEventListener('visibilitychange',()=>{revealed='';paintCode()})
function copyAllInfo(){
 if(cur.ready&&cur.running)AndroidBridge.copyText('识别码：'+cur.device_id+'\n验证码：'+cur.access_code,'已复制配对信息，请仅发送给可信设备')
}
async function toggleApproval(){
 if(toggleBusy)return
 const required=!(cur.require_confirm??cur.settings.require_confirm)
 if(!await appConfirm(required?'开启连接确认？':'关闭连接确认？',
  (required?'每次连接都需要你允许。':'持有识别码和验证码的设备将可直接连接。')+(cur.running?'更改会重启服务并断开当前连接。':'')))return
 AndroidBridge.setConfirmation(required)
 mobile('confirm').checked=required
 if(cur.running){
  toggleBusy=true
  AndroidBridge.stopService()
  setTimeout(()=>{AndroidBridge.startService();toggleBusy=false;poll()},500)
 }else poll()
}
function paintMobile(ready){
 applyAppearance()
 paintCode()
 const s=cur.settings||{}
 const read=cur.read_only??s.read_only
 const file=cur.files_only??(!s.allow_exec||!!s.root_dir)
 const scope=read?'只读访问':file?'仅文件管理':'完整控制'
 mobile('kindCode').textContent=(s.has_static_code||s.static_code)?'固定验证码':'临时验证码'
 mobile('reveal').disabled=mobile('copyAll').disabled=!ready
 mobile('model').textContent=cur.model||'Android'
 mobile('mode').textContent=mobile('scopeTitle').textContent=scope
 mobile('scopeText').textContent=read?'可查看、下载文件，不能修改或删除':'可查看、上传、下载、修改和删除文件'
 mobile('execText').textContent=read||file?'无法执行命令':'可执行系统命令'
 mobile('requireLocal').setAttribute('aria-checked',String(cur.require_confirm??s.require_confirm??true))
 mobile('peerName').textContent=cur.paired?'已连接 '+cur.paired:'当前未连接电脑'
 mobile('dirName').textContent=s.default_dir||'/sdcard/Download'
 const seconds=Math.ceil((cur.confirm_until-Date.now())/1000)
 const visible=!!(ready&&cur.pending_confirm&&seconds>0)
 mobile('confirmBox').classList.toggle('hidden',!visible)
 for(const el of document.querySelectorAll('header,main,nav'))el.inert=visible
 if(visible){
  mobile('confirmText').textContent=cur.pending_confirm
  mobile('timer').textContent='剩余 '+seconds+' 秒'
  mobile('accept').disabled=!seconds
  revealed=''
  paintCode()
 }
 renderActive(ready?cur.active_transfers||[]:[])
}
function chooseFilter(el,dir){
 direction=dir
 for(const b of document.querySelectorAll('.segments button'))b.classList.toggle('active',el===b)
 renderTransfers(cur.transfers)
 renderActive(cur.active_transfers||[])
}
function typeIcon(name){
 const ext=(/\.([a-z0-9]{1,4})$/i.exec(name)||[])[1]?.toUpperCase()||''
 const kind=/^(ZIP|7Z|RAR|APK)$/.test(ext)?'zip':ext==='PDF'?'pdf':/^(PNG|WEBP|JPG|JPEG)$/.test(ext)?'image':'doc'
 return '<i class="doc '+kind+'">'+ext.slice(0,3)+'</i>'
}
function renderTransfers(list){
 const items=list||[]
 const key=direction+JSON.stringify(items)
 if(lastTxKey===key)return
 lastTxKey=key
 mobile('txList').innerHTML=items.map((t,i)=>{
  if(direction&&direction!==t.dir)return ''
  const result=t.deleted?(t.delete_mode||'已删除'):t.verified?'已校验':t.completed?'已完成':'历史记录'
  return `<div class="line history">${typeIcon(t.name)}<div class="grow"><b>${esc(t.name)}</b><small>${t.dir==='recv'?'接收':'发送'} · ${esc(fmtSize(t.size)||'大小未知')} · ${esc(t.time)}</small></div><button class="copy-path" onclick="copyTxPath(${i})">${!t.deleted&&t.completed?glyph('check'):''}${esc(result)}<small>复制路径</small></button></div>`
 }).join('')||'<div class="tx-empty">暂无传输记录</div>'
}
function pauseMobile(i){
 const task=cur.active_transfers[i]
 if(task)AndroidBridge.pauseTransfer(task.id,!task.paused)
}
function renderActive(tasks){
 const now=performance.now()
 for(const id of speedSamples.keys())if(!tasks.some(t=>t.id===id))speedSamples.delete(id)
 const rows=tasks.map((t,i)=>{
  if(direction&&direction!==t.dir)return ''
  const prev=speedSamples.get(t.id)
  let speed=prev?.speed||0
  if(!prev||now-prev.time>=500){
   speed=prev&&!t.paused?Math.max(0,(t.bytes-prev.bytes)*1000/(now-prev.time)):0
   speedSamples.set(t.id,{time:now,bytes:t.bytes,speed})
  }
  const percent=t.size?Math.min(100,Math.floor(t.bytes*100/t.size)):0
  const status=t.paused?'已暂停，最长 60 秒后自动继续':speed?fmtSize(speed)+'/s · 剩余约 '+Math.ceil((t.size-t.bytes)/speed)+' 秒':'等待数据'
  return `<div class="card line running">${typeIcon(t.name)}<div class="grow"><b>${esc(t.name)}</b><small>${t.dir==='recv'?'接收':'发送'}</small><progress max="100" value="${percent}"></progress><small>${fmtSize(t.bytes)} / ${fmtSize(t.size)} · ${percent}%</small><small>${status}</small></div><button class="icon" title="${t.paused?'继续':'暂停'}" onclick="pauseMobile(${i})">${glyph(t.paused?'play':'pause')}</button></div>`
 }).join('')
 mobile('active').innerHTML=rows?'<h2>进行中</h2>'+rows:''
}

// ---- Mobile Remote Desktop & Remote File Manager ----
const rmPresets={
 smooth:{max_width:800,quality:52,fps:15},
 balanced:{max_width:1280,quality:68,fps:20},
 hd:{max_width:1920,quality:80,fps:24}
}
let rmBridge=null
let rmConnected=false
let rmSubTab='desktop' // 'desktop' | 'files'
let rmWS=null
let rmStreamToken=0
let rmStreamLive=false
let rmPendingMeta=null
let rmDecoding=false
let rmDrawQueue=[]
let rmNeedKeyframe=false
let rmControlMode=true
let rmTouchMode='trackpad' // 'trackpad' | 'direct'
let rmDragLocked=false
let rmFullscreen=false
let rmCurX=640,rmCurY=360,rmCurInit=false
let rmZoom=1,rmPanX=0,rmPanY=0
let rmStatusTimer=null
let rmCurDir=''
let rmEntries=[]
let rmNotifiedDone=new Set()

function rmEnsureBridge(){
 if(rmBridge&&rmBridge.ok)return rmBridge
 try{
  const res=JSON.parse(AndroidBridge.ensureRemoteBridge())
  if(!res||!res.ok)throw Error(res?.error||'本地远控服务启动失败')
  rmBridge=res
  return res
 }catch(e){
  throw Error(e.message||'无法启动本地远控服务')
 }
}

async function rmAPI(path,opts={}){
 const b=rmEnsureBridge()
 const headers=Object.assign({'X-AgentRelay-Token':b.token},opts.headers||{})
 const init={method:opts.method||'GET',headers}
 if(opts.json!==undefined){
  headers['Content-Type']='application/json'
  init.body=JSON.stringify(opts.json)
 }else if(opts.body!==undefined){
  init.body=opts.body
 }
 const resp=await fetch(b.http_url+path,init)
 const data=await resp.json().catch(()=>({}))
 if(!resp.ok)throw Error(data.error||('HTTP '+resp.status))
 return data
}

function rmPastePairing(){
 try{
  const raw=(AndroidBridge.readClipboard&&AndroidBridge.readClipboard())||''
  if(!raw.trim()){showAlert('warn','剪贴板为空','请先复制目标设备的识别码和验证码',2600);return}
  const idMatch=raw.match(/(?:识别码|ID)[^0-9]*([0-9][0-9\s-]{5,14}[0-9])/i)||raw.match(/\b(\d{3}[\s-]?\d{3}[\s-]?\d{3})\b/)
  const codeMatch=raw.match(/(?:验证码|Code)[^A-Za-z0-9]*([A-Za-z0-9]{4}[-\s]?[A-Za-z0-9]{4})/i)||raw.match(/\b([A-HJ-NP-Z2-9]{4}[-\s]?[A-HJ-NP-Z2-9]{4})\b/i)
  if(idMatch)mobile('rmID').value=idMatch[1].replace(/\D/g,'').replace(/(\d{3})(?=\d)/g,'$1 ').trim()
  if(codeMatch){
   const clean=codeMatch[1].replace(/[^A-Za-z0-9]/g,'').toUpperCase()
   mobile('rmCode').value=clean.length===8?clean.slice(0,4)+'-'+clean.slice(4):clean
  }
  if(idMatch||codeMatch)showAlert('ok','已填入配对信息','',2000)
  else showAlert('warn','未识别到配对码','请手动输入识别码和验证码',2600)
 }catch(e){showAlert('err','读取剪贴板失败',e.message,3000)}
}

async function rmConnect(){
 const btn=mobile('rmConnectBtn')
 const errEl=mobile('rmPairErr')
 const id=(mobile('rmID').value||'').replace(/\D/g,'')
 const code=(mobile('rmCode').value||'').trim()
 const server=(mobile('rmServer').value||'').trim()
 errEl.classList.add('hidden')
 if(id.length<6||!code){
  errEl.textContent='请填写目标识别码和验证码'
  errEl.classList.remove('hidden')
  return
 }
 btn.disabled=true
 btn.textContent='连接中...'
 try{
  const res=await rmAPI('/api/connect',{method:'POST',json:{server,id,code}})
  rmConnected=true
  mobile('rmCode').value=''
  mobile('rmPairCard').classList.add('hidden')
  mobile('rmConnected').classList.remove('hidden')
  const t=res.target||{},info=res.sys_info||{}
  mobile('rmPeerTitle').textContent=t.hostname||t.device_id||'目标设备'
  mobile('rmPeerMeta').textContent=`${t.os||''}/${t.arch||''}${info.allow_desktop?' · 可控屏':' · 仅文件'}`
  rmStartStatusPoll()
  rmSwitchSubTab(info.allow_desktop===false?'files':'desktop')
  showAlert('ok','已连接目标设备',t.hostname||t.device_id,2400)
 }catch(e){
  errEl.textContent=e.message
  errEl.classList.remove('hidden')
  showAlert('err','连接失败',e.message,4000)
 }finally{
  btn.disabled=false
  btn.textContent='连接设备'
 }
}

async function rmDisconnect(){
 rmStopStream()
 if(rmFullscreen)rmSetFullscreen(false)
 rmStopStatusPoll()
 try{if(rmBridge)await rmAPI('/api/disconnect',{method:'POST'})}catch{}
 rmConnected=false
 rmCurDir=''
 rmEntries=[]
 mobile('rmConnected').classList.add('hidden')
 mobile('rmPairCard').classList.remove('hidden')
 showAlert('ok','已断开远程连接','',2200)
}

function rmSwitchSubTab(tab){
 rmSubTab=tab
 mobile('rmTabDesktop').classList.toggle('active',tab==='desktop')
 mobile('rmTabFiles').classList.toggle('active',tab==='files')
 mobile('rmDesktopPane').classList.toggle('hidden',tab!=='desktop')
 mobile('rmFilesPane').classList.toggle('hidden',tab!=='files')
 if(tab==='desktop'){
  if(rmConnected)rmStartStream()
 }else{
  if(rmFullscreen)rmSetFullscreen(false)
  rmStopStream()
  if(rmConnected)rmLoadDir(rmCurDir)
 }
}

function rmOnEnterTab(){
 if(rmConnected&&rmSubTab==='desktop')rmStartStream()
 if(rmConnected&&!rmStatusTimer)rmStartStatusPoll()
}

function rmOnLeaveTab(){
 if(rmFullscreen)rmSetFullscreen(false)
 rmStopStream()
}

function rmSetStatus(kind,text){
 const d=mobile('rmDot'),s=mobile('rmStatus')
 if(d)d.className='dot'+(kind==='ok'?' ok':kind==='err'?' err':'')
 if(s)s.textContent=text
}

function rmShowOverlay(title,desc){
 mobile('rmOverlay').classList.remove('hidden')
 mobile('rmOvTitle').textContent=title
 mobile('rmOvDesc').textContent=desc||''
}

function rmHideOverlay(){mobile('rmOverlay').classList.add('hidden')}

function rmSend(obj){
 if(!rmWS||rmWS.readyState!==WebSocket.OPEN)return false
 try{rmWS.send(JSON.stringify(obj));return true}catch{return false}
}

function rmApplyConfig(){
 const p=rmPresets[mobile('rmQuality')?.value]||rmPresets.smooth
 const disp=parseInt(mobile('rmDisplay')?.value??'0',10)
 rmSend({type:'config',display_id:Number.isNaN(disp)?0:disp,max_width:p.max_width,quality:p.quality,fps:p.fps,draw_cursor:true})
}

function rmPopulateDisplays(displays){
 const sel=mobile('rmDisplay')
 if(!sel||!Array.isArray(displays)||!displays.length)return
 const prev=sel.value
 sel.replaceChildren()
 for(const d of displays){
  const o=document.createElement('option')
  o.value=String(d.id)
  o.textContent=d.primary?'主屏':('屏 '+(d.id+1))
  sel.append(o)
 }
 if(displays.length>1){
  const a=document.createElement('option')
  a.value='-1'
  a.textContent='全屏'
  sel.append(a)
 }
 if([...sel.options].some(o=>o.value===prev))sel.value=prev
}

function rmUpdateCursorEl(){
 const c=mobile('rmCursor'),cv=mobile('rmCanvas')
 if(!c||!cv||!cv.width||!cv.height)return
 const show=rmTouchMode==='trackpad'&&rmStreamLive&&rmControlMode
 c.classList.toggle('hidden',!show)
 c.classList.toggle('dragging',rmDragLocked)
 if(show){
  c.style.left=(rmCurX*100/Math.max(1,cv.width-1))+'%'
  c.style.top=(rmCurY*100/Math.max(1,cv.height-1))+'%'
 }
}

function rmUpdateTransform(){
 const wrap=mobile('rmCanvasWrap'),btn=mobile('rmZoomResetBtn')
 if(wrap)wrap.style.transform=`translate3d(${rmPanX}px,${rmPanY}px,0) scale(${rmZoom})`
 if(btn)btn.classList.toggle('hidden',rmZoom<=1.03&&Math.abs(rmPanX)<4&&Math.abs(rmPanY)<4)
}

function rmResetZoom(){
 rmZoom=1;rmPanX=0;rmPanY=0
 rmUpdateTransform()
}

function rmDecodeBlob(blob){
 if(typeof createImageBitmap==='function')return createImageBitmap(blob)
 return new Promise((res,rej)=>{
  const u=URL.createObjectURL(blob),img=new Image()
  img.onload=()=>{URL.revokeObjectURL(u);res(img)}
  img.onerror=e=>{URL.revokeObjectURL(u);rej(e)}
  img.src=u
 })
}

function rmEnqueueFrame(blob,meta){
 if(!meta||!meta.incremental){
  rmNeedKeyframe=false
  rmDrawQueue=[{blob,meta,token:rmStreamToken}]
 }else{
  if(rmNeedKeyframe)return
  rmDrawQueue.push({blob,meta,token:rmStreamToken})
  if(rmDrawQueue.length>6){
   rmDrawQueue=[];rmNeedKeyframe=true
   rmSend({type:'force_frame'})
   return
  }
 }
 if(!rmDecoding)rmDrainQueue()
}

function rmDrainQueue(){
 if(rmDecoding||!rmDrawQueue.length)return
 const next=rmDrawQueue.shift()
 if(next.token!==rmStreamToken){if(rmDrawQueue.length)rmDrainQueue();return}
 rmDecoding=true
 const cv=mobile('rmCanvas'),ctx=cv.getContext('2d')
 const done=()=>{rmDecoding=false;if(rmDrawQueue.length)rmDrainQueue()}
 const ready=()=>{
  if(next.token!==rmStreamToken||!rmWS||rmWS.readyState!==WebSocket.OPEN)return
  rmStreamLive=true
  if(!rmCurInit&&cv.width&&cv.height){rmCurX=Math.round(cv.width/2);rmCurY=Math.round(cv.height/2);rmCurInit=true}
  rmHideOverlay()
  rmSetStatus('ok',rmControlMode?'操控中':'仅查看')
  rmUpdateCursorEl()
 }
 const {blob,meta}=next
 if(meta&&meta.incremental&&Array.isArray(meta.tiles)&&meta.tiles.length){
  if(meta.image_width&&meta.image_height&&(cv.width!==meta.image_width||cv.height!==meta.image_height)){
   rmDrawQueue=[];rmNeedKeyframe=true;rmSend({type:'force_frame'});done();return
  }
  const tiles=meta.tiles
  Promise.allSettled(tiles.map(t=>rmDecodeBlob(blob.slice(t.offset,t.offset+t.length,'image/jpeg')))).then(rs=>{
   const bad=rs.some(r=>r.status!=='fulfilled')
   if(bad||next.token!==rmStreamToken){
    for(const r of rs)if(r.status==='fulfilled'&&r.value?.close)r.value.close()
    if(bad&&next.token===rmStreamToken){rmDrawQueue=[];rmNeedKeyframe=true;rmSend({type:'force_frame'})}
    done();return
   }
   for(let i=0;i<rs.length;i++){
    const b=rs[i].value
    ctx.drawImage(b,tiles[i].x,tiles[i].y)
    if(b.close)b.close()
   }
   ready();done()
  })
  return
 }
 rmDecodeBlob(blob).then(b=>{
  if(next.token!==rmStreamToken){if(b.close)b.close();done();return}
  const w=b.width||b.naturalWidth,h=b.height||b.naturalHeight
  if(w&&h&&(cv.width!==w||cv.height!==h)){cv.width=w;cv.height=h;rmCurX=Math.min(rmCurX,w-1);rmCurY=Math.min(rmCurY,h-1)}
  ctx.drawImage(b,0,0)
  if(b.close)b.close()
  ready();done()
 }).catch(()=>done())
}

function rmStartStream(){
 if(!rmConnected)return
 if(rmWS&&(rmWS.readyState===WebSocket.OPEN||rmWS.readyState===WebSocket.CONNECTING))return
 let b
 try{b=rmEnsureBridge()}catch(e){rmShowOverlay('启动失败',e.message);return}
 rmStreamToken++
 rmStreamLive=false
 rmPendingMeta=null
 rmDrawQueue=[]
 rmNeedKeyframe=true
 rmSetStatus('','连接画面...')
 rmShowOverlay('正在连接远程桌面…','正在拉取屏幕画面')
 const ws=new WebSocket(`${b.ws_url}/api/desktop/ws?token=${encodeURIComponent(b.token)}`)
 ws.binaryType='blob'
 rmWS=ws
 ws.onopen=()=>{if(rmWS===ws)rmApplyConfig()}
 ws.onmessage=ev=>{
  if(rmWS!==ws)return
  if(typeof ev.data==='string'){
   let msg
   try{msg=JSON.parse(ev.data)}catch{return}
   if(msg.type==='screens')rmPopulateDisplays(msg.displays)
   else if(msg.type==='frame_meta'){
    rmPendingMeta=msg
    const fpsTxt=msg.unchanged?'静止':`${(msg.fps||0).toFixed(0)} FPS`
    const kbTxt=!msg.unchanged&&msg.bytes?` · ${Math.max(1,Math.round(msg.bytes/1024))}KB`:''
    mobile('rmStats').textContent=`${fpsTxt} · ${msg.rtt_ms??'--'}ms${kbTxt}`
   }else if(msg.type==='error'){
    rmStreamLive=false
    rmReleaseDragLock()
    rmSetStatus('err',msg.code==='paused'?'对方暂停':'无法看屏')
    rmShowOverlay(msg.code==='paused'?'对方已暂停桌面操控':'无法获取远程画面',msg.message||'')
   }
  }else if(ev.data instanceof Blob){
   const m=rmPendingMeta;rmPendingMeta=null
   rmEnqueueFrame(ev.data,m)
  }
 }
 ws.onclose=()=>{
  if(rmWS!==ws)return
  rmStreamToken++
  rmWS=null;rmStreamLive=false;rmDrawQueue=[]
  rmReleaseDragLock()
  rmSetStatus('','已停止')
 }
}

function rmStopStream(){
 rmReleaseDragLock()
 rmStreamToken++
 const ws=rmWS
 rmWS=null;rmStreamLive=false;rmPendingMeta=null;rmDrawQueue=[];rmNeedKeyframe=false
 if(ws){try{ws.close()}catch{}}
 rmUpdateCursorEl()
}

function rmRetryStream(){
 if(rmWS&&rmWS.readyState===WebSocket.OPEN){
  rmSetStatus('','重试中...')
  rmSend({type:'refresh_screens'})
  rmSend({type:'force_frame'})
  return
 }
 rmStopStream()
 rmStartStream()
}

function rmRefresh(){rmRetryStream()}

function rmToggleTouchMode(){
 rmReleaseDragLock()
 rmTouchMode=rmTouchMode==='trackpad'?'direct':'trackpad'
 const btn=mobile('rmTouchModeBtn')
 btn.textContent=rmTouchMode==='trackpad'?'触控板':'直触'
 btn.classList.toggle('active',rmTouchMode==='trackpad')
 rmUpdateCursorEl()
 showAlert('ok',rmTouchMode==='trackpad'?'已切换：触控板模式':'已切换：直接触屏模式',
  rmTouchMode==='trackpad'?'单指滑动移光标、轻点左键、双指轻点右键':'点击画面直接触发左键、长按触发右键',2500)
}

function rmToggleControl(){
 rmControlMode=!rmControlMode
 if(!rmControlMode)rmReleaseDragLock()
 const btn=mobile('rmCtrlBtn')
 btn.textContent=rmControlMode?'控制':'仅查看'
 btn.classList.toggle('active',rmControlMode)
 if(rmStreamLive)rmSetStatus('ok',rmControlMode?'操控中':'仅查看')
 rmUpdateCursorEl()
}

function rmReleaseDragLock(){
 if(!rmDragLocked)return
 rmDragLocked=false
 const cv=mobile('rmCanvas')
 rmSend({type:'mouse',op:'up',button:'left',x:Math.round(rmCurX),y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
 mobile('rmDragBtn')?.classList.remove('active')
 rmUpdateCursorEl()
}

function rmToggleDragLock(){
 if(!rmControlMode||!rmStreamLive)return
 const cv=mobile('rmCanvas')
 if(rmDragLocked){rmReleaseDragLock();return}
 rmDragLocked=true
 mobile('rmDragBtn').classList.add('active')
 rmSend({type:'mouse',op:'down',button:'left',x:Math.round(rmCurX),y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
 rmUpdateCursorEl()
}

function rmRightClick(){
 if(!rmControlMode||!rmStreamLive)return
 const cv=mobile('rmCanvas')
 rmSend({type:'mouse',op:'click',button:'right',clicks:1,x:Math.round(rmCurX),y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
}

function rmToggleShortcuts(){mobile('rmShortcutsBar').classList.toggle('hidden')}

function rmSendShortcut(combo){
 if(!rmControlMode||!rmStreamLive)return
 rmSend({type:'key',op:'press',key:combo})
 mobile('rmShortcutsBar').classList.add('hidden')
}

function rmOpenKeyboard(){
 if(!rmControlMode||!rmStreamLive)return
 const inp=mobile('rmKeyInput')
 inp.value=''
 inp.focus()
}

function rmSetFullscreen(on){
 rmFullscreen=!!on
 mobile('rmStage').classList.toggle('fullscreen',rmFullscreen)
 mobile('rmFsBtn').textContent=rmFullscreen?'退出':'横屏'
 try{AndroidBridge.setLandscapeFullscreen&&AndroidBridge.setLandscapeFullscreen(rmFullscreen)}catch{}
 rmResetZoom()
}
function rmToggleFullscreen(){rmSetFullscreen(!rmFullscreen)}
window.exitMobileRemoteFullscreen=()=>{if(rmFullscreen)rmSetFullscreen(false)}

// Touch gestures: Trackpad + Direct Touch + Two-Finger Pinch Zoom / Pan / Scroll
;(function initMobileTouch(){
 const vp=mobile('rmViewport'),cv=mobile('rmCanvas'),inp=mobile('rmKeyInput')
 if(!vp||!cv)return
 let mode='' // 'one' | 'two' | 'direct_drag'
 let t0X=0,t0Y=0,lastX=0,lastY=0,tStart=0,moved=false
 let lastTapTime=0,lastMoveSend=0
 let longTimer=null
 let pinchDist0=0,zoom0=1,panX0=0,panY0=0,midX0=0,midY0=0,twoScrollAcc=0,twoIsZoom=false

 const toImg=(cx,cy)=>{
  const r=cv.getBoundingClientRect()
  if(!r.width||!r.height||!cv.width||!cv.height)return null
  return {
   x:Math.max(0,Math.min(cv.width-1,Math.round((cx-r.left)/r.width*(cv.width-1)))),
   y:Math.max(0,Math.min(cv.height-1,Math.round((cy-r.top)/r.height*(cv.height-1))))
  }
 }
 const sendMove=(x,y,force)=>{
  const now=performance.now()
  if(!force&&now-lastMoveSend<25)return
  lastMoveSend=now
  rmSend({type:'mouse',op:'move',x:Math.round(x),y:Math.round(y),ref_w:cv.width,ref_h:cv.height})
 }

 vp.addEventListener('touchstart',e=>{
  if(!rmStreamLive)return
  clearTimeout(longTimer);longTimer=null
  if(e.touches.length===1){
   const t=e.touches[0]
   mode='one';t0X=lastX=t.clientX;t0Y=lastY=t.clientY;tStart=performance.now();moved=false
   if(rmTouchMode==='direct'&&rmControlMode){
    const p=toImg(t.clientX,t.clientY)
    if(p){
     rmCurX=p.x;rmCurY=p.y
     longTimer=setTimeout(()=>{
      if(mode==='one'&&!moved&&rmControlMode){
       moved=true
       rmSend({type:'mouse',op:'click',button:'right',clicks:1,x:p.x,y:p.y,ref_w:cv.width,ref_h:cv.height})
       showAlert('ok','已发送右键','',1200)
      }
     },480)
    }
   }
  }else if(e.touches.length===2){
   const a=e.touches[0],b=e.touches[1]
   mode='two';tStart=performance.now();moved=false;twoIsZoom=false;twoScrollAcc=0
   pinchDist0=Math.hypot(b.clientX-a.clientX,b.clientY-a.clientY)
   midX0=(a.clientX+b.clientX)/2;midY0=(a.clientY+b.clientY)/2
   zoom0=rmZoom;panX0=rmPanX;panY0=rmPanY
  }
 },{passive:true})

 vp.addEventListener('touchmove',e=>{
  if(!rmStreamLive)return
  e.preventDefault()
  if(e.touches.length===1&&(mode==='one'||mode==='direct_drag')){
   const t=e.touches[0]
   const dx=t.clientX-lastX,dy=t.clientY-lastY
   lastX=t.clientX;lastY=t.clientY
   if(Math.hypot(t.clientX-t0X,t.clientY-t0Y)>8){
    moved=true;clearTimeout(longTimer);longTimer=null
   }
   if(!rmControlMode)return
   if(rmTouchMode==='trackpad'){
    const scale=1.35/Math.max(1,rmZoom)
    rmCurX=Math.max(0,Math.min(cv.width-1,rmCurX+dx*scale*(cv.width/Math.max(1,cv.getBoundingClientRect().width))))
    rmCurY=Math.max(0,Math.min(cv.height-1,rmCurY+dy*scale*(cv.height/Math.max(1,cv.getBoundingClientRect().height))))
    rmUpdateCursorEl()
    sendMove(rmCurX,rmCurY,false)
   }else if(moved){
    const p=toImg(t.clientX,t.clientY)
    if(!p)return
    if(mode==='one'){
     mode='direct_drag'
     const p0=toImg(t0X,t0Y)||p
     rmSend({type:'mouse',op:'down',button:'left',x:p0.x,y:p0.y,ref_w:cv.width,ref_h:cv.height})
    }
    rmCurX=p.x;rmCurY=p.y
    sendMove(p.x,p.y,false)
   }
  }else if(e.touches.length===2&&mode==='two'){
   const a=e.touches[0],b=e.touches[1]
   const dist=Math.hypot(b.clientX-a.clientX,b.clientY-a.clientY)
   const midX=(a.clientX+b.clientX)/2,midY=(a.clientY+b.clientY)/2
   if(Math.abs(dist-pinchDist0)>14||rmZoom>1.05)twoIsZoom=true
   if(Math.hypot(midX-midX0,midY-midY0)>8||Math.abs(dist-pinchDist0)>8)moved=true
   if(twoIsZoom){
    rmZoom=Math.max(1,Math.min(4,zoom0*(dist/Math.max(10,pinchDist0))))
    if(rmZoom<=1.02){rmZoom=1;rmPanX=0;rmPanY=0}
    else{rmPanX=panX0+(midX-midX0);rmPanY=panY0+(midY-midY0)}
    rmUpdateTransform()
   }else if(rmControlMode){
    const step=midY-midY0-twoScrollAcc
    if(Math.abs(step)>=24){
     const notches=Math.trunc(step/24)
     twoScrollAcc+=notches*24
     rmSend({type:'mouse',op:'scroll',dx:0,dy:notches,x:Math.round(rmCurX),y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
    }
   }
  }
 },{passive:false})

 vp.addEventListener('touchend',e=>{
  clearTimeout(longTimer);longTimer=null
  if(!rmStreamLive)return
  const dt=performance.now()-tStart
  if(mode==='direct_drag'&&e.touches.length===0){
   rmSend({type:'mouse',op:'up',button:'left',x:Math.round(rmCurX),y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
   mode=''
   return
  }
  if(mode==='one'&&!moved&&dt<280&&rmControlMode){
   if(rmDragLocked){rmReleaseDragLock();mode='';return}
   const p=rmTouchMode==='direct'?toImg(t0X,t0Y):{x:Math.round(rmCurX),y:Math.round(rmCurY)}
   if(p){
    rmCurX=p.x;rmCurY=p.y;rmUpdateCursorEl()
    const now=performance.now()
    const clicks=(now-lastTapTime<320)?2:1
    lastTapTime=clicks===2?0:now
    rmSend({type:'mouse',op:'click',button:'left',clicks,x:p.x,y:p.y,ref_w:cv.width,ref_h:cv.height})
   }
  }else if(mode==='two'&&!moved&&dt<260&&rmControlMode&&e.touches.length===0){
   rmSend({type:'mouse',op:'click',button:'right',clicks:1,x:Math.round(rmCurX),y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
  }
  if(e.touches.length===0)mode=''
 })

 if(inp){
  inp.addEventListener('keydown',e=>{
   if(!rmControlMode||!rmStreamLive)return
   if(e.key==='Backspace'){e.preventDefault();rmSend({type:'key',op:'press',key:'backspace'})}
   else if(e.key==='Enter'){e.preventDefault();rmSend({type:'key',op:'press',key:'enter'})}
  })
  inp.addEventListener('compositionend',e=>{
   inp.value=''
   if(rmControlMode&&rmStreamLive&&e.data)rmSend({type:'key',op:'type',text:e.data})
  })
  inp.addEventListener('input',e=>{
   if(e.isComposing)return
   const txt=inp.value;inp.value=''
   if(txt&&rmControlMode&&rmStreamLive)rmSend({type:'key',op:'type',text:txt})
  })
 }
})()

// ---- Mobile Remote File Browser & Transfers ----
async function rmLoadDir(dir){
 if(!rmConnected)return
 const listEl=mobile('rmFileList')
 listEl.innerHTML='<div class="tx-empty">正在读取目录...</div>'
 try{
  const res=await rmAPI('/api/fs/ls?path='+encodeURIComponent(dir||''))
  rmCurDir=res.path||dir||''
  rmEntries=Array.isArray(res.entries)?res.entries:[]
  mobile('rmPathText').textContent=rmCurDir||'/'
  rmRenderFiles()
 }catch(e){
  listEl.innerHTML=`<div class="tx-empty" style="color:#b91c1c">${esc(e.message)}</div>`
 }
}

function rmRenderFiles(){
 const q=(mobile('rmFileSearch')?.value||'').trim().toLowerCase()
 const sorted=[...rmEntries]
  .filter(e=>!q||(e.name||'').toLowerCase().includes(q))
  .sort((a,b)=>(b.is_dir?1:0)-(a.is_dir?1:0)||String(a.name).localeCompare(String(b.name)))
 const listEl=mobile('rmFileList')
 if(!sorted.length){
  listEl.innerHTML='<div class="tx-empty">当前目录为空</div>'
  return
 }
 listEl.innerHTML=sorted.map((e,i)=>{
  const idx=rmEntries.indexOf(e)
  if(e.is_dir){
   return `<div class="line rm-file-row"><i data-icon="files">${glyph('files')}</i><div class="grow" onclick="rmOpenEntry(${idx})"><b>${esc(e.name)}</b><small>文件夹</small></div><div class="rm-file-acts"><button class="mini-act" style="color:#b91c1c" onclick="rmDeleteEntry(${idx})">删除</button></div></div>`
  }
  return `<div class="line rm-file-row">${typeIcon(e.name)}<div class="grow"><b>${esc(e.name)}</b><small>${esc(fmtSize(e.size))}</small></div><div class="rm-file-acts"><button class="mini-act primary" onclick="rmDownloadEntry(${idx})">下载</button><button class="mini-act" style="color:#b91c1c" onclick="rmDeleteEntry(${idx})">删除</button></div></div>`
 }).join('')
}

function rmJoinPath(base,name){
 if(!base)return name
 if(base.includes('\\')&&!base.includes('/'))return base.replace(/\\+$/,'')+'\\'+name
 return base.replace(/\/+$/,'')+'/'+name
}

function rmOpenEntry(idx){
 const e=rmEntries[idx]
 if(e&&e.is_dir)rmLoadDir(rmJoinPath(rmCurDir,e.name))
}

function rmGoUp(){
 if(!rmCurDir)return
 const sep=rmCurDir.includes('\\')&&!rmCurDir.includes('/')?'\\':'/'
 const clean=rmCurDir.replace(/[\\/]+$/,'')
 const idx=clean.lastIndexOf(sep)
 if(idx<0)return
 let parent=clean.slice(0,idx)
 if(sep==='\\'&&/^[A-Za-z]:$/.test(parent))parent+='\\'
 if(!parent)parent=sep
 rmLoadDir(parent)
}

async function rmDownloadEntry(idx){
 const e=rmEntries[idx]
 if(!e||e.is_dir)return
 const remotePath=rmJoinPath(rmCurDir,e.name)
 try{
  const dir=(cur.settings&&cur.settings.default_dir)||rmBridge?.default_dir||'/sdcard/Download'
  await rmAPI('/api/fs/download',{method:'POST',json:{remote_path:remotePath,local_dir:dir}})
  showAlert('ok','开始下载',e.name,2200)
  rmPollStatus()
 }catch(err){showAlert('err','下载失败',err.message,3500)}
}

function rmTriggerUpload(){
 const inp=mobile('rmUploadInput')
 inp.value=''
 inp.click()
}

async function rmHandleUploadFiles(fileList){
 if(!fileList||!fileList.length)return
 const files=[...fileList]
 for(const f of files){
  try{
   const fd=new FormData()
   fd.append('remote_dir',rmCurDir)
   fd.append('file',f,f.name)
   await rmAPI('/api/fs/upload',{method:'POST',body:fd})
   showAlert('ok','开始上传',f.name,2200)
  }catch(err){
   showAlert('err','上传失败',`${f.name}: ${err.message}`,4000)
  }
 }
 rmPollStatus()
}

async function rmCreateFolder(){
 const name=window.prompt('输入新建文件夹名称：','')
 if(!name||!name.trim())return
 try{
  await rmAPI('/api/fs/mkdir',{method:'POST',json:{path:rmJoinPath(rmCurDir,name.trim())}})
  showAlert('ok','已创建文件夹',name.trim(),2200)
  rmLoadDir(rmCurDir)
 }catch(err){showAlert('err','创建失败',err.message,3500)}
}

async function rmDeleteEntry(idx){
 const e=rmEntries[idx]
 if(!e)return
 const ok=await appConfirm('确认删除？',`将在目标设备上删除 ${e.is_dir?'文件夹':'文件'}：${e.name}`)
 if(!ok)return
 try{
  await rmAPI('/api/fs/delete',{method:'POST',json:{path:rmJoinPath(rmCurDir,e.name),recursive:!!e.is_dir}})
  showAlert('ok','已删除',e.name,2200)
  rmLoadDir(rmCurDir)
 }catch(err){showAlert('err','删除失败',err.message,3500)}
}

async function rmCancelTransfer(id){
 try{await rmAPI('/api/fs/transfer/cancel',{method:'POST',json:{id}});rmPollStatus()}catch{}
}
async function rmClearTransfers(){
 try{await rmAPI('/api/fs/transfer/clear',{method:'POST'});rmPollStatus()}catch{}
}

function rmRenderTransfers(list){
 const box=mobile('rmTxBox')
 if(!box)return
 const items=Array.isArray(list)?list:[]
 if(!items.length){box.classList.add('hidden');box.innerHTML='';return}
 box.classList.remove('hidden')
 const rows=items.map(t=>{
  if(t.status==='done'&&!rmNotifiedDone.has(t.id)){
   rmNotifiedDone.add(t.id)
   if(t.dir==='download'){
    try{AndroidBridge.scanMediaFile&&AndroidBridge.scanMediaFile(t.local_path)}catch{}
    showAlert('ok','已下载到手机',t.local_path,3500)
   }else{
    showAlert('ok','上传完成',t.name,2600)
    if(rmSubTab==='files')rmLoadDir(rmCurDir)
   }
  }
  const pct=t.size?Math.min(100,Math.floor(t.bytes*100/t.size)):(t.status==='done'?100:0)
  const dirTxt=t.dir==='download'?'下载':'上传'
  const meta=t.status==='running'
   ?`${dirTxt} · ${fmtSize(t.bytes)}/${fmtSize(t.size)} · ${pct}%${t.speed_bps?' · '+fmtSize(t.speed_bps)+'/s':''}`
   :t.status==='done'?`${dirTxt}完成 · ${fmtSize(t.size)}`:(t.error||t.status)
  const act=t.status==='running'?`<button class="mini-act" onclick="rmCancelTransfer('${esc(t.id)}')">取消</button>`:''
  return `<div class="rm-tx-item"><div class="line"><b class="grow">${esc(t.name)}</b>${act}</div><progress max="100" value="${pct}"></progress><small>${esc(meta)}</small></div>`
 }).join('')
 box.innerHTML=`<div class="card rm-tx-card"><div class="line"><b>远控文件传输</b><button class="link end" onclick="rmClearTransfers()">清除已完成</button></div>${rows}</div>`
}

async function rmPollStatus(){
 if(!rmConnected||!rmBridge)return
 try{
  const st=await rmAPI('/api/status')
  if(!st.connected){
   rmStopStream()
   if(rmFullscreen)rmSetFullscreen(false)
   rmStopStatusPoll()
   rmConnected=false
   mobile('rmConnected').classList.add('hidden')
   mobile('rmPairCard').classList.remove('hidden')
   showAlert('warn','远程连接已断开','',3000)
   return
  }
  rmRenderTransfers(st.transfers)
 }catch{}
}

function rmStartStatusPoll(){
 rmStopStatusPoll()
 rmStatusTimer=setInterval(rmPollStatus,1000)
}
function rmStopStatusPoll(){
 if(rmStatusTimer){clearInterval(rmStatusTimer);rmStatusTimer=null}
}

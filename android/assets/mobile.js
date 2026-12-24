const paths={
 menu:'M3 5h18M3 12h18M3 19h18',
 home:'M2 11 12 3l10 8M5 9v12h5v-7h4v7h5V9',
 devices:'M4 4h16q2 0 2 2v10q0 2-2 2H4q-2 0-2-2V6q0-2 2-2ZM12 18v3m-5 0h10',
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

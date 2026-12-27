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
function requestStoragePerm(){
 const s=cur.settings||{}
 const rm=s.run_mode||(s.root_mode?'root':'normal')
 if(rm==='shizuku'){
  handleShizukuAction()
  return
 }
 if(cur.storage_granted){
  showAlert('ok','已授予所有文件访问权限','非 Root 模式下可正常读写外部存储',2400)
  return
 }
 if(rm==='root'){
  showAlert('ok','当前为 Root 模式','Root 进程已可直接访问存储；如需普通模式访问，也可前往授权',2800)
 }
 if(AndroidBridge.requestStoragePermission)AndroidBridge.requestStoragePermission()
}
function handleShizukuAction(){
 const st=cur.shizuku_status||(AndroidBridge.getShizukuStatus?AndroidBridge.getShizukuStatus():'not_installed')
 if(st==='ready'){
  const uid=cur.shizuku_uid>=0?` (UID ${cur.shizuku_uid})`:''
  showAlert('ok','Shizuku 已授权就绪'+uid,'可免 Root 访问 Android/data 与远程屏幕',2600)
  return
 }
 if(st==='unauthorized'){
  if(AndroidBridge.requestShizukuPermission)AndroidBridge.requestShizukuPermission()
  return
 }
 if(st==='not_running'){
  if(AndroidBridge.openShizukuManager)AndroidBridge.openShizukuManager()
  return
 }
 showAlert('warn','未检测到 Shizuku','请先安装 Shizuku 应用并通过无线调试启动服务',3200)
}
function requestOverlayPerm(){
 if(cur.overlay_granted){
  showAlert('ok','操控悬浮提示窗已开启','被远程控制时将在屏幕上方显示可拖动提示条',2600)
  return
 }
 if(AndroidBridge.requestOverlayPermission)AndroidBridge.requestOverlayPermission()
}
function requestKeepAlive(){
 if(cur.battery_ignored){
  showAlert('ok','已忽略电池优化','继续前往系统后台省电策略 / 自启动页面以防被杀',2600)
  if(AndroidBridge.openBackgroundKeepAliveSettings)AndroidBridge.openBackgroundKeepAliveSettings()
  return
 }
 if(AndroidBridge.requestBatteryOptimization)AndroidBridge.requestBatteryOptimization()
}
function openOemKeepAlive(){
 if(AndroidBridge.openBackgroundKeepAliveSettings)AndroidBridge.openBackgroundKeepAliveSettings()
}
function paintShizukuStatus(){
 const st=cur.shizuku_status||'not_installed'
 const uid=cur.shizuku_uid
 const txt=mobile('shizukuStatusText')
 const btn=mobile('btnShizukuAct')
 if(txt&&btn){
  if(st==='ready'){
   txt.textContent='已连接并授权'+(uid>=0?`（UID ${uid}）`:'')
   btn.textContent='已就绪'
   btn.disabled=true
  }else if(st==='unauthorized'){
   txt.textContent='服务已运行，但尚未授权 AgentRelay'
   btn.textContent='去授权'
   btn.disabled=false
  }else if(st==='not_running'){
   txt.textContent='已安装 Shizuku，请先打开并通过无线调试启动'
   btn.textContent='打开 Shizuku'
   btn.disabled=false
  }else{
   txt.textContent='未检测到 Shizuku 应用，请先安装'
   btn.textContent='未安装'
   btn.disabled=true
  }
 }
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
 const active=cur.paired&&cur.session_perms
 const read=active?active.read_only||active.file_read_only:cur.read_only??s.read_only
 const file=active?!active.allow_exec:cur.files_only??(!s.allow_exec||!!s.root_dir)
 const scope=active?(active.full_trust?'完全信赖':cur.session_elevated?'临时提权':'当前权限'):read?'只读访问':file?'仅文件管理':'完整控制'
 mobile('kindCode').textContent=(s.has_static_code||s.static_code)?'固定验证码':'临时验证码'
 mobile('reveal').disabled=mobile('copyAll').disabled=!ready
 mobile('model').textContent=cur.model||'Android'
 mobile('mode').textContent=mobile('scopeTitle').textContent=scope
 const spEl=mobile('storagePermState')
 const runMode=s.run_mode||(s.root_mode?'root':'normal')
 if(spEl){
  const granted=!!cur.storage_granted
  spEl.classList.remove('perm-ok','perm-warn')
  if(runMode==='shizuku'){
   const sh=cur.shizuku_status||'not_installed'
   if(sh==='ready'){spEl.textContent='Shizuku 已就绪';spEl.classList.add('perm-ok')}
   else if(sh==='unauthorized'){spEl.textContent='Shizuku 未授权（点此授权）';spEl.classList.add('perm-warn')}
   else if(sh==='not_running'){spEl.textContent='Shizuku 未启动（点此打开）';spEl.classList.add('perm-warn')}
   else{spEl.textContent='未安装 Shizuku';spEl.classList.add('perm-warn')}
  }else if(granted){spEl.textContent='已授权';spEl.classList.add('perm-ok')}
  else if(runMode==='root'){spEl.textContent='Root 模式免授权'}
  else{spEl.textContent='未授权（点此开启）';spEl.classList.add('perm-warn')}
 }
 const ovEl=mobile('overlayPermState')
 if(ovEl){
  ovEl.classList.remove('perm-ok','perm-warn')
  if(cur.overlay_granted){ovEl.textContent='已开启';ovEl.classList.add('perm-ok')}
  else{ovEl.textContent='未开启（点此开启）';ovEl.classList.add('perm-warn')}
 }
 const kaEl=mobile('keepAliveState')
 if(kaEl){
  kaEl.classList.remove('perm-ok','perm-warn')
  if(cur.battery_ignored){kaEl.textContent='已忽略优化 · 更多';kaEl.classList.add('perm-ok')}
  else{kaEl.textContent='未开启（点此防杀）';kaEl.classList.add('perm-warn')}
 }
 paintShizukuStatus()
 mobile('scopeText').textContent=cur.session_fs_error||(active&&!active.allow_files?'禁止文件访问':(read?'文件只读':'文件读写')+' · '+(active?active.root_dir||'不限目录':s.root_dir||'不限目录'))
 mobile('execText').textContent=file?'无法执行命令':'可执行系统命令'
 mobile('requireLocal').setAttribute('aria-checked',String(cur.require_confirm??s.require_confirm??true))
 mobile('peerName').textContent=cur.paired?'已连接 '+cur.paired:'当前未连接电脑'
 mobile('dirName').textContent=s.default_dir||'/sdcard/Download'
 rmSyncRelaySummary()
 const seconds=Math.ceil((cur.confirm_until-Date.now())/1000)
 const visible=!!(ready&&cur.pending_confirm&&seconds>0)
 mobile('confirmBox').classList.toggle('hidden',!visible)
 if(visible){
  mobile('confirmText').textContent=cur.pending_confirm
  mobile('scopeTitle').textContent='本次授权范围'
  mobile('scopeText').textContent='请核对上方的文件、命令与桌面权限'
  mobile('execText').textContent='仅在确认请求方身份后允许连接'
  mobile('timer').textContent='剩余 '+seconds+' 秒'
  mobile('accept').disabled=!seconds
  revealed=''
  paintCode()
 }
 const pe=cur.pending_elevation
 const elevSec=pe?Math.ceil((pe.expires_at-Date.now())/1000):0
 const elevVisible=!!(ready&&pe&&elevSec>0)
 mobile('elevateBox')?.classList.toggle('hidden',!elevVisible)
 if(elevVisible){
  mobile('elevClientText').textContent=pe.client_name||'主控端'
  mobile('elevTimer').textContent='剩余 '+elevSec+' 秒'
  const req=pe.requested||{}
  const parts=[]
  if(!req.read_only&&!req.file_read_only&&req.allow_files)parts.push('文件读写')
  if(req.allow_desktop)parts.push(req.desktop_view_only?'查看桌面':'远程桌面')
  if(req.allow_exec)parts.push('执行系统命令（解除设备目录限制）')
  mobile('elevPermsText').textContent=parts.join(' + ')||'扩展会话权限'
  const hasReason=!!(pe.reason&&pe.reason.trim())
  mobile('elevReasonRow')?.classList.toggle('hidden',!hasReason)
  if(hasReason)mobile('elevReasonText').textContent=pe.reason
  mobile('btnElevAccept').disabled=elevSec<=0
 }
 for(const el of document.querySelectorAll('header,main,nav'))el.inert=(visible||elevVisible)
 renderHostWhitelistUI(ready)
 renderActive(ready?cur.active_transfers||[]:[])
}

// ---- Android Host Whitelist & One-Time Elevation ----
let hostWlModalCtx={mode:'bind',keyId:''}
let hostQtTimer=null
let hostQtLeft=0
let hostLastBindOfferID=''
let hostLastCmdErrSeq=0
let hostLastWlKey=''

function hostFmtPermBadges(p){
 if(!p)return ''
 const tags=[]
 if(p.full_trust)tags.push('<span class="wl-badge err">完全信赖</span>')
 if(p.require_confirm)tags.push('<span class="wl-badge warn">连接需确认</span>')
 else tags.push('<span class="wl-badge ok">申请免确认</span>')
 if(p.read_only)tags.push('<span class="wl-badge warn">只读</span>')
 else if(p.allow_files)tags.push('<span class="wl-badge">文件读写</span>')
 if(p.allow_desktop)tags.push(p.desktop_view_only||p.read_only?'<span class="wl-badge">桌面仅查看</span>':'<span class="wl-badge ok">桌面操控</span>')
 if(p.allow_exec&&!p.read_only&&!p.root_dir)tags.push('<span class="wl-badge err">命令执行</span>')
 if(p.root_dir)tags.push('<span class="wl-badge">目录限制</span>')
 return tags.join('')
}

function renderHostWhitelistUI(ready){
 mobile('btnHostTrustCurrent')?.classList.toggle('hidden',!(ready&&cur.paired_can_trust))
 mobile('btnHostRevokeElev')?.classList.toggle('hidden',!(ready&&cur.paired&&cur.session_elevated))
 mobile('btnHostBindClear')?.classList.toggle('hidden',!(ready&&cur.active_bind_count>0))
 const boBtn=mobile('btnHostBindOffer')
 if(boBtn)boBtn.disabled=!ready

 if(!cur.paired_can_trust&&mobile('hostQuickTrustModal')&&!mobile('hostQuickTrustModal').classList.contains('hidden')){
  closeHostQuickTrustModal()
 }

 if(cur.last_cmd_error_seq&&cur.last_cmd_error_seq!==hostLastCmdErrSeq){
  hostLastCmdErrSeq=cur.last_cmd_error_seq
  if(cur.last_cmd_error)showAlert('err','操作失败',cur.last_cmd_error,3800)
 }

 const offer=cur.last_bind_offer
 const offerBox=mobile('hostBindOfferBox')
 if(offer&&offer.invite&&offer.expires_at>Date.now()){
  offerBox?.classList.remove('hidden')
  mobile('hostBindOfferCode').textContent=offer.invite
  mobile('hostBindOfferMeta').textContent='有效期至 '+new Date(offer.expires_at).toLocaleTimeString()+' · 在电脑端点击「粘贴绑定码」即可免密绑定'
  if(offer.bind_id&&offer.bind_id!==hostLastBindOfferID){
   hostLastBindOfferID=offer.bind_id
   try{AndroidBridge.copyText(offer.invite,'已生成并复制一次性绑定码（5 分钟有效）')}catch{}
  }
 }else{
  offerBox?.classList.add('hidden')
 }

 const rows=mobile('hostWhitelistRows')
 if(!rows)return
 const peers=cur.trusted_peers||[]
 const wlKey=JSON.stringify(peers)+'|'+(cur.paired||'')+'|'+(cur.paired_key_id||'')
 if(wlKey===hostLastWlKey)return
 hostLastWlKey=wlKey
 if(!peers.length){
  rows.innerHTML='<div class="tx-empty">暂无白名单设备。生成一次性绑定码，或在电脑连接后点「一键信任当前设备」。</div>'
  return
 }
 rows.innerHTML=peers.map((p,i)=>{
  const active=!!(cur.paired&&cur.paired_key_id&&cur.paired_key_id===p.key_id)
  return `<div class="wl-peer-row">
   <div class="grow">
    <b>${esc(p.name||p.key_id)}${active?' <span class="wl-badge ok">在线</span>':''}</b>
    <small>设备指纹 ${esc(p.key_id)}${p.last_seen_at?' · '+esc(p.last_seen_at):''}</small>
    <div class="wl-badges">${hostFmtPermBadges(p.permissions)}</div>
   </div>
   <div style="display:flex;gap:6px;flex:none">
    <button class="mini-act" onclick="openHostWlModal('edit',${i})">改权限</button>
    <button class="mini-act danger" onclick="removeHostWlPeer(${i})">移除</button>
   </div>
  </div>`
 }).join('')
}

function handleHostElevResp(allow){
 const pe=cur.pending_elevation
 const exp=pe?Number(pe.expires_at||0):0
 try{AndroidBridge.respondElevation(!!allow,exp)}catch{}
 mobile('elevateBox')?.classList.add('hidden')
 showAlert(allow?'ok':'warn',allow?'已批准本次会话提权':'已拒绝本次提权申请','',2400)
 setTimeout(()=>typeof poll==='function'&&poll(),250)
}

function revokeHostElevation(){
 try{AndroidBridge.revokeElevation()}catch{}
 showAlert('ok','已收回本次会话临时提权','',2200)
 setTimeout(()=>typeof poll==='function'&&poll(),250)
}

function openHostQuickTrustModal(){
 if(!cur.paired_can_trust){
  showAlert('warn','当前没有可加入白名单的已连接设备','',2500)
  return
 }
 const peerLabel=(cur.paired||'').replace(/\s*\([^)]*\)\s*$/,'')||'可信设备'
 mobile('hqtPeerMeta').textContent='当前连接：'+(cur.paired||peerLabel)+' · 设备指纹 '+(cur.paired_key_id||'-')
 mobile('hqtName').value=peerLabel
 if(hostQtTimer){clearInterval(hostQtTimer);hostQtTimer=null}
 hostQtLeft=5
 const btn=mobile('btnHostQtSubmit')
 btn.disabled=true
 btn.textContent='确认信任 ('+hostQtLeft+'s)'
 mobile('hostQuickTrustModal').classList.remove('hidden')
 hostQtTimer=setInterval(()=>{
  hostQtLeft-=1
  if(hostQtLeft<=0){
   clearInterval(hostQtTimer);hostQtTimer=null
   btn.disabled=false
   btn.textContent='确认信任并赋予默认权限'
  }else{
   btn.textContent='确认信任 ('+hostQtLeft+'s)'
  }
 },1000)
}

function closeHostQuickTrustModal(){
 if(hostQtTimer){clearInterval(hostQtTimer);hostQtTimer=null}
 hostQtLeft=0
 mobile('hostQuickTrustModal')?.classList.add('hidden')
}

function submitHostQuickTrust(){
 if(hostQtLeft>0)return
 const name=(mobile('hqtName')?.value||'').trim()
 try{AndroidBridge.trustCurrentPeer(name)}catch{}
 closeHostQuickTrustModal()
 showAlert('warn','正在保存信任设备','请以刷新后的名单为准',2400)
 setTimeout(()=>typeof poll==='function'&&poll(),350)
}

function syncHostWlToggles(){
 const full=mobile("hwlFullTrust").checked
 const fields=['AllowFiles', 'ReadOnly', 'RootDir', 'AllowExec', 'AllowDesktop', 'DesktopViewOnly']
 for(const field of fields) mobile("hwl"+field).disabled=full
 if(full)return
 const ro=mobile('hwlReadOnly')?.checked
 const ad=mobile('hwlAllowDesktop')?.checked
 const root=(mobile('hwlRootDir')?.value||'').trim()
 const dvo=mobile('hwlDesktopViewOnly')
 if(dvo){
  dvo.disabled=!ad||!!ro
  if(ro&&ad)dvo.checked=true
  if(!ad)dvo.checked=false
 }
 const ae=mobile('hwlAllowExec')
 if(ae){
  ae.disabled=!!ro||!!root
  if(ae.disabled)ae.checked=false
 }
}

function openHostWlModal(mode,idx){
 hostWlModalCtx={mode,keyId:''}
 let name='',perms={allow_files:true,read_only:true,allow_exec:false,allow_desktop:false,require_confirm:true,root_dir:''}
 if(mode==='bind'){
  mobile('hostWlModalTitle').textContent='生成一次性绑定码 · 预设权限'
  mobile('btnHostWlSubmit').textContent='生成绑定码'
 }else{
  const p=(cur.trusted_peers||[])[idx]
  if(!p)return
  hostWlModalCtx.keyId=p.key_id
  name=p.name||''
  perms=Object.assign(perms,{require_confirm:false},p.permissions||{})
  mobile('hostWlModalTitle').textContent='修改白名单设备权限'
  mobile('btnHostWlSubmit').textContent='保存权限'
 }
 mobile('hwlName').value=name
 if(perms.full_trust)perms={full_trust:true,allow_files:true,read_only:true,require_confirm:!!perms.require_confirm}

 mobile('hwlFullTrust').checked=!!perms.full_trust
 mobile('hwlSkipConfirm').checked=!perms.require_confirm
 mobile('hwlAllowFiles').checked=!!perms.allow_files
 mobile('hwlReadOnly').checked=!!perms.read_only
 mobile('hwlAllowDesktop').checked=!!perms.allow_desktop
 mobile('hwlDesktopViewOnly').checked=!!perms.desktop_view_only
 mobile('hwlAllowExec').checked=!!perms.allow_exec
 mobile('hwlRootDir').value=perms.root_dir||''
 syncHostWlToggles()
 mobile('hostWlPermModal').classList.remove('hidden')
}

function closeHostWlModal(){
 mobile('hostWlPermModal')?.classList.add('hidden')
}

async function submitHostWlModal(){
 const name=(mobile('hwlName')?.value||'').trim()
 const permissions={
  full_trust: !!mobile('hwlFullTrust').checked,
  require_confirm:!mobile('hwlSkipConfirm').checked,
  allow_files:!!mobile('hwlAllowFiles').checked,
  read_only:!!mobile('hwlReadOnly').checked,
  allow_desktop:!!mobile('hwlAllowDesktop').checked,
  desktop_view_only:!!mobile('hwlDesktopViewOnly').checked,
  allow_exec:!!mobile('hwlAllowExec').checked,
  root_dir:(mobile('hwlRootDir')?.value||'').trim()
 }
 if(permissions.full_trust && !await appConfirm('确认完全信赖此设备？','此设备将能访问全部可用目录、执行系统命令并操控支持的桌面，即使主机开启只读或设置了目录限制。'))return
 if(hostWlModalCtx.mode==='bind'){
  try{AndroidBridge.createBindOffer(JSON.stringify({name,permissions}))}catch{}
  closeHostWlModal()
  showAlert('ok','正在生成一次性绑定码...','',1800)
 }else{
  try{AndroidBridge.updateWhitelistPeer(JSON.stringify({key_id:hostWlModalCtx.keyId,name,permissions}))}catch{}
  closeHostWlModal()
  showAlert('warn','正在保存白名单','请以刷新后的名单为准',2200)
 }
 setTimeout(()=>typeof poll==='function'&&poll(),350)
}

function copyHostBindOffer(){
 const invite=cur.last_bind_offer?.invite
 if(invite)try{AndroidBridge.copyText(invite,'已复制一次性绑定码')}catch{}
}

function clearHostBindOffers(){
 try{AndroidBridge.clearBindOffers()}catch{}
 hostLastBindOfferID=''
 mobile('hostBindOfferBox')?.classList.add('hidden')
 showAlert('ok','已作废所有未使用绑定码','',2000)
 setTimeout(()=>typeof poll==='function'&&poll(),300)
}

async function removeHostWlPeer(idx){
 const p=(cur.trusted_peers||[])[idx]
 if(!p)return
 const label=p.name||p.key_id
 if(!await appConfirm('移除白名单设备？','移除「'+label+'」后将无法免密直连（若正在连接将立即断开）。'))return
 try{AndroidBridge.removeWhitelistPeer(p.key_id)}catch{}
 showAlert('warn','正在移除设备',label,2200)
 setTimeout(()=>typeof poll==='function'&&poll(),350)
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
let rmLastTransfers=[]
function openMobileLocalFile(path){
 if(!path)return
 try{
  if(!AndroidBridge.openLocalFile){showAlert('warn','请更新客户端以支持直接打开','',2400);return}
  const res=JSON.parse(AndroidBridge.openLocalFile(path))
  if(!res||!res.ok)showAlert('err','无法打开文件',res?.error||'请检查文件是否存在',3200)
 }catch(e){
  showAlert('err','打开文件失败',e.message||String(e),3200)
 }
}
function openTransferFile(i){
 const t=(cur.transfers||[])[i]
 if(t&&!t.deleted&&t.path)openMobileLocalFile(t.path)
}
function rmOpenTransferFile(i){
 const t=rmLastTransfers[i]
 if(t&&t.dir==='download'&&t.status==='done'&&t.local_path)openMobileLocalFile(t.local_path)
}
function renderTransfers(list){
 const items=list||[]
 const key=direction+JSON.stringify(items)
 if(lastTxKey===key)return
 lastTxKey=key
 mobile('txList').innerHTML=items.map((t,i)=>{
  if(direction&&direction!==t.dir)return ''
  const result=t.deleted?(t.delete_mode||'已删除'):t.verified?'已校验':t.completed?'已完成':'历史记录'
  const canOpen=!t.deleted&&!!t.path
  const openClick=canOpen?` onclick="openTransferFile(${i})" style="cursor:pointer"`:''
  const openHint=canOpen?' · 点按打开':''
  return `<div class="line history"${openClick}>${typeIcon(t.name)}<div class="grow"><b>${esc(t.name)}</b><small>${t.dir==='recv'?'接收':'发送'} · ${esc(fmtSize(t.size)||'大小未知')} · ${esc(t.time)}${openHint}</small></div><button class="copy-path" onclick="event.stopPropagation();copyTxPath(${i})">${!t.deleted&&t.completed?glyph('check'):''}${esc(result)}<small>复制路径</small></button></div>`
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

// ---- Mobile Remote Control (Desktop-consistent Pairing + UU-style Fullscreen & Custom Bitrate/FPS) ----
const RM_RECENT_KEY='ar_mobile_recent_v1'
const RM_TRUSTED_KEY='ar_mobile_trusted_hosts_v1'
const RM_STREAM_KEY='ar_mobile_stream_v1'
const RM_FAB_KEY='ar_mobile_fab_v1'
const RM_SEG_IDS=['rmIdSeg0','rmIdSeg1','rmIdSeg2','rmCodeSeg0','rmCodeSeg1']
const RM_SEG_LENS=[3,3,3,4,4]
const rmPresets={
 smooth:{max_width:800,quality:54,fps:15,max_bitrate_kbps:1500},
 balanced:{max_width:1280,quality:68,fps:24,max_bitrate_kbps:3500},
 hd:{max_width:1920,quality:82,fps:30,max_bitrate_kbps:8000}
}
let rmStreamCfg=(function loadStreamCfg(){
 try{
  const saved=JSON.parse(localStorage.getItem(RM_STREAM_KEY)||'null')
  if(saved&&typeof saved==='object')return Object.assign({preset:'balanced',max_width:1280,quality:68,fps:24,max_bitrate_kbps:0,audio_enabled:false,mute_host:false},saved)
 }catch{}
 return {preset:'balanced',max_width:1280,quality:68,fps:24,max_bitrate_kbps:0,audio_enabled:false,mute_host:false}
})()

let rmBridge=null
let rmConnected=false
let rmAllowDesktop=true
let rmTargetOS=''
let rmReadOnly=false
let rmDesktopViewOnly=false
let rmFilesOnly=true
let rmElevated=false
let rmTrustedSession=false
let rmCurrentHostMeta=null
let rmUploadedPaths=new Set()
let rmPendingDel=null
let rmDesktopOpen=false
let rmLandscape=true
let rmManualOrient=false
let rmDrawerOpen=false
let rmDrawerOpenedAt=0
let rmCodeVisible=false
let rmWS=null
let rmStreamToken=0
let rmStreamLive=false
let rmPendingMeta=null
let rmPendingAudioMeta=null
let rmPendingBinKind=''
let rmAudioCtx=null
let rmAudioNextTime=0
let rmHostMutedLive=false
let rmDecoding=false
let rmDrawQueue=[]
let rmNeedKeyframe=false
let rmControlMode=true
let rmTouchMode='trackpad' // 'trackpad' | 'direct'
let rmDragLocked=false
let rmScrollRailOpen=false
let rmCurX=640,rmCurY=360,rmCurInit=false
let rmPointerOutside=false
let rmZoom=1,rmPanX=0,rmPanY=0
let rmStatusTimer=null
let rmFabIdleTimer=null
let rmTapRingTimer=null
let rmCurDir=''
let rmEntries=[]
let rmNotifiedDone=new Set()

function rmSegEls(){return RM_SEG_IDS.map(id=>mobile(id))}
function rmGetPairID(){return [0,1,2].map(i=>(mobile(RM_SEG_IDS[i])?.value||'').replace(/\D/g,'')).join('')}
function rmGetPairCode(){return [3,4].map(i=>(mobile(RM_SEG_IDS[i])?.value||'').toUpperCase().replace(/[^A-Z0-9]/g,'')).join('')}
function rmClearPairCode(){
 if(mobile('rmCodeSeg0'))mobile('rmCodeSeg0').value=''
 if(mobile('rmCodeSeg1'))mobile('rmCodeSeg1').value=''
}

function rmDistributeFrom(startIdx,raw){
 const els=rmSegEls()
 let idx=startIdx
 const isID=startIdx<3
 let clean=isID?String(raw||'').replace(/\D/g,''):String(raw||'').toUpperCase().replace(/[^A-Z0-9]/g,'')
 const endIdx=isID?2:4
 while(idx<=endIdx&&clean.length>0){
  const take=RM_SEG_LENS[idx]
  els[idx].value=clean.slice(0,take)
  clean=clean.slice(take)
  if(els[idx].value.length===take&&idx<4)idx++
  else break
 }
 const target=els[Math.min(idx,4)]
 if(target){
  target.focus()
  try{target.setSelectionRange(target.value.length,target.value.length)}catch{}
 }
}

function rmOnSegInput(e){
 if(e.isComposing)return
 const el=e.target
 const idx=parseInt(el.getAttribute('data-idx'),10)
 const isID=idx<3
 const maxLen=RM_SEG_LENS[idx]
 const cleaned=isID?el.value.replace(/\D/g,''):el.value.toUpperCase().replace(/[^A-Z0-9]/g,'')
 if(cleaned.length>maxLen){
  rmDistributeFrom(idx,cleaned)
  return
 }
 el.value=cleaned
 if(cleaned.length===maxLen&&idx<4){
  const next=mobile(RM_SEG_IDS[idx+1])
  if(next){next.focus();next.select()}
 }
}

function rmOnSegKey(e){
 const el=e.target
 const idx=parseInt(el.getAttribute('data-idx'),10)
 if(e.key==='Backspace'&&el.value.length===0&&idx>0){
  e.preventDefault()
  const prev=mobile(RM_SEG_IDS[idx-1])
  if(prev){prev.focus();try{prev.setSelectionRange(prev.value.length,prev.value.length)}catch{}}
  return
 }
 if(e.key==='Enter'){
  e.preventDefault()
  rmConnect()
 }
}

function rmApplyPastedPair(txt,fallbackIdx){
 if(!txt||!txt.trim())return false
 const mID=txt.match(/(?:识别码|ID)[^0-9]*([0-9][0-9\s-]{5,14}[0-9])/i)
 const mCode=txt.match(/(?:验证码|Code)[^A-Za-z0-9]*([A-Za-z0-9]{4}[-\s]?[A-Za-z0-9]{4})/i)
 if(mID&&mCode){
  rmDistributeFrom(0,mID[1])
  rmDistributeFrom(3,mCode[1])
  return true
 }
 if(mID&&fallbackIdx===undefined){rmDistributeFrom(0,mID[1]);return true}
 if(mCode&&fallbackIdx===undefined){rmDistributeFrom(3,mCode[1]);return true}
 if(fallbackIdx!==undefined){
  rmDistributeFrom(fallbackIdx,txt)
  return true
 }
 const idOnly=txt.match(/\b(\d{3}[\s-]?\d{3}[\s-]?\d{3})\b/)
 const codeOnly=txt.match(/\b([A-HJ-NP-Z2-9]{4}[-\s]?[A-HJ-NP-Z2-9]{4})\b/i)
 if(idOnly)rmDistributeFrom(0,idOnly[1])
 if(codeOnly)rmDistributeFrom(3,codeOnly[1])
 return !!(idOnly||codeOnly)
}

function rmOnSegPaste(e){
 const txt=(e.clipboardData||window.clipboardData)?.getData('text')||''
 const idx=parseInt(e.target.getAttribute('data-idx'),10)
 if(txt){
  e.preventDefault()
  rmApplyPastedPair(txt,idx)
 }
}

function rmPastePairing(){
 try{
  const raw=(AndroidBridge.readClipboard&&AndroidBridge.readClipboard())||''
  if(!raw.trim()){showAlert('warn','剪贴板为空','请先复制目标设备的识别码、验证码或绑定码',2400);return}
  if(raw.includes('AR-TRUST:')){rmConnectBind(raw);return}
  if(rmApplyPastedPair(raw))showAlert('ok','已填入配对信息','',1800)
  else showAlert('warn','未识别到配对码','请手动输入识别码和验证码',2400)
 }catch(e){showAlert('err','读取剪贴板失败',e.message,2800)}
}

function rmPasteBindCode(){
 try{
  let raw=(AndroidBridge.readClipboard&&AndroidBridge.readClipboard())||''
  if(!raw.includes('AR-TRUST:')){
   raw=window.prompt('请粘贴电脑端生成的一次性绑定码（AR-TRUST:...）：',raw||'')||''
  }
  if(!raw.trim())return
  rmConnectBind(raw)
 }catch(e){showAlert('err','读取绑定码失败',e.message,2800)}
}

// Saved trusted hosts for 1-tap passwordless direct connect (metadata ONLY, never secrets/codes)
function rmLoadTrustedHosts(){
 try{
  const arr=JSON.parse(localStorage.getItem(RM_TRUSTED_KEY)||'[]')
  return Array.isArray(arr)?arr:[]
 }catch{return []}
}
function rmSaveTrustedHost(h){
 if(!h||!h.device_id)return
 const id=String(h.device_id).replace(/\D/g,'')
 if(id.length<6)return
 const srv=String(h.server||'').trim()
 const hosts=rmLoadTrustedHosts()
 const existing=hosts.find(x=>x.device_id===id&&x.server===srv)
 // A probe has no installation ID. Keep the one learned during the last connection.
 const instance=String(h.instance_id||existing?.instance_id||'')
 const stale=new Set(hosts.filter(x=>instance&&srv&&x.server===srv&&x.instance_id===instance&&x.device_id!==id).map(x=>x.device_id))
 const list=hosts.filter(x=>!(x.server===srv&&(x.device_id===id||stale.has(x.device_id))))
 if(stale.size){
  const recent=rmLoadRecent().filter(r=>!stale.has(r.id)||(r.server&&r.server!==srv))
  localStorage.setItem(RM_RECENT_KEY,JSON.stringify(recent))
  for(const old of stale)delete rmProbeMap[old]
 }
 list.unshift({device_id:id,instance_id:instance,hostname:String(h.hostname||id),os:String(h.os||''),server:srv,tls_pin:String(h.tls_pin||'')})
 try{localStorage.setItem(RM_TRUSTED_KEY,JSON.stringify(list.slice(0,12)))}catch{}
 rmRenderRecent()
}
function rmRemoveTrustedHost(i){
 const list=rmLoadTrustedHosts()
 list.splice(i,1)
 try{localStorage.setItem(RM_TRUSTED_KEY,JSON.stringify(list))}catch{}
 rmRenderRecent()
}
function rmRenderTrustedHosts(){ rmRenderRecent() }

function rmPasteInto(kind){
 try{
  const raw=(AndroidBridge.readClipboard&&AndroidBridge.readClipboard())||''
  if(!raw.trim()){showAlert('warn','剪贴板为空','',1800);return}
  rmApplyPastedPair(raw,kind==='id'?0:3)
 }catch(e){showAlert('err','读取剪贴板失败',e.message,2800)}
}

function rmToggleCodeVisible(){
 rmCodeVisible=!rmCodeVisible
 for(const id of ['rmCodeSeg0','rmCodeSeg1']){
  const el=mobile(id)
  if(el)el.type=rmCodeVisible?'text':'password'
 }
 const btn=mobile('rmCodeEye')
 if(btn){
  btn.title=rmCodeVisible?'隐藏验证码':'显示验证码'
  btn.setAttribute('aria-label',btn.title)
 }
}

function rmSyncRelaySummary(){
 const el=mobile('rmRelaySummary')
 if(!el)return
 const custom=(mobile('rmServer')?.value||'').trim()
 const def=(cur.settings&&cur.settings.server)||''
 const srv=custom||def
 el.textContent=srv?('中继：'+srv.replace(/^wss?:\/\//i,'')):'未配置中继（请先在设置页填写）'
}

// Recent devices (device metadata ONLY, never pairing code)
function rmLoadRecent(){
 try{
  const arr=JSON.parse(localStorage.getItem(RM_RECENT_KEY)||'[]')
  return Array.isArray(arr)?arr:[]
 }catch{return []}
}
function rmSaveRecent(item){
 if(!item||!item.id)return
 const cleanID=String(item.id).replace(/\D/g,'')
 if(cleanID.length<6)return
 const list=rmLoadRecent().filter(r=>r.id!==cleanID)
 list.unshift({id:cleanID,server:item.server||"",name:String(item.name||cleanID),os:String(item.os||'')})
 try{localStorage.setItem(RM_RECENT_KEY,JSON.stringify(list.slice(0,8)))}catch{}
 rmRenderRecent()
}
function rmClearRecent(){
 try{localStorage.removeItem(RM_RECENT_KEY)}catch{}
 rmRenderRecent()
 showAlert('ok','已清除最近连接记录','',1800)
}
let rmProbeMap={}
let rmProbing=false
let rmUnifiedCache=[]

function rmMergedDevices(){
 const byID=new Map()
 for(const h of rmLoadTrustedHosts()){
  const id=String(h.device_id||'').replace(/\D/g,'')
  if(id.length!==9)continue
  byID.set(id,{id,name:h.hostname||id,os:h.os||'',server:h.server||'',tls_pin:h.tls_pin||'',trusted:true})
 }
 for(const r of rmLoadRecent()){
  const id=String(r.id||'').replace(/\D/g,'')
  if(id.length!==9)continue
  const old=byID.get(id)
  if(old){
   if(!old.name||old.name===id)old.name=r.name||id
   if(!old.os&&r.os)old.os=r.os
  }else{
   byID.set(id,{id,name:r.name||id,os:r.os||'',server:'',tls_pin:'',trusted:false})
  }
 }
 return [...byID.values()]
}

async function rmProbeDevices(manual){
 if(rmProbing)return
 const items=rmMergedDevices()
 if(!items.length){
  if(manual)showAlert('warn','暂无设备记录可刷新','',1800)
  return
 }
 rmProbing=true
 const btn=mobile('rmBtnProbe')
 if(btn){btn.disabled=true;btn.textContent='刷新中...'}
 try{
  const server=(mobile('rmServer')?.value||'').trim()
  const res=await rmAPI('/api/probe-devices',{method:'POST',json:{server,device_ids:items.map(d=>d.id)}})
  let idle=0,busy=0
  for(const st of (res.statuses||[])){
   rmProbeMap[st.device_id]=st
   if(st.trusted){
    rmSaveTrustedHost({device_id:st.device_id,hostname:st.hostname||st.device_id,os:st.os||'',server:res.server||server,tls_pin:res.tls_pin||''})
    if(st.online){
     if(st.busy)busy++
     else idle++
    }
   }
  }
  rmRenderRecent()
  if(manual)showAlert('ok','设备状态已刷新',idle+' 台可直连'+(busy?'，'+busy+' 台已被控':''),2200)
 }catch(e){
  if(manual)showAlert('err','刷新状态失败',e.message,3200)
 }finally{
  rmProbing=false
  if(btn){btn.disabled=false;btn.textContent='刷新状态'}
 }
}

async function rmForgetDevice(i){
 const d=rmUnifiedCache[i]
 if(!d||!await appConfirm('移除本机连接记录？',d.name+' ('+d.id+') 将从本机的直连和最近记录中移除，不会修改对方的白名单。'))return
 const keep=h=>h.device_id!==d.id||h.server!==d.server
 localStorage.setItem(RM_TRUSTED_KEY,JSON.stringify(rmLoadTrustedHosts().filter(keep)))
 localStorage.setItem(RM_RECENT_KEY,JSON.stringify(rmLoadRecent().filter(r=>r.id!==d.id||(d.server&&r.server&&r.server!==d.server))))
 delete rmProbeMap[d.id]
 rmRenderRecent()
}

function rmUseRecentIdx(i){
 const d=rmUnifiedCache[i]
 if(!d)return
 rmDistributeFrom(0,d.id)
 rmClearPairCode()
 mobile('rmCodeSeg0')?.focus()
}

async function rmConnectDirectIdx(i){
 const d=rmUnifiedCache[i]
 if(!d)return
 const errEl=mobile('rmPairErr')
 errEl?.classList.add('hidden')
 showAlert('ok','正在免密直连...',d.name||d.id,1800)
 try{
  const srv=d.server||(mobile('rmServer')?.value||'').trim()
  const res=await rmAPI('/api/connect-trusted',{method:'POST',json:{id:d.id,server:srv,tls_pin:d.tls_pin||''}})
  rmApplyConnectedSession(res,d.id,true)
  showAlert('ok','白名单免密直连成功',res.target?.hostname||d.name,2200)
 }catch(e){
  if(errEl){errEl.textContent=e.message;errEl.classList.remove('hidden')}
  showAlert('err','免密直连失败',e.message,4000)
  rmProbeDevices(false)
 }
}

function rmRenderRecent(){
 const wrap=mobile('rmRecentWrap'),listEl=mobile('rmRecentList')
 if(!wrap||!listEl)return
 const list=rmMergedDevices()
 const rankOf=d=>{
  const p=rmProbeMap[d.id]
  if(p&&p.trusted&&p.online&&!p.busy)return 0
  if(p&&p.trusted&&p.online&&p.busy)return 1
  if(d.trusted||p?.trusted)return 2
  return 3
 }
 list.sort((a,b)=>rankOf(a)-rankOf(b))
 rmUnifiedCache=list
 wrap.classList.toggle('hidden',!list.length)
 if(!list.length)return
 listEl.innerHTML=list.map((d,i)=>{
  const p=rmProbeMap[d.id]
  const isTrusted=!!(d.trusted||p?.trusted)
  const os=p?.os||d.os||''
  const name=p?.hostname||d.name||d.id
  const fmtID=d.id.length===9?d.id.replace(/(\d{3})(\d{3})(\d{3})/,'$1 $2 $3'):d.id
  const ic=(os==='android'||os==='linux')?'phone':'devices'
  let badge='', btnHtml=''
  if(p&&p.trusted&&p.online&&p.busy){
   badge='<span class="wl-badge warn">已被控</span>'
   btnHtml='<button class="mini-act" disabled>已被控</button>'
  }else if(p&&p.trusted&&p.online){
   badge='<span class="wl-badge ok">在线 · 可直连</span>'
   btnHtml=`<button class="mini-act primary" onclick="event.stopPropagation();rmConnectDirectIdx(${i})">直连</button>`
  }else if(isTrusted){
   badge=p?'<span class="wl-badge">离线 · 白名单</span>':'<span class="wl-badge ok">白名单</span>'
   btnHtml=`<button class="mini-act primary" onclick="event.stopPropagation();rmConnectDirectIdx(${i})">直连</button>`
  }else{
   badge='<span class="wl-badge">需验证码</span>'
   btnHtml=`<button class="mini-act" onclick="event.stopPropagation();rmUseRecentIdx(${i})">填入</button>`
  }
  const rowClick=(isTrusted&&!(p&&p.online&&p.busy))?`rmConnectDirectIdx(${i})`:(!isTrusted?`rmUseRecentIdx(${i})`:'')
  return `<div class="line rm-recent-row" ${rowClick?`onclick="${rowClick}"`:''}><div class="rm-recent-ic">${glyph(ic)}</div><div class="grow"><b>${esc(name)}</b><small>${os?esc(os)+' · ':''}${esc(fmtID)}</small><div class="wl-badges">${badge}</div></div>${btnHtml}<button class="mini-act" onclick="event.stopPropagation();rmForgetDevice(${i})">移除</button></div>`
 }).join('')
}

function rmEnsureBridge(force){
 if(!force&&rmBridge&&rmBridge.ok){
  // Always verify liveness via Java's <1ms fast-path so settings changes or killed processes recover automatically.
 }
 try{
  const res=JSON.parse(AndroidBridge.ensureRemoteBridge())
  if(!res||!res.ok){
   rmBridge=null
   throw Error(res?.error||'本地远控服务启动失败')
  }
  rmBridge=res
  return res
 }catch(e){
  rmBridge=null
  throw Error(e.message||'无法启动本地远控服务')
 }
}

async function rmAPI(path,opts={}){
 const callOnce=async(force)=>{
  const b=rmEnsureBridge(force)
  const headers=Object.assign({'X-AgentRelay-Token':b.token},opts.headers||{})
  const init={method:opts.method||'GET',headers,signal:opts.signal}
  if(opts.json!==undefined){
   headers['Content-Type']='application/json'
   init.body=JSON.stringify(opts.json)
  }else if(opts.body!==undefined){
   init.body=opts.body
  }
  const resp=await fetch(b.http_url+path,init)
  const data=await resp.json().catch(()=>({}))
  if(!resp.ok)throw Object.assign(Error(data.error||('HTTP '+resp.status)),{code:data.error_code})
  return data
 }
 try{
  return await callOnce(false)
 }catch(e){
  const msg=String(e?.message||e||'')
  if(opts.signal?.aborted || path==='/api/fs/copy' || path==='/api/fs/move')throw e
  if(e?.name==='TypeError'||/failed to fetch|networkerror|load failed/i.test(msg)){
   rmBridge=null
   return await callOnce(true)
  }
  throw e
 }
}

function rmApplyConnectedSession(res,fallbackID,saveTrusted){
 rmConnected=true
 const t=res.target||{},info=res.sys_info||{}
 rmAllowDesktop=!!info.allow_desktop
 rmDesktopViewOnly=!!info.desktop_view_only
 rmTargetOS=String(t.os||info.os||'').toLowerCase()
 rmReadOnly=!!info.read_only||!!info.permissions?.file_read_only||info.permissions?.allow_files===false
 rmFilesOnly=info.files_only!==false
 rmElevated=!!info.elevated
 rmTrustedSession=!!info.trusted||saveTrusted
 const hostID=t.device_id||info.host_device_id||fallbackID||''
 const peerLabel=t.hostname||hostID||'目标设备'
 rmCurrentHostMeta={device_id:hostID,instance_id:info.host_instance_id||"",hostname:peerLabel,os:t.os||info.os||'',server:res.server||'',tls_pin:res.tls_pin||''}
 rmUploadedPaths.clear()
 rmSaveRecent({id:hostID,server:rmCurrentHostMeta.server,name:peerLabel,os:t.os||''})
 if(rmTrustedSession&&hostID)rmSaveTrustedHost(rmCurrentHostMeta)
 mobile('rmPairSection').classList.add('hidden')
 mobile('rmConnected').classList.remove('hidden')
 mobile('rmPeerTitle').textContent=peerLabel
 mobile('rmDrawerPeer').textContent=peerLabel
 rmSyncSessionPermUI()
 rmStartStatusPoll()
 rmLoadDir('')
 if(rmAllowDesktop)rmEnterDesktop()
}

function rmGetMissingPerms(){
 const canDesktopTarget=!rmTargetOS||rmTargetOS==='windows'||rmTargetOS==='linux'||rmTargetOS==='android'
 const needWrite=!!rmReadOnly
 const needDesktop=canDesktopTarget&&(!rmAllowDesktop||!!rmDesktopViewOnly)
 const needExec=!!rmFilesOnly
 return {needWrite,needDesktop,needExec,any:needWrite||needDesktop||needExec}
}

function rmSyncSessionPermUI(){
 const tags=[]
 if(rmTrustedSession)tags.push('白名单')
 if(rmElevated)tags.push('已单次提权')
 if(rmReadOnly)tags.push('只读')
 else tags.push('文件读写')
 if(rmAllowDesktop)tags.push(rmDesktopViewOnly?'桌面仅查看':'桌面操控')
 if(!rmFilesOnly)tags.push('含命令')
 mobile('rmPeerMeta').textContent=`${rmTargetOS||'PC'} · ${tags.join(' / ')}`
 mobile('rmEnterDesktopBtn')?.classList.toggle('hidden',!rmAllowDesktop)
 const miss=rmGetMissingPerms()
 const canElev=rmConnected&&miss.any
 mobile('rmElevateBtn')?.classList.toggle('hidden',!canElev)
 mobile('rmDrawerElevBtn')?.classList.toggle('hidden',!canElev)
}

async function rmConnect(){
 const btn=mobile('rmConnectBtn')
 const errEl=mobile('rmPairErr')
 const id=rmGetPairID()
 const code=rmGetPairCode()
 const server=(mobile('rmServer')?.value||'').trim()
 errEl.classList.add('hidden')
 if(id.length<6||code.length<4){
  errEl.textContent='请填写完整的 9 位识别码和 8 位验证码'
  errEl.classList.remove('hidden')
  return
 }
 btn.disabled=true
 btn.textContent='连接中...'
 try{
  const res=await rmAPI('/api/connect',{method:'POST',json:{server,id,code}})
  rmClearPairCode()
  rmApplyConnectedSession(res,id,false)
  showAlert('ok','已连接目标设备',res.target?.hostname||id,2000)
 }catch(e){
  errEl.textContent=e.message
  errEl.classList.remove('hidden')
  showAlert('err','连接失败',e.message,3800)
 }finally{
  btn.disabled=false
  btn.textContent='连接设备 →'
 }
}

async function rmConnectTrusted(i){
 const h=rmLoadTrustedHosts()[i]
 if(!h)return
 const errEl=mobile('rmPairErr')
 errEl?.classList.add('hidden')
 showAlert('ok','正在免密直连...',h.hostname||h.device_id,1800)
 try{
  const res=await rmAPI('/api/connect-trusted',{method:'POST',json:{id:h.device_id,server:h.server||'',tls_pin:h.tls_pin||''}})
  rmApplyConnectedSession(res,h.device_id,true)
  showAlert('ok','白名单免密直连成功',res.target?.hostname||h.hostname,2200)
 }catch(e){
  if(errEl){errEl.textContent=e.message;errEl.classList.remove('hidden')}
  showAlert('err','免密直连失败',e.message,4000)
 }
}

async function rmConnectBind(inviteRaw){
 const errEl=mobile('rmPairErr')
 errEl?.classList.add('hidden')
 showAlert('ok','正在验证一次性绑定码...','',2000)
 try{
  const server=(mobile('rmServer')?.value||'').trim()
  const res=await rmAPI('/api/connect-bind',{method:'POST',json:{invite:inviteRaw.trim(),server}})
  rmApplyConnectedSession(res,'',true)
  showAlert('ok','绑定成功，下次可免密直连',res.target?.hostname||'',2800)
 }catch(e){
  if(errEl){errEl.textContent=e.message;errEl.classList.remove('hidden')}
  showAlert('err','绑定失败',e.message,4200)
 }
}

function rmOpenElevModal(){
 if(!rmConnected)return
 const miss=rmGetMissingPerms()
 if(!miss.any){
  showAlert('ok','当前会话已拥有全部可用权限','',2200)
  return
 }
 mobile('rmElRowUnlockWrite')?.classList.toggle('hidden',!miss.needWrite)
 mobile('rmElRowDesktopCtrl')?.classList.toggle('hidden',!miss.needDesktop)
 mobile('rmElRowAllowExec')?.classList.toggle('hidden',!miss.needExec)
 mobile('rmElUnlockWrite').checked=miss.needWrite
 mobile('rmElDesktopCtrl').checked=miss.needDesktop
 mobile('rmElAllowExec').checked=miss.needExec&&!miss.needWrite&&!miss.needDesktop
 mobile('rmElReason').value=''
 mobile('rmElevModal').classList.remove('hidden')
}
function rmCloseElevModal(){
 mobile('rmElevModal')?.classList.add('hidden')
}
async function rmSubmitElevation(){
 const btn=mobile('rmBtnElevSubmit')
 const miss=rmGetMissingPerms()
 const reqWrite=miss.needWrite&&!!mobile('rmElUnlockWrite').checked
 const reqDesktop=miss.needDesktop&&!!mobile('rmElDesktopCtrl').checked
 const reqExec=miss.needExec&&!!mobile('rmElAllowExec').checked
 if(!reqWrite&&!reqDesktop&&!reqExec){
  showAlert('warn','请至少勾选一项要申请的权限','',2200)
  return
 }
 const permissions={allow_files:reqWrite,read_only:!reqWrite,allow_desktop:reqDesktop,allow_exec:reqExec}
 const reason=(mobile('rmElReason').value||'').trim()
 btn.disabled=true
 btn.textContent='等待对方确认...'
 try{
  const res=await rmAPI('/api/elevate',{method:'POST',json:{permissions,reason}})
  rmCloseElevModal()
  if(res.sys_info){
   const info=res.sys_info
   rmAllowDesktop=!!info.allow_desktop
   rmDesktopViewOnly=!!info.desktop_view_only
   if(rmDesktopViewOnly&&rmControlMode)rmSyncControlUI()
   rmReadOnly=!!info.read_only||!!info.permissions?.file_read_only||info.permissions?.allow_files===false
   rmFilesOnly=info.files_only!==false
   rmElevated=!!info.elevated
   rmSyncSessionPermUI()
  }
  showAlert(res.approved?'ok':'warn',res.approved?'单次提权已批准':'提权未通过',res.message||'',3200)
 }catch(e){
  showAlert('err','提权申请失败',e.message,3800)
 }finally{
  btn.disabled=false
  btn.textContent='发送提权申请'
 }
}

async function rmDisconnect(){
 rmExitDesktop()
 rmStopStatusPoll()
 try{if(rmBridge)await rmAPI('/api/disconnect',{method:'POST'})}catch{}
 rmConnected=false
 rmTargetOS=''
 rmReadOnly=false
 rmUploadedPaths.clear()
 rmCloseDelModal()
 rmCloseFileActModal()
 rmClip=null
 rmSelectMode=false
 rmSelected.clear()
 rmCurDir=''
 rmEntries=[]
 rmSyncFileBars()
 mobile('rmConnected').classList.add('hidden')
 mobile('rmPairSection').classList.remove('hidden')
 rmRenderRecent()
 rmProbeDevices(false)
 showAlert('ok','已断开远程连接','',2000)
}

function rmIsTablet(){
 return Math.min(window.innerWidth||window.screen?.width||0,window.innerHeight||window.screen?.height||0)>=600
}
function rmEnterDesktop(){
 if(!rmConnected)return
 rmDesktopOpen=true
 rmNativeHeight=0
 rmManualOrient=false
 if(rmIsTablet())rmLandscape=false
 else rmLandscape=!(rmTargetOS==='android'||rmTargetOS==='linux')
 if(rmDesktopViewOnly)rmControlMode=false
 rmDrawerOpen=false
 if(rmStreamCfg.audio_enabled)rmAudioUnlock()
 mobile('rmDrawerBackdrop').classList.add('hidden')
 mobile('rmStage').classList.remove('hidden')
 rmLayoutDesktop()
 rmSyncImmersive()
 rmSyncStreamUI()
 rmSyncControlUI()
 rmPlaceFab()
 rmStartStream()
}

function rmExitDesktop(){
 if(!rmDesktopOpen&&!rmWS)return
 rmDesktopOpen=false
 rmDrawerOpen=false
 mobile('rmDrawerBackdrop').classList.add('hidden')
 mobile('rmStage').classList.add('hidden')
 rmStopStream()
 rmResetZoom()
 try{
  if(AndroidBridge.setImmersiveMode)AndroidBridge.setImmersiveMode(false,false)
  else if(AndroidBridge.setLandscapeFullscreen)AndroidBridge.setLandscapeFullscreen(false)
 }catch{}
}

function rmExitToFiles(){
 rmExitDesktop()
 if(rmConnected)rmLoadDir(rmCurDir)
}

function rmSyncImmersive(){
 try{
  if(AndroidBridge.setImmersiveMode)AndroidBridge.setImmersiveMode(rmDesktopOpen,rmLandscape)
  else if(AndroidBridge.setLandscapeFullscreen)AndroidBridge.setLandscapeFullscreen(rmDesktopOpen&&rmLandscape)
 }catch{}
 const ob=mobile('rmOrientBtn')
 if(ob){
  ob.classList.toggle('active',rmLandscape)
  const k=ob.querySelector('.rm-tile-k')
  if(k)k.textContent=rmLandscape?'横屏':'竖屏'
 }
}

function rmToggleOrientation(){
 rmManualOrient=true
 rmLandscape=!rmLandscape
 rmApplyConfig()
 rmResetZoom()
 rmSyncImmersive()
 setTimeout(rmPlaceFab,180)
}

function rmOpenDrawer(){
 rmCloseKeyboard()
 if(!rmDesktopOpen)return
 rmDrawerOpen=true
 rmDrawerOpenedAt=performance.now()
 rmWakeFab()
 rmSyncStreamUI()
 rmSyncControlUI()
 mobile('rmDrawerBackdrop').classList.remove('hidden')
}

function rmCloseDrawer(){
 rmDrawerOpen=false
 mobile('rmDrawerBackdrop').classList.add('hidden')
 rmScheduleFabIdle()
}

function rmOnDrawerBackdropClick(e){
 if(e.target!==mobile('rmDrawerBackdrop'))return
 if(performance.now()-rmDrawerOpenedAt<280)return
 rmCloseDrawer()
}

window.handleMobileRemoteBack=()=>{
 if(mobile('rmStage').classList.contains('typing')){rmCloseKeyboard();return}
 if(rmDrawerOpen){rmCloseDrawer();return}
 if(rmDesktopOpen){rmExitDesktop();return}
}
window.exitMobileRemoteFullscreen=()=>{if(rmDesktopOpen)rmExitDesktop()}

function rmOnEnterTab(){
 rmSyncRelaySummary()
 rmRenderRecent()
 if(!rmConnected)rmProbeDevices(false)
 if(rmConnected&&!rmStatusTimer)rmStartStatusPoll()
 if(rmConnected&&!rmDesktopOpen&&!rmEntries.length)rmLoadDir(rmCurDir)
}

function rmOnLeaveTab(){
 if(rmDesktopOpen)rmExitDesktop()
}

function rmSetStatus(kind,text){
 const cls=kind==='ok'?' ok':kind==='err'?' err':''
 const d=mobile('rmDot'),s=mobile('rmStatus'),fd=mobile('rmFabDot')
 if(d)d.className='dot'+cls
 if(fd)fd.className='rm-fab-dot'+cls
 if(s)s.textContent=text
}

function rmShowOverlay(title,desc){
 mobile('rmOverlay').classList.remove('hidden')
 mobile('rmOvTitle').textContent=title
 mobile('rmOvDesc').textContent=desc||''
}
function rmHideOverlay(){mobile('rmOverlay').classList.add('hidden')}

const rmInteraction=new DesktopInteraction({
 correct(point){
  rmPointerOutside=rmInteraction.separate&&!point
  if(!rmControlMode||rmTouchMode!=='trackpad')return
  if(point){rmCurX=point.x;rmCurY=point.y}
  rmUpdateCursorEl()
 },
 changed:()=>rmApplyConfig(),
 recover(){
  rmDrawQueue=[];rmNeedKeyframe=true
  rmSend({type:'force_frame'})
 }
})

function rmSend(obj){
 if(rmDesktopViewOnly&&(obj.type==='key'||obj.type==='mouse'))return false
 if(!rmWS||rmWS.readyState!==WebSocket.OPEN)return false
 if (rmInteraction.blocked && (obj.type === 'mouse' || obj.type === 'key') && obj.op !== 'up') return false
  rmInteraction.input(obj)
 try{rmWS.send(JSON.stringify(obj));return true}catch{return false}
}

function rmSaveStreamCfg(){
 try{localStorage.setItem(RM_STREAM_KEY,JSON.stringify(rmStreamCfg))}catch{}
}

function rmFmtBitrate(kbps){
 if(!kbps||kbps<=0)return '自动'
 return (kbps/1000).toFixed(kbps%1000===0?0:1)+' Mbps'
}

function rmSyncStreamUI(){
 const preset=rmStreamCfg.preset||'custom'
 for(const b of document.querySelectorAll('#rmPresetChips button')){
  b.classList.toggle('active',b.dataset.preset===preset)
 }
 for(const b of document.querySelectorAll('#rmWidthChips button')){
  b.classList.toggle('active',Number(b.dataset.w)===Number(rmStreamCfg.max_width))
 }
 const fpsR=mobile('rmFpsRange'),brR=mobile('rmBitrateRange')
 if(fpsR)fpsR.value=String(rmStreamCfg.fps)
 if(brR)brR.value=String(rmStreamCfg.max_bitrate_kbps||0)
 if(mobile('rmFpsVal'))mobile('rmFpsVal').textContent=rmStreamCfg.fps+' FPS'
 if(mobile('rmBitrateVal'))mobile('rmBitrateVal').textContent=rmFmtBitrate(rmStreamCfg.max_bitrate_kbps)
 rmSyncAudioUI()
}

function rmSyncAudioUI(){
 const ab=mobile('rmAudioBtn'),mb=mobile('rmMuteHostBtn')
 if(ab){
  ab.classList.toggle('active',!!rmStreamCfg.audio_enabled)
  ab.textContent=rmStreamCfg.audio_enabled?'声音：开':'声音：关'
 }
 if(mb){
  mb.classList.toggle('active',!!rmStreamCfg.mute_host)
  mb.textContent=rmStreamCfg.mute_host?(rmHostMutedLive?'静音电脑：已屏蔽':'静音电脑：开'):'静音电脑：关'
 }
}

function rmAudioUnlock(){
 const AC=window.AudioContext||window.webkitAudioContext
 if(!AC)return null
 if(!rmAudioCtx){
  try{rmAudioCtx=new AC()}catch{return null}
 }
 if(rmAudioCtx.state==='suspended'){
  try{rmAudioCtx.resume()}catch{}
 }
 return rmAudioCtx
}

function rmAudioStop(){
 rmAudioNextTime=0
 rmHostMutedLive=false
 if(rmAudioCtx){
  try{rmAudioCtx.close()}catch{}
  rmAudioCtx=null
 }
 rmSyncAudioUI()
}

function rmAudioPlayPCM(buf,sampleRate,channels){
 if(!rmStreamCfg.audio_enabled||!buf||!buf.byteLength)return
 const ctx=rmAudioUnlock()
 if(!ctx)return
 const ch=Math.max(1,channels||2)
 const sr=Math.max(8000,sampleRate||24000)
 const frames=Math.floor(buf.byteLength/(ch*2))
 if(frames<=0)return
 const view=new DataView(buf)
 const audioBuf=ctx.createBuffer(ch,frames,sr)
 for(let c=0;c<ch;c++){
  const out=audioBuf.getChannelData(c)
  for(let i=0;i<frames;i++){
   out[i]=view.getInt16((i*ch+c)*2,true)/32768
  }
 }
 const now=ctx.currentTime
 if(rmAudioNextTime<now||rmAudioNextTime-now>0.24){
  rmAudioNextTime=now+0.055
 }
 const src=ctx.createBufferSource()
 src.buffer=audioBuf
 src.connect(ctx.destination)
 src.start(rmAudioNextTime)
 rmAudioNextTime+=audioBuf.duration
}

function rmToggleAudio(){
 rmStreamCfg.audio_enabled=!rmStreamCfg.audio_enabled
 if(rmStreamCfg.audio_enabled){
  rmAudioUnlock()
 }else{
  rmAudioStop()
 }
 rmSaveStreamCfg()
 rmSyncAudioUI()
 rmSend({type:'config',audio_enabled:!!rmStreamCfg.audio_enabled,mute_host:!!rmStreamCfg.mute_host})
}

function rmToggleMuteHost(){
 rmStreamCfg.mute_host=!rmStreamCfg.mute_host
 rmSaveStreamCfg()
 rmSyncAudioUI()
 rmSend({type:'config',audio_enabled:!!rmStreamCfg.audio_enabled,mute_host:!!rmStreamCfg.mute_host})
}

function rmSelectPreset(name){
 if(rmPresets[name]){
  const p=rmPresets[name]
  rmStreamCfg=Object.assign({},rmStreamCfg,{preset:name,max_width:p.max_width,quality:p.quality,fps:p.fps,max_bitrate_kbps:p.max_bitrate_kbps})
 }else{
  rmStreamCfg.preset='custom'
 }
 rmSaveStreamCfg()
 rmSyncStreamUI()
 rmApplyConfig()
}

function rmOnSliderInput(){
 rmStreamCfg.preset='custom'
 rmStreamCfg.fps=parseInt(mobile('rmFpsRange').value,10)||24
 rmStreamCfg.max_bitrate_kbps=parseInt(mobile('rmBitrateRange').value,10)||0
 rmSyncStreamUI()
}
function rmOnSliderCommit(){
 rmOnSliderInput()
 rmSaveStreamCfg()
 rmApplyConfig()
}
function rmQuickFps(v){
 rmStreamCfg.preset='custom'
 rmStreamCfg.fps=v
 rmSaveStreamCfg()
 rmSyncStreamUI()
 rmApplyConfig()
}
function rmQuickBitrate(kbps){
 rmStreamCfg.preset='custom'
 rmStreamCfg.max_bitrate_kbps=kbps
 rmSaveStreamCfg()
 rmSyncStreamUI()
 rmApplyConfig()
}
function rmSelectWidth(w){
 rmStreamCfg.preset='custom'
 rmStreamCfg.max_width=w
 rmStreamCfg.quality=w>=1920?82:w>=1280?70:56
 rmSaveStreamCfg()
 rmSyncStreamUI()
 rmApplyConfig()
}

function rmApplyConfig(){
 if(!rmWS||rmWS.readyState!==WebSocket.OPEN)return
 globalThis.rmCancelTouch?.()
 rmInteraction.cancelMove()
 rmReleaseDragLock()
 rmReleaseHardwareInputs()
 rmDrawQueue=[];rmNeedKeyframe=true
 const disp=parseInt(mobile('rmDisplay')?.value??'0',10)
 rmSend({
  type:'config',
  display_id:Number.isNaN(disp)?0:disp,
  max_width:rmStreamCfg.max_width||1280,
  quality:rmStreamCfg.quality||70,
  fps:rmStreamCfg.fps||24,
  max_bitrate_kbps:rmStreamCfg.max_bitrate_kbps||0,
  audio_enabled:!!rmStreamCfg.audio_enabled,
  mute_host:!!rmStreamCfg.mute_host,
  input_window: rmControlMode&&!rmDesktopViewOnly && mobile('rmPipeline')?.checked ? 2 : 1,
    ...rmInteraction.configure(rmTargetOS!=='android'&&rmTargetOS!=='linux'&&rmControlMode&&!rmDesktopViewOnly&&rmTouchMode==='trackpad'&&mobile('rmSeparate').checked)
 })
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
  a.textContent='全部屏幕'
  sel.append(a)
 }
 if([...sel.options].some(o=>o.value===prev))sel.value=prev
}

function rmUpdateCursorEl(){
 const c=mobile('rmCursor'),cv=mobile('rmCanvas')
 if(!c||!cv||!cv.width||!cv.height)return
 const nativePointer=rmTargetOS==='windows'
 const show=rmTouchMode==='trackpad'&&rmStreamLive&&rmControlMode&&!rmPointerOutside&&(!nativePointer||rmInteraction.separate)
 c.classList.toggle('hidden',!show)
 c.classList.toggle('dragging',rmDragLocked)
 if(show){
  c.style.left=(rmCurX*100/Math.max(1,cv.width-1))+'%'
  c.style.top=(rmCurY*100/Math.max(1,cv.height-1))+'%'
 }
}

function rmShowTapRing(clientX,clientY,isRight){
 const el=mobile('rmTapRing')
 if(!el)return
 clearTimeout(rmTapRingTimer)
 el.className='rm-tap-ring'+(isRight?' right':'')
 el.style.left=clientX+'px'
 el.style.top=clientY+'px'
 el.classList.remove('hidden')
 requestAnimationFrame(()=>el.classList.add('show'))
 rmTapRingTimer=setTimeout(()=>{el.classList.remove('show');el.classList.add('hidden')},240)
}

function rmFitSize(width,height,remoteWidth,remoteHeight){
 if(Math.min(width,height,remoteWidth,remoteHeight)<=0)return null
 const scale=Math.min(width/remoteWidth,height/remoteHeight)
 return {width:remoteWidth*scale,height:remoteHeight*scale}
}

let rmNativeHeight=0,rmKeyboardPortrait=false
function rmNeedsPortrait(width,height){
 return width>height && height<Math.min(215,width*0.32)
}
function rmLayoutDesktop(){
 if(!rmDesktopOpen)return
 const stage=mobile('rmStage'),vp=mobile('rmViewport'),cv=mobile('rmCanvas'),wrap=mobile('rmCanvasWrap')
 const visual=window.visualViewport
 const height=Math.min(window.innerHeight,visual?.height||Infinity,rmNativeHeight||Infinity)
 if(stage.classList.contains('typing')&&!rmKeyboardPortrait&&rmNeedsPortrait(window.innerWidth,height)){
  rmKeyboardPortrait=true
  AndroidBridge.fitKeyboardPortrait?.()
 }
 stage.style.height=height+'px'
 stage.style.top=(visual?.offsetTop||0)+'px'
 const fit=rmFitSize(vp.clientWidth,vp.clientHeight,cv.width,cv.height)
 if(!fit)return
 wrap.style.width=fit.width+'px'
 wrap.style.height=fit.height+'px'
 rmUpdateTransform()
}
window.rmNativeViewport=pixels=>{
 rmNativeHeight=pixels/(window.devicePixelRatio||1)
 rmLayoutDesktop()
}
window.visualViewport?.addEventListener('resize',rmLayoutDesktop)
window.visualViewport?.addEventListener('scroll',rmLayoutDesktop)
window.addEventListener('resize',rmLayoutDesktop)
function rmUpdateTransform(){
 const wrap=mobile('rmCanvasWrap'),btn=mobile('rmZoomResetBtn')
 const vp=mobile('rmViewport')
 if(wrap&&vp){
  const bound=(offset,size,view)=>Math.sign(offset)*Math.min(Math.abs(offset),Math.max(0,(size*rmZoom-view)/2))
  rmPanX=bound(rmPanX,wrap.offsetWidth,vp.clientWidth)
  rmPanY=bound(rmPanY,wrap.offsetHeight,vp.clientHeight)
 }
 if(wrap)wrap.style.transform=`translate3d(${rmPanX}px,${rmPanY}px,0) scale(${rmZoom})`
 if(btn){
  const zoomed=rmZoom>1.05||Math.abs(rmPanX)>8||Math.abs(rmPanY)>8
  btn.classList.toggle('hidden',!zoomed)
  if(zoomed)btn.textContent=rmZoom.toFixed(1)+'× 复位'
 }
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
 if(!rmInteraction.current(meta))return
 meta.received=performance.now()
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
 if(!rmInteraction.begin(next.meta)){rmDrainQueue();return}
 rmDecoding=true
 const cv=mobile('rmCanvas'),ctx=cv.getContext('2d')
 const done=()=>{rmDecoding=false;if(rmDrawQueue.length)rmDrainQueue()}
 const ready=()=>{
  if(next.token!==rmStreamToken||!rmWS||rmWS.readyState!==WebSocket.OPEN)return
  rmStreamLive=true
  if(!rmCurInit)rmLayoutDesktop()
  if(!rmCurInit&&cv.width&&cv.height){rmCurX=Math.round(cv.width/2);rmCurY=Math.round(cv.height/2);rmCurInit=true}
  rmInteraction.painted(next.meta)
  if (!next.meta.incremental) rmInteraction.render(mobile('rmTiming'))
  rmHideOverlay()
  rmSyncControlUI()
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
   if(bad||next.token!==rmStreamToken||!rmInteraction.current(meta)){
    for(const r of rs)if(r.status==='fulfilled'&&r.value?.close)r.value.close()
    if(bad&&next.token===rmStreamToken&&rmInteraction.current(meta)){rmDrawQueue=[];rmNeedKeyframe=true;rmSend({type:'force_frame'})}
    done();return
   }
   rmInteraction.decoded(meta)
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
  if(next.token!==rmStreamToken||!rmInteraction.current(meta)){if(b.close)b.close();done();return}
  rmInteraction.decoded(meta)
  const w=b.width||b.naturalWidth,h=b.height||b.naturalHeight
  if(w&&h&&(cv.width!==w||cv.height!==h)){
   if(rmStreamLive && (cv.width>cv.height)!==(w>h)){
    globalThis.rmCancelTouch?.()
    rmReleaseDragLock()
    rmReleaseHardwareInputs()
   }
   cv.width=w;cv.height=h
   if(!rmManualOrient&&!rmIsTablet()){
    const wantLandscape=w>h
    if(wantLandscape!==rmLandscape){
     rmLandscape=wantLandscape
     rmResetZoom()
     rmSyncImmersive()
     rmSyncControlUI()
     setTimeout(rmPlaceFab,180)
    }
   }
   rmLayoutDesktop()
   rmCurX=Math.min(rmCurX,w-1);rmCurY=Math.min(rmCurY,h-1)
  }
  ctx.drawImage(b,0,0)
  if(b.close)b.close()
  ready();done()
 }).catch(()=>{
  if(next.token===rmStreamToken&&rmInteraction.current(meta))rmInteraction.recover()
  done()
 })
}

function rmStartStream(){
 if(!rmConnected)return
 if(rmWS&&(rmWS.readyState===WebSocket.OPEN||rmWS.readyState===WebSocket.CONNECTING))return
 let b
 try{b=rmEnsureBridge()}catch(e){rmShowOverlay('启动失败',e.message);return}
 rmStreamToken++
 rmInteraction.reset()
 rmPointerOutside=false
 rmCurInit=false
 mobile('rmTiming').textContent='等待画面…'
 rmStreamLive=false
 rmPendingMeta=null
 rmPendingAudioMeta=null
 rmPendingBinKind=''
 rmDrawQueue=[]
 rmNeedKeyframe=true
 rmSetStatus('','连接画面...')
 rmShowOverlay('正在连接远程桌面…','正在拉取屏幕画面')
 rmInteraction.connecting()
 const ws=new WebSocket(`${b.ws_url}/api/desktop/ws?token=${encodeURIComponent(b.token)}`)
 ws.binaryType='blob'
 rmWS=ws
 ws.onopen=()=>{if(rmWS===ws)rmApplyConfig()}
 ws.onmessage=ev=>{
  if(rmWS!==ws)return
  if(typeof ev.data==='string'){
   let msg
   try{msg=JSON.parse(ev.data)}catch{return}
   rmInteraction.sample(msg)
   if(msg.type==='screens')rmPopulateDisplays(msg.displays)
   else if(msg.type==='frame_meta'){
    if(!rmInteraction.receive(msg)){rmPendingMeta=null;rmPendingBinKind='';return}
    rmInteraction.render(mobile('rmTiming'))
    rmPendingMeta=!msg.unchanged&&msg.bytes>0?msg:null
    rmPendingBinKind=rmPendingMeta?'frame':''
    const fpsTxt=msg.unchanged?'静止':`${(msg.fps||0).toFixed(0)} FPS`
    const mbpsTxt=msg.bitrate_kbps?` · ${(msg.bitrate_kbps/1000).toFixed(1)} Mbps`:''
    const statsEl=mobile('rmStats')
    if(statsEl)statsEl.textContent=`${fpsTxt} · 截图 ${msg.rtt_ms??'--'}ms${mbpsTxt}`
   }else if(msg.type==='audio_meta'){
    rmHostMutedLive=!!msg.host_muted
    rmSyncAudioUI()
    if(!msg.silent&&msg.bytes>0){
     rmPendingAudioMeta=msg
     rmPendingBinKind='audio'
    }else{
     rmPendingAudioMeta=null
     rmPendingBinKind=''
    }
   }else if(msg.type==='audio_state'){
    rmHostMutedLive=!!msg.host_muted
    rmSyncAudioUI()
   }else if(msg.type==='audio_error'){
    showAlert('warn','电脑声音不可用',msg.message||'',3200)
   }else if(msg.type==='error'){
    globalThis.rmCancelTouch?.()
    rmReleaseHardwareInputs()
    rmStreamLive=false
    rmUpdateCursorEl()
    rmStreamToken++
    rmDrawQueue=[];rmNeedKeyframe=true
    rmInteraction.cancelMove()
    rmReleaseDragLock()
    rmSetStatus('err',msg.code==='paused'?'对方已暂停':'无法看屏')
    const title=msg.code==='paused'?'对方已暂停画面操控（连接仍保持）':'无法获取远程画面'
    const desc=msg.code==='paused'?'电脑端可点「恢复桌面」继续，你也可以直接切换到「远程文件」继续传文件。':(msg.message||'')
    rmShowOverlay(title,desc)
   }
  }else if(ev.data instanceof Blob){
   const kind=rmPendingBinKind
   rmPendingBinKind=''
   if(kind==='audio'){
    const am=rmPendingAudioMeta;rmPendingAudioMeta=null
    const token=rmStreamToken
    ev.data.arrayBuffer().then(ab=>{
     if(token===rmStreamToken&&rmWS===ws&&rmStreamCfg.audio_enabled)rmAudioPlayPCM(ab,am?.sample_rate,am?.channels)
    }).catch(()=>{})
    return
   }
   const m=rmPendingMeta;rmPendingMeta=null
   rmEnqueueFrame(ev.data,m)
  }
 }
 ws.onclose=()=>{
  if(rmWS!==ws)return
  rmStreamToken++
  rmInteraction.finish(mobile('rmTiming'))
  rmCurInit=false
  rmWS=null;rmStreamLive=false;rmDrawQueue=[]
  globalThis.rmCancelTouch?.()
  rmReleaseHardwareInputs()
  rmUpdateCursorEl()
  rmReleaseDragLock()
  rmAudioStop()
  rmSetStatus('','已停止')
 }
}

function rmStopStream(){
 rmCloseKeyboard(true)
 globalThis.rmCancelTouch?.()
 rmReleaseDragLock()
 rmReleaseHardwareInputs()
 rmAudioStop()
 rmStreamToken++
 rmInteraction.finish(mobile('rmTiming'))
 rmCurInit=false
 const ws=rmWS
 rmWS=null;rmStreamLive=false;rmPendingMeta=null;rmPendingAudioMeta=null;rmPendingBinKind='';rmDrawQueue=[];rmNeedKeyframe=false
 if(ws){try{ws.close()}catch{}}
 rmUpdateCursorEl()
 rmSyncControlUI()
}

function rmRetryStream(){
 if(rmWS&&rmWS.readyState===WebSocket.OPEN){
  rmSetStatus('','重试中...')
  rmSend({type:'refresh_screens'})
  rmApplyConfig()
  return
 }
 rmStopStream()
 rmStartStream()
}

function rmRefresh(){rmRetryStream();rmCloseDrawer()}

function rmSyncControlUI(){
 if(rmDesktopViewOnly&&rmControlMode){rmControlMode=false;rmReleaseDragLock();rmReleaseHardwareInputs();rmApplyConfig()}
 mobile('rmKeyboardBtn').disabled=!rmControlMode
 if(!rmControlMode)rmCloseKeyboard(true)
 const tm=mobile('rmTouchModeBtn')
 if(tm){
  tm.classList.toggle('active',rmTouchMode==='trackpad')
  const k=tm.querySelector('.rm-tile-k'),sub=mobile('rmTouchModeSub')
  if(k)k.textContent=rmTouchMode==='trackpad'?'触控板':'直触'
  if(sub)sub.textContent=rmTouchMode==='trackpad'?'滑动移光标':'点哪点哪'
 }
 const tip=mobile('rmGestureTip')
 if(tip){
  tip.textContent=rmTouchMode==='trackpad'
   ?'触控板：单指移光标 · 轻点左键 · 轻点按住拖动 · 双指轻点右键 · 双指滑动滚轮 · 捏合缩放'
   :'直触：轻点左键 · 长按右键 · 单指拖动拖拽 · 双指滑动滚轮 · 捏合缩放'
 }
 const cb=mobile('rmCtrlBtn')
 if(cb){
  cb.classList.toggle('active',rmControlMode)
  const k=cb.querySelector('.rm-tile-k'),sub=cb.querySelector('small')
  if(k)k.textContent=rmControlMode?'控制中':'仅查看'
  if(sub)sub.textContent=rmControlMode?'键鼠可用':'锁定输入'
 }
 const db=mobile('rmDragBtn')
 if(db)db.classList.toggle('active',rmDragLocked)
 const isAndroidTarget=rmTargetOS==='linux'||rmTargetOS==='android'
 mobile('rmWinShortcuts')?.classList.toggle('hidden',isAndroidTarget)
 mobile('rmAndroidShortcuts')?.classList.toggle('hidden',!isAndroidTarget)
 const sb=mobile('rmScrollRailBtn'),sr=mobile('rmScrollRail'),ss=mobile('rmScrollRailSub')
 const railVisible=rmScrollRailOpen&&rmDesktopOpen&&rmControlMode&&rmStreamLive
 if(sb)sb.classList.toggle('active',rmScrollRailOpen)
 if(ss)ss.textContent=rmScrollRailOpen?'已显示':'单手滚动'
 if(sr)sr.classList.toggle('hidden',!railVisible)
}

function rmToggleScrollRail(){
 rmScrollRailOpen=!rmScrollRailOpen
 rmSyncControlUI()
 if(rmScrollRailOpen)rmCloseDrawer()
}

function rmWheelStep(dy,dx=0){
 if(!rmControlMode||!rmStreamLive)return
 const cv=mobile('rmCanvas')
 if(!cv||!cv.width||!cv.height)return
 rmSend({type:'mouse',op:'scroll',dx:dx||0,dy:dy||0,x:Math.round(rmCurX),y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
}

function rmToggleTouchMode(){
 rmReleaseDragLock()
 rmTouchMode=rmTouchMode==='trackpad'?'direct':'trackpad'
 rmApplyConfig()
 rmSyncControlUI()
 rmUpdateCursorEl()
}

function rmToggleControl(){
 if(rmDesktopViewOnly)return
 rmControlMode=!rmControlMode
 if(!rmControlMode){rmReleaseDragLock();rmReleaseHardwareInputs()}
 rmApplyConfig()
 rmSyncControlUI()
 if(rmStreamLive)rmSetStatus('ok',rmControlMode?'操控中':'仅查看')
 rmUpdateCursorEl()
}

function rmReleaseDragLock(){
 if(!rmDragLocked)return
 rmDragLocked=false
 const cv=mobile('rmCanvas')
 rmSend({type:'mouse',op:'up',button:'left',x:Math.round(rmCurX),y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
 rmSyncControlUI()
 rmUpdateCursorEl()
}

function rmToggleDragLock(){
 if(!rmControlMode||!rmStreamLive)return
 const cv=mobile('rmCanvas')
 if(rmDragLocked){rmReleaseDragLock();return}
 rmDragLocked=true
 rmSyncControlUI()
 rmSend({type:'mouse',op:'down',button:'left',x:Math.round(rmCurX),y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
 rmUpdateCursorEl()
 rmCloseDrawer()
}

function rmRightClick(closeAfter){
 if(!rmControlMode||!rmStreamLive)return
 const cv=mobile('rmCanvas')
 rmSend({type:'mouse',op:'click',button:'right',clicks:1,x:Math.round(rmCurX),y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
 if(closeAfter)rmCloseDrawer()
}

function rmSendShortcut(combo,keepOpen){
 if(!rmControlMode||!rmStreamLive)return
 rmSend({type:'key',op:'press',key:combo})
 if(!keepOpen)rmCloseDrawer()
}

function rmOpenKeyboard(){
 if(!rmControlMode||rmDesktopViewOnly||!rmStreamLive)return
 rmCloseDrawer()
 rmReleaseDragLock()
 rmReleaseHardwareInputs()
 mobile('rmKeyDock').classList.remove('hidden')
 mobile('rmStage').classList.add('typing')
 rmResetZoom()
 rmLayoutDesktop()
 mobile('rmKeyInput').focus({preventScroll:true})
}

function rmCloseKeyboard(discard=false){
 const inp=mobile('rmKeyInput')
 if(discard)inp.value=''
 if(!mobile('rmStage').classList.contains('typing'))return
 mobile('rmStage').classList.remove('typing')
 inp.blur()
 mobile('rmKeyDock').classList.add('hidden')
 if(rmKeyboardPortrait&&rmDesktopOpen)rmSyncImmersive()
 rmKeyboardPortrait=false
 rmNativeHeight=0
 rmLayoutDesktop()
}

function rmCommitText(){
 const inp=mobile('rmKeyInput')
 if(!rmDesktopOpen||!rmControlMode||rmDesktopViewOnly||!rmStreamLive||!inp.value)return
 if(rmSend({type:'key',op:'type',text:inp.value}))inp.value=''
}

function rmDockKey(key){
 if(rmDesktopOpen&&rmControlMode&&!rmDesktopViewOnly&&rmStreamLive)rmSend({type:'key',op:'press',key})
}

// Draggable edge-snapping UU-style floating ball
function rmLoadFabPos(){
 try{
  const p=JSON.parse(localStorage.getItem(RM_FAB_KEY)||'null')
  if(p&&typeof p.ratioY==='number')return {side:p.side==='left'?'left':'right',ratioY:Math.max(0.08,Math.min(0.86,p.ratioY))}
 }catch{}
 return {side:'right',ratioY:0.22}
}
function rmSaveFabPos(side,ratioY){
 try{localStorage.setItem(RM_FAB_KEY,JSON.stringify({side,ratioY}))}catch{}
}
function rmWakeFab(){
 clearTimeout(rmFabIdleTimer)
 mobile('rmFab')?.classList.remove('idle')
}
function rmScheduleFabIdle(){
 clearTimeout(rmFabIdleTimer)
 if(rmDrawerOpen)return
 rmFabIdleTimer=setTimeout(()=>{if(!rmDrawerOpen)mobile('rmFab')?.classList.add('idle')},3500)
}
function rmPlaceFab(){
 const fab=mobile('rmFab')
 if(!fab)return
 const pos=rmLoadFabPos()
 const vw=window.innerWidth,vh=window.innerHeight
 const margin=10,size=44
 const left=pos.side==='left'?margin:Math.max(margin,vw-size-margin)
 const top=Math.max(12,Math.min(vh-size-12,Math.round(vh*pos.ratioY)))
 fab.style.left=left+'px'
 fab.style.top=top+'px'
 fab.classList.toggle('dock-left',pos.side==='left')
 fab.classList.toggle('dock-right',pos.side!=='left')
 rmWakeFab()
 rmScheduleFabIdle()
}

;(function initFloatingBall(){
 const fab=mobile('rmFab')
 if(!fab)return
 let dragging=false,moved=false,sx=0,sy=0,ox=0,oy=0,lastTouchAt=0
 fab.addEventListener('touchstart',e=>{
  if(e.touches.length!==1)return
  lastTouchAt=performance.now()
  rmWakeFab()
  const t=e.touches[0],r=fab.getBoundingClientRect()
  dragging=true;moved=false
  sx=t.clientX;sy=t.clientY;ox=r.left;oy=r.top
  fab.classList.add('dragging')
 },{passive:true})
 fab.addEventListener('touchmove',e=>{
  if(!dragging||e.touches.length!==1)return
  const t=e.touches[0],dx=t.clientX-sx,dy=t.clientY-sy
  if(Math.hypot(dx,dy)>10)moved=true
  if(!moved)return
  e.preventDefault()
  const vw=window.innerWidth,vh=window.innerHeight,size=44
  const nx=Math.max(4,Math.min(vw-size-4,ox+dx))
  const ny=Math.max(8,Math.min(vh-size-8,oy+dy))
  fab.style.left=nx+'px'
  fab.style.top=ny+'px'
 },{passive:false})
 fab.addEventListener('touchend',e=>{
  if(!dragging)return
  lastTouchAt=performance.now()
  dragging=false
  fab.classList.remove('dragging')
  if(!moved){
   e.preventDefault()
   rmOpenDrawer()
   return
  }
  const r=fab.getBoundingClientRect(),vw=window.innerWidth,vh=window.innerHeight,size=44,margin=10
  const side=(r.left+size/2)<vw/2?'left':'right'
  const left=side==='left'?margin:Math.max(margin,vw-size-margin)
  const ratioY=Math.max(0.06,Math.min(0.88,r.top/Math.max(1,vh)))
  fab.style.left=left+'px'
  fab.classList.toggle('dock-left',side==='left')
  fab.classList.toggle('dock-right',side!=='left')
  rmSaveFabPos(side,ratioY)
  rmScheduleFabIdle()
 },{passive:false})
 fab.addEventListener('click',e=>{
  // Only handle hardware mouse / non-touch clicks; touch tap is handled cleanly in touchend.
  if(performance.now()-lastTouchAt<500)return
  if(!rmDrawerOpen)rmOpenDrawer()
 })
 window.addEventListener('resize',()=>{if(rmDesktopOpen)rmPlaceFab()})
})()

// UU-style Touch Gestures: Velocity-Accelerated Trackpad + Tap-then-Drag + Direct Touch + Two-Finger Scroll/Pinch
;(function initMobileTouch(){
 const vp=mobile('rmViewport'),cv=mobile('rmCanvas'),inp=mobile('rmKeyInput')
 if(!vp||!cv)return
 let mode='' // 'one' | 'two' | 'direct_drag' | 'tap_drag'
 let t0X=0,t0Y=0,lastX=0,lastY=0,lastMoveT=0,tStart=0,moved=false
 let lastTapTime=0,lastMoveSend=0
 let longTimer=null
 let pinchDist0=0,zoom0=1,panX0=0,panY0=0,midX0=0,midY0=0
 let a0X=0,a0Y=0,b0X=0,b0Y=0,twoScrollAccX=0,twoScrollAccY=0,twoIntent='',twoScrollPt=null

 const toImg=(cx,cy)=>{
  const r=cv.getBoundingClientRect()
  if(!r.width||!r.height||!cv.width||!cv.height)return null
  if(cx<r.left||cx>r.right||cy<r.top||cy>r.bottom)return null
  return {
   x:Math.max(0,Math.min(cv.width-1,Math.round((cx-r.left)/r.width*(cv.width-1)))),
   y:Math.max(0,Math.min(cv.height-1,Math.round((cy-r.top)/r.height*(cv.height-1))))
  }
 }
 const cursorClientPos=()=>{
  const r=cv.getBoundingClientRect()
  if(!r.width||!r.height||!cv.width||!cv.height)return null
  return {x:r.left+rmCurX/Math.max(1,cv.width-1)*r.width,y:r.top+rmCurY/Math.max(1,cv.height-1)*r.height}
 }
 const sendMove=(x,y,force)=>{
  const pos={x:Math.round(x),y:Math.round(y),ref_w:cv.width,ref_h:cv.height}
  rmInteraction.move(()=>{
   if(!rmControlMode||!rmStreamLive||pos.ref_w!==cv.width||pos.ref_h!==cv.height)return
   lastMoveSend=performance.now()
   rmSend({type:'mouse',op:'move',...pos})
  },force?0:20-(performance.now()-lastMoveSend))
 }

 vp.addEventListener('touchstart',e=>{
  if(!rmStreamLive||rmInteraction.blocked)return
  clearTimeout(longTimer);longTimer=null
  if(e.touches.length===1){
   const t=e.touches[0],now=performance.now()
   mode='one';t0X=lastX=t.clientX;t0Y=lastY=t.clientY;tStart=lastMoveT=now;moved=false
   if(rmTouchMode==='direct'&&rmControlMode){
    const p=toImg(t.clientX,t.clientY)
    if(p){
     rmCurX=p.x;rmCurY=p.y
     longTimer=setTimeout(()=>{
      if(mode==='one'&&!moved&&rmControlMode){
       moved=true
       rmSend({type:'mouse',op:'click',button:'right',clicks:1,x:p.x,y:p.y,ref_w:cv.width,ref_h:cv.height})
       rmShowTapRing(t0X,t0Y,true)
      }
     },420)
    }
   }
  }else if(e.touches.length===2){
   const a=e.touches[0],b=e.touches[1]
   if(mode==='tap_drag'||mode==='direct_drag'){
    rmSend({type:'mouse',op:'up',button:'left',x:Math.round(rmCurX),y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
   }
   mode='two';tStart=performance.now();moved=false;twoIntent='';twoScrollAccX=0;twoScrollAccY=0
   a0X=a.clientX;a0Y=a.clientY;b0X=b.clientX;b0Y=b.clientY
   pinchDist0=Math.hypot(b.clientX-a.clientX,b.clientY-a.clientY)
   midX0=(a.clientX+b.clientX)/2;midY0=(a.clientY+b.clientY)/2
   twoScrollPt=rmTouchMode==='direct'?(toImg(midX0,midY0)||{x:Math.round(rmCurX),y:Math.round(rmCurY)}):{x:Math.round(rmCurX),y:Math.round(rmCurY)}
   zoom0=rmZoom;panX0=rmPanX;panY0=rmPanY
  }
 },{passive:true})

 vp.addEventListener('touchmove',e=>{
  if(!rmStreamLive||rmInteraction.blocked)return
  e.preventDefault()
  if(e.touches.length===1&&(mode==='one'||mode==='direct_drag'||mode==='tap_drag')){
   const t=e.touches[0],now=performance.now()
   const dx=t.clientX-lastX,dy=t.clientY-lastY
   const dt=Math.max(4,now-lastMoveT)
   lastX=t.clientX;lastY=t.clientY;lastMoveT=now
   if(Math.hypot(t.clientX-t0X,t.clientY-t0Y)>7){
    moved=true;clearTimeout(longTimer);longTimer=null
   }
   if(!rmControlMode)return
   if(rmTouchMode==='trackpad'){
    // Tap-then-drag: second quick touch followed by movement grabs & drags left button smoothly.
    if(mode==='one'&&moved&&!rmDragLocked&&lastTapTime&&(tStart-lastTapTime)<260){
     mode='tap_drag'
     lastTapTime=0
     rmSend({type:'mouse',op:'down',button:'left',x:Math.round(rmCurX),y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
     mobile('rmCursor')?.classList.add('dragging')
    }
    const sampled=now
    rmPointerOutside=false
    const speed=Math.hypot(dx,dy)/dt // px per ms
    const accel=1+Math.min(1.3,speed*0.95)
    const rect=cv.getBoundingClientRect()
    const scale=(1.15*accel)/Math.max(1,rmZoom)
    rmCurX=Math.max(0,Math.min(cv.width-1,rmCurX+dx*scale*(cv.width/Math.max(1,rect.width))))
    rmCurY=Math.max(0,Math.min(cv.height-1,rmCurY+dy*scale*(cv.height/Math.max(1,rect.height))))
    rmUpdateCursorEl()
    rmInteraction.record('localCursor',performance.now()-sampled)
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
   const pinchDelta=Math.abs(dist-pinchDist0)
   const midMove=Math.hypot(midX-midX0,midY-midY0)
   if(midMove>8||pinchDelta>10)moved=true
   if(!twoIntent){
    const dAx=a.clientX-a0X,dAy=a.clientY-a0Y,dBx=b.clientX-b0X,dBy=b.clientY-b0Y
    const dot=dAx*dBx+dAy*dBy
    if(rmZoom>1.05){
     if(pinchDelta>=14||midMove>=14)twoIntent='zoom'
    }else if(pinchDelta>=28&&pinchDelta>midMove*1.15&&dot<=0){
     twoIntent='zoom'
    }else if(midMove>=12&&(dot>=-40||midMove>pinchDelta*1.2)){
     twoIntent='scroll'
    }
   }
   if(twoIntent==='zoom'){
    rmZoom=Math.max(1,Math.min(4,zoom0*(dist/Math.max(10,pinchDist0))))
    if(rmZoom<=1.03){rmZoom=1;rmPanX=0;rmPanY=0}
    else{
     const bounds=vp.getBoundingClientRect(),ratio=rmZoom/zoom0
     const centerX=bounds.left+bounds.width/2,centerY=bounds.top+bounds.height/2
     rmPanX=midX-centerX-(midX0-centerX-panX0)*ratio
     rmPanY=midY-centerY-(midY0-centerY-panY0)*ratio
    }
    rmUpdateTransform()
   }else if(twoIntent==='scroll'&&rmControlMode){
    const pt=twoScrollPt||{x:Math.round(rmCurX),y:Math.round(rmCurY)}
    const stepY=midY-midY0-twoScrollAccY
    const stepX=midX-midX0-twoScrollAccX
    let dyNotch=0,dxNotch=0
    if(Math.abs(stepY)>=16){
     dyNotch=Math.trunc(stepY/16)
     twoScrollAccY+=dyNotch*16
    }
    if(Math.abs(stepX)>=24){
     dxNotch=-Math.trunc(stepX/24)
     twoScrollAccX+=-dxNotch*24
    }
    if(dyNotch||dxNotch){
     rmSend({type:'mouse',op:'scroll',dx:dxNotch,dy:dyNotch,x:pt.x,y:pt.y,ref_w:cv.width,ref_h:cv.height})
    }
   }
  }
 },{passive:false})

 window.rmCancelTouch=()=>{
  clearTimeout(longTimer);longTimer=null
  rmInteraction.cancelMove()
  if(mode==='direct_drag'||mode==='tap_drag')rmSend({type:'mouse',op:'up',button:'left',x:Math.round(rmCurX),y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
  mode='';lastTapTime=0;twoScrollPt=null
  mobile('rmCursor')?.classList.toggle('dragging',rmDragLocked)
 }
 vp.addEventListener('touchcancel',rmCancelTouch)
 vp.addEventListener('touchend',e=>{
  clearTimeout(longTimer);longTimer=null
  if(!rmStreamLive)return
  const dt=performance.now()-tStart
  if((mode==='direct_drag'||mode==='tap_drag')&&e.touches.length===0){
   rmSend({type:'mouse',op:'up',button:'left',x:Math.round(rmCurX),y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
   mobile('rmCursor')?.classList.toggle('dragging',rmDragLocked)
   mode=''
   return
  }
  if(mode==='one'&&!moved&&dt<280&&rmControlMode){
   if(rmDragLocked){rmReleaseDragLock();mode='';return}
   const p=rmTouchMode==='direct'?toImg(t0X,t0Y):{x:Math.round(rmCurX),y:Math.round(rmCurY)}
   if(p){
    rmPointerOutside=false;rmCurX=p.x;rmCurY=p.y;rmUpdateCursorEl()
    const now=performance.now()
    const clicks=1 // Each physical tap contributes one click.
    lastTapTime=lastTapTime&&now-lastTapTime<310?0:now
    rmSend({type:'mouse',op:'click',button:'left',clicks,x:p.x,y:p.y,ref_w:cv.width,ref_h:cv.height})
    const vis=rmTouchMode==='direct'?{x:t0X,y:t0Y}:cursorClientPos()
    if(vis)rmShowTapRing(vis.x,vis.y,false)
   }
  }else if(mode==='two'&&!moved&&dt<260&&rmControlMode&&e.touches.length===0){
   rmSend({type:'mouse',op:'click',button:'right',clicks:1,x:Math.round(rmCurX),y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
   const vis=cursorClientPos()
   if(vis)rmShowTapRing(vis.x,vis.y,true)
  }
  if(e.touches.length===0)mode=''
 })

 if(inp){
  // Let the IME finish composition locally. Send the final string exactly once.
  inp.addEventListener('keydown',e=>{
   if(e.isComposing||e.keyCode===229)return
   if(e.key==='Enter'){e.preventDefault();rmCommitText()}
   if(e.key==='Escape'){e.preventDefault();rmCloseKeyboard()}
  })
  mobile('rmKeyDock').addEventListener('mousedown',e=>{
   if(e.target.tagName==='BUTTON')e.preventDefault()
  })
 }

 // Virtual one-hand scroll wheel pad (supports continuous vertical thumb drag even while zoomed)
 const sp=mobile('rmScrollPad')
 if(sp){
  let spActive=false,spY0=0,spAcc=0
  sp.addEventListener('touchstart',e=>{
   if(e.touches.length!==1)return
   e.stopPropagation();e.preventDefault()
   spActive=true;spY0=e.touches[0].clientY;spAcc=0
   sp.classList.add('active')
  },{passive:false})
  sp.addEventListener('touchmove',e=>{
   if(!spActive||e.touches.length!==1)return
   e.stopPropagation();e.preventDefault()
   const step=e.touches[0].clientY-spY0-spAcc
   if(Math.abs(step)>=14){
    const notches=Math.trunc(step/14)
    spAcc+=notches*14
    rmWheelStep(notches,0)
   }
  },{passive:false})
  const spEnd=e=>{if(!spActive)return;e.stopPropagation();spActive=false;sp.classList.remove('active')}
  sp.addEventListener('touchend',spEnd,{passive:false})
  sp.addEventListener('touchcancel',spEnd,{passive:false})
 }

 // Tablet external mouse, stylus (pen), and physical Bluetooth/magnetic keyboard support
 const rmCodeMap={
  Backspace:'backspace',Tab:'tab',Enter:'enter',NumpadEnter:'enter',Escape:'esc',Space:'space',
  PageUp:'pageup',PageDown:'pagedown',End:'end',Home:'home',
  ArrowLeft:'left',ArrowUp:'up',ArrowRight:'right',ArrowDown:'down',
  Insert:'insert',Delete:'delete',
  ShiftLeft:'shift',ShiftRight:'shift',ControlLeft:'ctrl',ControlRight:'ctrl',
  AltLeft:'alt',AltRight:'alt',MetaLeft:'win',MetaRight:'win',
  CapsLock:'capslock',PrintScreen:'printscreen',
  Semicolon:';',Equal:'=',Comma:',',Minus:'-',Period:'.',Slash:'/',Backquote:'`',
  BracketLeft:'[',Backslash:'\\',BracketRight:']',Quote:"'"
 }
 const mapHWKey=e=>{
  const c=e.code||''
  if(rmCodeMap[c])return rmCodeMap[c]
  if(/^Key[A-Z]$/.test(c))return c.slice(3).toLowerCase()
  if(/^Digit[0-9]$/.test(c))return c.slice(5)
  if(/^F([1-9]|1[0-2])$/.test(c))return c.toLowerCase()
  const k=(e.key||'').toLowerCase()
  if(k.length===1&&((k>='a'&&k<='z')||(k>='0'&&k<='9')))return k
  return ''
 }
 const btnName=b=>b===0?'left':b===1?'middle':b===2?'right':''
 const heldBtns=new Set(),heldKeys=new Set()
 window.rmReleaseHardwareInputs=()=>{
  rmInteraction.cancelMove()
  for(const b of [...heldBtns]){heldBtns.delete(b);rmSend({type:'mouse',op:'up',button:b})}
  for(const k of [...heldKeys]){heldKeys.delete(k);rmSend({type:'key',op:'up',key:k})}
 }
 vp.addEventListener('contextmenu',e=>{if(rmDesktopOpen)e.preventDefault()})
 vp.addEventListener('pointerdown',e=>{
  if(e.pointerType==='touch'||!rmDesktopOpen||!rmStreamLive||!rmControlMode||rmDrawerOpen)return
  const p=toImg(e.clientX,e.clientY),btn=btnName(e.button)
  if(!p||!btn)return
  e.preventDefault()
  rmPointerOutside=false;rmCurX=p.x;rmCurY=p.y;rmUpdateCursorEl()
  heldBtns.add(btn)
  try{vp.setPointerCapture(e.pointerId)}catch{}
  rmSend({type:'mouse',op:'down',button:btn,x:p.x,y:p.y,ref_w:cv.width,ref_h:cv.height})
 })
 vp.addEventListener('pointermove',e=>{
  if(e.pointerType==='touch'||!rmDesktopOpen||!rmStreamLive||!rmControlMode||rmDrawerOpen)return
  const p=toImg(e.clientX,e.clientY)
  if(!p)return
  rmPointerOutside=false;rmCurX=p.x;rmCurY=p.y;rmUpdateCursorEl()
  sendMove(p.x,p.y,false)
 })
 vp.addEventListener('pointerup',e=>{
  if(e.pointerType==='touch')return
  try{vp.releasePointerCapture(e.pointerId)}catch{}
  const btn=btnName(e.button)
  if(!btn||!heldBtns.has(btn))return
  heldBtns.delete(btn)
  if(!rmDesktopOpen||!rmStreamLive||!rmControlMode)return
  const p=toImg(e.clientX,e.clientY)
  rmSend({type:'mouse',op:'up',button:btn,x:p?p.x:Math.round(rmCurX),y:p?p.y:Math.round(rmCurY),ref_w:cv.width,ref_h:cv.height})
 })
 vp.addEventListener('pointercancel',e=>{if(e.pointerType!=='touch')rmReleaseHardwareInputs()})
 vp.addEventListener('wheel',e=>{
  if(!rmDesktopOpen||!rmStreamLive||!rmControlMode||rmDrawerOpen)return
  e.preventDefault()
  const p=toImg(e.clientX,e.clientY)||{x:Math.round(rmCurX),y:Math.round(rmCurY)}
  const toNotch=v=>v===0?0:Math.sign(v)*Math.max(1,Math.min(6,Math.round(Math.abs(v)/100)))
  const dy=-toNotch(e.deltaY),dx=toNotch(e.deltaX)
  if(dx||dy)rmSend({type:'mouse',op:'scroll',dx,dy,x:p.x,y:p.y,ref_w:cv.width,ref_h:cv.height})
 },{passive:false})
 document.addEventListener('keydown',e=>{
  if(!rmDesktopOpen||rmDrawerOpen||!rmStreamLive||!rmControlMode)return
  const ae=document.activeElement
  if(ae&&(ae===inp||ae.tagName==='INPUT'||ae.tagName==='TEXTAREA'||ae.tagName==='SELECT'))return
  if(e.isComposing||e.key==='Process'||e.keyCode===229)return
  const key=mapHWKey(e)
  if(!key)return
  e.preventDefault()
  heldKeys.add(key)
  rmSend({type:'key',op:'down',key})
 })
 document.addEventListener('keyup',e=>{
  if(!rmDesktopOpen||!rmStreamLive||!rmControlMode)return
  const key=mapHWKey(e)
  if(!key||!heldKeys.has(key))return
  e.preventDefault()
  heldKeys.delete(key)
  rmSend({type:'key',op:'up',key})
 })
 const releaseOnBlur=()=>{rmCancelTouch();rmReleaseDragLock();rmReleaseHardwareInputs();rmSend({type:'input_reset'})}
 window.addEventListener('blur',releaseOnBlur)
 document.addEventListener('visibilitychange',()=>{if(document.hidden)releaseOnBlur()})
 window.addEventListener('orientationchange',()=>{if(rmDesktopOpen)rmApplyConfig()})
})()

// ---- Mobile Remote File Browser & Transfers ----
let rmClip=null // { mode: 'copy'|'cut', items: [{path,name,is_dir}] }
let rmSelectMode=false
const rmSelected=new Set()
let rmActEntryIdx=-1
let rmFileOpBusy=false
let rmFileOpCancelled=false
let rmFileOpAbort=null

function rmParentDir(p){
 const s=String(p||'')
 const sep=s.includes('\\')&&!s.includes('/')?'\\':'/'
 const clean=s.replace(/[\\/]+$/,'')
 const idx=clean.lastIndexOf(sep)
 if(idx<0)return ''
 let parent=clean.slice(0,idx)
 if(sep==='\\'&&/^[A-Za-z]:$/.test(parent))parent+='\\'
 if(!parent)parent=sep
 return parent
}

function rmSyncFileBars(){
 const selBtn=mobile('rmBtnSelect')
 if(selBtn)selBtn.classList.toggle('primary',rmSelectMode)
 const selBar=mobile('rmSelBar')
 if(selBar){
  selBar.classList.toggle('hidden',!rmSelectMode)
  if(rmSelectMode){
   const cnt=mobile('rmSelCount')
   if(cnt)cnt.textContent=`已选 ${rmSelected.size} 项`
  }
 }
 const clipBar=mobile('rmClipBar')
 if(clipBar){
  const has=!!(rmClip&&rmClip.items.length>0&&rmConnected)
  clipBar.classList.toggle('hidden',!has)
  if(has){
   const verb=rmClip.mode==='cut'?'已剪切':'已复制'
   const desc=rmClip.items.length===1?`${verb}「${rmClip.items[0].name}」`:`${verb} ${rmClip.items.length} 项`
   const txt=mobile('rmClipTxt')
   if(txt)txt.textContent=desc
   const pasteBtn=mobile('rmBtnPaste')
   if(pasteBtn)pasteBtn.disabled=rmReadOnly||rmFileOpBusy
  }
 }
}

function rmToggleSelectMode(force){
 rmSelectMode=typeof force==='boolean'?force:!rmSelectMode
 if(!rmSelectMode)rmSelected.clear()
 rmSyncFileBars()
 rmRenderFiles()
}

function rmToggleSelectEntry(idx){
 const e=rmEntries[idx]
 if(!e)return
 if(rmSelected.has(e))rmSelected.delete(e)
 else rmSelected.add(e)
 rmSyncFileBars()
 rmRenderFiles()
}

function rmToggleSelectAll(){
 const q=(mobile('rmFileSearch')?.value||'').trim().toLowerCase()
 const visible=rmEntries.filter(e=>!q||(e.name||'').toLowerCase().includes(q))
 const allPicked=visible.length>0&&visible.every(e=>rmSelected.has(e))
 if(allPicked)for(const e of visible)rmSelected.delete(e)
 else for(const e of visible)rmSelected.add(e)
 rmSyncFileBars()
 rmRenderFiles()
}

function rmSetClipboard(mode,items){
 if(!rmConnected)return
 if(mode==='cut'&&rmReadOnly){showAlert('warn','当前连接为只读模式，无法剪切','',2400);return}
 const list=(items||[]).filter(Boolean).map(e=>({
  path:e.path||rmJoinPath(rmCurDir,e.name),
  name:e.name,
  is_dir:!!e.is_dir
 }))
 if(!list.length){showAlert('warn','请先选择文件或文件夹','',2000);return}
 rmClip={mode,items:list}
 rmSelectMode=false
 rmSelected.clear()
 rmSyncFileBars()
 rmRenderFiles()
 const verb=mode==='cut'?'已剪切':'已复制'
 const label=list.length===1?`「${list[0].name}」`:`${list.length} 项`
 showAlert('ok',`${verb} ${label}`,'进入目标目录后点「粘贴到此目录」',2600)
}

function rmClearClipboard(){
 rmClip=null
 rmSyncFileBars()
 rmRenderFiles()
}

function rmCopySelected(){
 rmSetClipboard('copy',[...rmSelected])
}

function rmCutSelected(){
 rmSetClipboard('cut',[...rmSelected])
}

function rmCancelFileOp(){
 if(!rmFileOpBusy)return
 rmFileOpCancelled=true
 rmFileOpAbort?.abort()
 const btn=mobile('rmBtnCancelOp')
 if(btn){btn.disabled=true;btn.textContent='取消中…'}
}

function rmRenderFileOpProgress(show,mode,done,total,name){
 const box=mobile('rmFileOpProgress')
 if(!box)return
 box.classList.toggle('hidden',!show)
 if(!show)return
 const verb=mode==='cut'?'正在移动':'正在复制'
 const pct=total>0?Math.min(100,Math.round(done*100/total)):0
 mobile('rmFileOpLabel').textContent=`${verb} (${done}/${total})${name?' · '+name:''}`
 mobile('rmFileOpPct').textContent=pct+'%'
 const bar=mobile('rmFileOpBar')
 bar.max=Math.max(total,1)
 bar.value=done
 const btn=mobile('rmBtnCancelOp')
 if(btn&&!rmFileOpCancelled){btn.disabled=false;btn.textContent='取消'}
}

function rmSameRemotePath(a,b){
 const na=String(a||'').replace(/\\/g,'/').replace(/\/+$/,'')
 const nb=String(b||'').replace(/\\/g,'/').replace(/\/+$/,'')
 return rmTargetOS==='windows'?na.toLowerCase()===nb.toLowerCase():na===nb
}

async function rmPasteClipboard(){
 if(!rmClip||!rmClip.items.length||!rmConnected)return
 if(rmReadOnly){showAlert('warn','当前连接不可写','',2400);return}
 if(rmFileOpBusy){showAlert('warn','正在执行文件操作，请稍候','',2000);return}
 const destDir=rmCurDir
 if(!destDir){showAlert('warn','当前目录无效','',2000);return}
 rmFileOpBusy=true
 rmFileOpCancelled=false
 rmFileOpAbort=new AbortController()
 rmSyncFileBars()
 const mode=rmClip.mode
 const items=[...rmClip.items]
 const total=items.length
 const endpoint=mode==='cut'?'/api/fs/move':'/api/fs/copy'
 const verb=mode==='cut'?'移动':'复制'
 let doneCount=0,okCount=0,skipCount=0,conflictSkipCount=0,failCount=0,lastErr=''
 const conflicts=[]
 rmRenderFileOpProgress(true,mode,0,total,items[0]?.name||'')

 const runOne=async(item,extra)=>{
  const sameParent=rmSameRemotePath(rmParentDir(item.path),destDir)
  if(mode==='cut'&&sameParent){
   skipCount++;doneCount++
   rmRenderFileOpProgress(true,mode,doneCount,total,item.name)
   return
  }
  const dst=rmJoinPath(destDir,item.name)
  const payload=Object.assign({src:item.path,dst,auto_rename:mode==='copy'&&sameParent},extra||{})
  try{
   await rmAPI(endpoint,{method:'POST',json:payload,signal:rmFileOpAbort.signal})
   okCount++;doneCount++
   rmRenderFileOpProgress(true,mode,doneCount,total,item.name)
  }catch(err){
   if(rmFileOpCancelled||err?.name==='AbortError')return
   const msg=String(err?.message||err||'')
   if(!extra&&(err?.code==='target_exists'||(!err?.code&&msg.startsWith('目标已存在')))){
    conflicts.push(item)
   }else{
    failCount++;lastErr=msg;doneCount++
    rmRenderFileOpProgress(true,mode,doneCount,total,item.name)
   }
  }
 }

 try{
  let cursor=0
  const workers=Array.from({length:Math.min(4,total)},async()=>{
   while(!rmFileOpCancelled&&cursor<total){
    const item=items[cursor++]
    await runOne(item,null)
   }
  })
  await Promise.all(workers)

  if(!rmFileOpCancelled&&conflicts.length){
   const single=conflicts.length===1
   const choice=await appChoice(
    single?'目标已存在同名项':`目标已存在 ${conflicts.length} 个同名项`,
    single
     ?`目标目录已存在「${conflicts[0].name}」。请选择「覆盖」替换原项、「保留两者」自动重命名保存，或「跳过」。`
     :`目标目录已存在「${conflicts[0].name}」等 ${conflicts.length} 个同名项。请选择「全部覆盖」替换原项、「全部保留两者」自动重命名保存，或「全部跳过」。`,
    {
     okText:single?'覆盖':'全部覆盖',
     altText:single?'保留两者':'全部保留两者',
     cancelText:single?'跳过':'全部跳过',
     danger:true
    }
   )
   if(choice==='cancel'){
    conflictSkipCount+=conflicts.length
    doneCount+=conflicts.length
    rmRenderFileOpProgress(true,mode,doneCount,total,'')
   }else{
    const extra={overwrite:choice==='ok',auto_rename:choice==='alt'}
    let cIdx=0
    const cWorkers=Array.from({length:Math.min(4,conflicts.length)},async()=>{
     while(!rmFileOpCancelled&&cIdx<conflicts.length){
      const item=conflicts[cIdx++]
      await runOne(item,extra)
     }
    })
    await Promise.all(cWorkers)
   }
  }
 }finally{
  const wasCancelled=rmFileOpCancelled
  rmFileOpBusy=false
  rmFileOpAbort=null
  rmFileOpCancelled=false
  rmRenderFileOpProgress(false)
  if(mode==='cut'&&failCount===0&&conflictSkipCount===0&&!wasCancelled)rmClip=null
  rmSyncFileBars()
  if(rmCurDir)await rmLoadDir(rmCurDir)
  if(wasCancelled)showAlert('warn',`已请求取消${verb}`,`已确认完成 ${okCount}/${total} 项，请核对正在处理的项目`,2600)
  else if(failCount>0)showAlert('err',`${verb}完成 ${okCount} 项，失败 ${failCount} 项`,lastErr,4000)
  else if(okCount>0&&conflictSkipCount>0)showAlert('ok',`已${verb} ${okCount} 项`,`跳过 ${conflictSkipCount} 个同名项`,2600)
  else if(okCount>0)showAlert('ok',`已${verb} ${okCount} 项`,'',2400)
  else if(conflictSkipCount>0)showAlert('warn',`已跳过 ${conflictSkipCount} 个同名冲突项`,'',2200)
  else if(skipCount>0)showAlert('warn','文件已在当前目录中，无需移动','',2200)
 }
}

function rmOpenFileActModal(idx){
 const e=rmEntries[idx]
 if(!e)return
 rmActEntryIdx=idx
 const p=e.path||rmJoinPath(rmCurDir,e.name)
 mobile('rmFileActTitle').textContent=(e.is_dir?'文件夹：':'文件：')+e.name
 mobile('rmFileActPath').textContent=p
 mobile('rmActDownload')?.classList.toggle('hidden',!!e.is_dir)
 for(const id of ['rmActCut','rmActRename','rmActDelete']){
  const el=mobile(id)
  if(el)el.disabled=rmReadOnly
 }
 mobile('rmFileActModal')?.classList.remove('hidden')
}

function rmCloseFileActModal(){
 rmActEntryIdx=-1
 mobile('rmFileActModal')?.classList.add('hidden')
}

function rmRunFileAct(act){
 const idx=rmActEntryIdx
 const e=rmEntries[idx]
 rmCloseFileActModal()
 if(!e)return
 if(act==='download')rmDownloadEntry(idx)
 else if(act==='copy')rmSetClipboard('copy',[e])
 else if(act==='cut')rmSetClipboard('cut',[e])
 else if(act==='rename')rmRenameEntry(idx)
 else if(act==='delete')rmDeleteEntry(idx)
}

async function rmRenameEntry(idx){
 const e=rmEntries[idx]
 if(!e)return
 if(rmReadOnly||!rmConnected){showAlert('warn','当前连接不可写','',2400);return}
 const next=window.prompt(`重命名「${e.name}」为：`,e.name)
 if(!next)return
 const clean=next.trim()
 if(!clean||clean===e.name)return
 if(/[\\/]/.test(clean)){showAlert('err','名称不能包含 / 或 \\','',2800);return}
 const src=e.path||rmJoinPath(rmCurDir,e.name)
 const dst=rmJoinPath(rmCurDir,clean)
 try{
  await rmAPI('/api/fs/move',{method:'POST',json:{src,dst}})
  showAlert('ok','重命名成功',clean,2200)
  rmLoadDir(rmCurDir)
 }catch(err){showAlert('err','重命名失败',err.message,3500)}
}

async function rmLoadDir(dir){
 if(!rmConnected)return
 const listEl=mobile('rmFileList')
 listEl.innerHTML='<div class="tx-empty">正在读取目录...</div>'
 try{
  const res=await rmAPI('/api/fs/ls?path='+encodeURIComponent(dir||''))
  rmCurDir=res.path||dir||''
  rmEntries=Array.isArray(res.entries)?res.entries:[]
  rmSelected.clear()
  mobile('rmPathText').textContent=rmCurDir||'/'
  rmSyncFileBars()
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
 const cutSet=new Set()
 if(rmClip&&rmClip.mode==='cut'){
  for(const it of rmClip.items)cutSet.add(rmNormPathKey(it.path))
 }
 listEl.innerHTML=sorted.map(e=>{
  const idx=rmEntries.indexOf(e)
  const full=e.path||rmJoinPath(rmCurDir,e.name)
  const isCut=cutSet.has(rmNormPathKey(full))
  const isPicked=rmSelectMode&&rmSelected.has(e)
  const cls=['line','rm-file-row',isCut?'cut-item':'',isPicked?'picked':''].filter(Boolean).join(' ')
  if(rmSelectMode){
   const ico=e.is_dir?`<i data-icon="files">${glyph('files')}</i>`:typeIcon(e.name)
   const sub=e.is_dir?'文件夹':fmtSize(e.size)
   return `<div class="${cls}" onclick="rmToggleSelectEntry(${idx})"><input type="checkbox" class="rm-file-chk" ${isPicked?'checked':''} onclick="event.stopPropagation();rmToggleSelectEntry(${idx})" />${ico}<div class="grow"><b>${esc(e.name)}</b><small>${esc(sub)}</small></div></div>`
  }
  if(e.is_dir){
   return `<div class="${cls}"><i data-icon="files">${glyph('files')}</i><div class="grow" onclick="rmOpenEntry(${idx})"><b>${esc(e.name)}</b><small>文件夹</small></div><div class="rm-file-acts"><button class="mini-act" onclick="rmOpenFileActModal(${idx})">更多</button></div></div>`
  }
  return `<div class="${cls}">${typeIcon(e.name)}<div class="grow" onclick="rmOpenFileActModal(${idx})"><b>${esc(e.name)}</b><small>${esc(fmtSize(e.size))}</small></div><div class="rm-file-acts"><button class="mini-act primary" onclick="rmDownloadEntry(${idx})">下载</button><button class="mini-act" onclick="rmOpenFileActModal(${idx})">更多</button></div></div>`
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
   rmUploadedPaths.add(rmNormPathKey(rmJoinPath(rmCurDir,f.name)))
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

function rmNormPathKey(p){
 return String(p||'').replace(/\\/g,'/').replace(/\/+$/,'').toLowerCase()
}

function rmCopyDelExpectedName(){
 const name=mobile('rmDelExpectedName')?.textContent||''
 if(!name)return
 try{AndroidBridge.copyText(name,'已复制名称，可直接粘贴')}catch{}
 mobile('rmDelConfirmInput')?.focus()
}

function rmDeleteEntry(idx){
 const e=rmEntries[idx]
 if(!e)return
 if(rmReadOnly||!rmConnected){
  showAlert('warn','当前连接不可写','',2400)
  return
 }
 const p=rmJoinPath(rmCurDir,e.name)
 const isWin=rmTargetOS==='windows'
 const rec=!!e.is_dir
 const isUploaded=!rec&&rmUploadedPaths.has(rmNormPathKey(p))
 rmPendingDel={path:p,recursive:rec,baseName:e.name,isWin,isUploaded}
 mobile('rmDelTitle').textContent=rec?'确认删除文件夹':(isUploaded?'直接删除本机上传文件':'确认删除文件')
 mobile('rmDelTypeLabel').textContent=rec?'目标文件夹（含全部子内容）：':(isUploaded?'本机上传的远程文件：':'目标文件：')
 mobile('rmDelPathBox').textContent=p
 mobile('rmDelPermanent').checked=!isWin||isUploaded
 mobile('rmDelPermRow').classList.toggle('hidden',!isWin)
 mobile('rmDelExpectedName').textContent=e.name
 mobile('rmDelConfirmInput').value=''
 rmUpdateDelModalUI()
 mobile('rmDelModal').classList.remove('hidden')
}

function rmUpdateDelModalUI(){
 if(!rmPendingDel)return
 const perm=!rmPendingDel.isWin||mobile('rmDelPermanent').checked
 const warn=mobile('rmDelWarnBox')
 const wrap=mobile('rmDelConfirmWrap')
 const input=mobile('rmDelConfirmInput')
 const btn=mobile('rmBtnDelSubmit')
 if(perm){
  warn.className='rm-del-warn danger'
  warn.textContent=rmPendingDel.isUploaded
   ?'该文件由本机上传：将直接从目标机永久删除，不进入回收站。'
   :(rmPendingDel.isWin
    ?'警告：将永久删除，跳过 Windows 回收站，删除后无法常规恢复。'
    :'警告：目标系统不是 Windows，将永久删除，不会进入回收站，无法撤销。')
  btn.textContent=rmPendingDel.isUploaded?'确认直接删除':'确认永久删除'
 }else{
  warn.className='rm-del-warn safe'
  warn.textContent=rmPendingDel.recursive
   ?'默认将整个文件夹移入目标机 Windows 回收站（可从回收站恢复）。'
   :'默认移入目标机 Windows 回收站（可从回收站恢复）。'
  btn.textContent='确认移入回收站'
 }
 const needType=rmPendingDel.recursive||(perm&&!rmPendingDel.isUploaded)
 wrap.classList.toggle('hidden',!needType)
 const matched=!needType||input.value.trim()===rmPendingDel.baseName
 btn.disabled=!matched
}

function rmCloseDelModal(){
 rmPendingDel=null
 mobile('rmDelModal')?.classList.add('hidden')
}

async function rmConfirmDelete(){
 if(!rmPendingDel||rmReadOnly||!rmConnected)return
 const perm=!rmPendingDel.isWin||mobile('rmDelPermanent').checked
 const needType=rmPendingDel.recursive||(perm&&!rmPendingDel.isUploaded)
 if(needType&&mobile('rmDelConfirmInput').value.trim()!==rmPendingDel.baseName)return
 const target=rmPendingDel
 const btn=mobile('rmBtnDelSubmit')
 btn.disabled=true
 btn.textContent='处理中...'
 try{
  const res=await rmAPI('/api/fs/delete',{method:'POST',json:{path:target.path,recursive:target.recursive,permanent:perm}})
  rmCloseDelModal()
  showAlert('ok',res.trashed?'已移入目标机回收站':'已永久删除',target.baseName,2400)
  rmLoadDir(rmCurDir)
 }catch(err){
  showAlert('err','删除失败',err.message,3500)
  rmUpdateDelModalUI()
 }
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
 rmLastTransfers=items
 if(!items.length){box.classList.add('hidden');box.innerHTML='';return}
 box.classList.remove('hidden')
 const rows=items.map((t,i)=>{
  if(t.status==='done'&&!rmNotifiedDone.has(t.id)){
   rmNotifiedDone.add(t.id)
   if(t.dir==='download'){
    try{AndroidBridge.scanMediaFile&&AndroidBridge.scanMediaFile(t.local_path)}catch{}
    showAlert('ok','已下载到手机（点击文件可直接打开）',t.local_path,3600)
   }else{
    showAlert('ok','上传完成',t.name,2600)
    if(!rmDesktopOpen)rmLoadDir(rmCurDir)
   }
  }else if(t.status==='error'&&!rmNotifiedDone.has(t.id)){
   rmNotifiedDone.add(t.id)
   showAlert('err',(t.dir==='download'?'下载失败':'上传失败'),`${t.name}: ${t.error||'未知错误'}`,4200)
  }
  const pct=t.size?Math.min(100,Math.floor(t.bytes*100/t.size)):(t.status==='done'?100:0)
  const dirTxt=t.dir==='download'?'下载':'上传'
  const canOpen=t.dir==='download'&&t.status==='done'&&!!t.local_path
  const meta=t.status==='running'
   ?`${dirTxt} · ${fmtSize(t.bytes)}/${fmtSize(t.size)} · ${pct}%${t.speed_bps?' · '+fmtSize(t.speed_bps)+'/s':''}`
   :t.status==='done'?`${dirTxt}完成 · ${fmtSize(t.size)}${canOpen?' · 点按打开':''}`:(t.error||t.status)
  const act=t.status==='running'
   ?`<button class="mini-act" onclick="rmCancelTransfer('${esc(t.id)}')">取消</button>`
   :(canOpen?`<button class="mini-act primary" onclick="event.stopPropagation();rmOpenTransferFile(${i})">打开</button>`:'')
  const rowOpen=canOpen?` onclick="rmOpenTransferFile(${i})" style="cursor:pointer"`:''
  return `<div class="rm-tx-item"${rowOpen}><div class="line"><b class="grow">${esc(t.name)}</b>${act}</div><progress max="100" value="${pct}"></progress><small>${esc(meta)}</small></div>`
 }).join('')
 box.innerHTML=`<div class="card rm-tx-card"><div class="line"><b>远控文件传输</b><button class="link end" onclick="rmClearTransfers()">清除已完成</button></div>${rows}</div>`
}

async function rmPollStatus(){
 if(!rmConnected||!rmBridge)return
 try{
  const st=await rmAPI('/api/status')
  if(!st.connected){
   rmExitDesktop()
   rmStopStatusPoll()
   rmConnected=false
   rmClip=null
   rmSelectMode=false
   rmSelected.clear()
   rmCloseFileActModal()
   rmSyncFileBars()
   mobile('rmConnected').classList.add('hidden')
   mobile('rmPairSection').classList.remove('hidden')
   rmRenderRecent()
   showAlert('warn','远程连接已断开','',3000)
   return
  }
  if(st.sys_info){
   const info=st.sys_info
   const prevElevated=rmElevated
   const prevTrusted=rmTrustedSession
   if(info.trusted&&!prevTrusted&&rmCurrentHostMeta){
    rmTrustedSession=true
    rmSaveTrustedHost(rmCurrentHostMeta)
    showAlert('ok','已加入对方白名单','下次可免验证码直接连接',3000)
   }
   rmAllowDesktop=!!info.allow_desktop
   rmDesktopViewOnly=!!info.desktop_view_only
   if(rmDesktopViewOnly&&rmControlMode)rmSyncControlUI()
   rmReadOnly=!!info.read_only||!!info.permissions?.file_read_only||info.permissions?.allow_files===false
   rmFilesOnly=info.files_only!==false
   rmElevated=!!info.elevated
   if(prevElevated&&!rmElevated){
    showAlert('warn','临时提权已被收回','对方已收回本次会话提权，恢复白名单默认权限',3800)
   }
   rmSyncSessionPermUI()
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

rmRenderTrustedHosts()
rmRenderRecent()
rmSyncStreamUI()

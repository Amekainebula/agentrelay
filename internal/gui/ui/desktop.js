const paths={
 search:'M17 10a7 7 0 1 0-14 0 7 7 0 1 0 14 0Zm-2 5 6 6',
 split:'M4 4h16q1 0 1 1v14q0 1-1 1H4q-1 0-1-1V5q0-1 1-1ZM11 4v16',
 chevron:'M9 6l6 6-6 6',
 down:'M6 9l6 6 6-6',
 pencil:'M4 16 16 4l4 4L8 20l-5 1ZM13 7l4 4',
 picture:'M4 3h16q1 0 1 1v16q0 1-1 1H4q-1 0-1-1V4q0-1 1-1ZM3 17l6-6 4 4 3-3 5 5M17 8a1.5 1.5 0 1 0-3 0 1.5 1.5 0 0 0 3 0',
 code:'M7 7l-5 5 5 5m10-10 5 5-5 5M14 4l-4 16',
 archive:'M4 6v15h16V6M3 3h18v4H3ZM9 11h6',
 menu:'M3 5h18M3 12h18M3 19h18',
 home:'M2 11 12 3l10 8M5 9v12h5v-7h4v7h5V9',
 devices:'M4 4h16q2 0 2 2v10q0 2-2 2H4q-2 0-2-2V6q0-2 2-2ZM12 18v3m-5 0h10',
 desktop:'M3 5q0-2 2-2h14q2 0 2 2v10q0 2-2 2H5q-2 0-2-2ZM9 21h6m-3-4v4m-2-11 5 2-2.2.8-.8 2.2Z',
 fullscreen:'M4 9V4h5m11 5V4h-5M4 15v5h5m11-5v5h-5',
 keyboard:'M3 6h18q1 0 1 1v10q0 1-1 1H3q-1 0-1-1V7q0-1 1-1Zm3 4h.1m3.9 0h.1m3.9 0h.1m3.9 0h.1M7 14h10',
 files:'M2 6q0-2 2-2h6l3 3h7q2 0 2 2v9q0 2-2 2H4q-2 0-2-2Z',
 exec:'M4 4h16q2 0 2 2v12q0 2-2 2H4q-2 0-2-2V6q0-2 2-2ZM6 9l3 3-3 3m6 0h5',
 transfers:'M3 7h17l-4-4m5 14H4l4 4',
 mcp:'M7 5h10q2 0 2 2v10q0 2-2 2H7q-2 0-2-2V7q0-2 2-2ZM9 9h6v6H9ZM9 2v3m6-3v3m-6 14v3m6-3v3M2 9h3m-3 6h3m14-6h3m-3 6h3',
 settings:'M9 3l1-2h4l1 3 3 1 3 1 1 4-2 2 2 3-2 4-3-1-2 2-1 3h-4l-1-3-3-2-3 1-1-4 2-3-2-3 2-4 3 1ZM16 12a4 4 0 1 0-8 0 4 4 0 0 0 8 0',
 copy:'M9 8h11q1 0 1 1v12H9q-1 0-1-1V9q0-1 1-1ZM4 16H3V3h13v1',
 cut:'M6 4a2.5 2.5 0 1 0 0 5 2.5 2.5 0 1 0 0-5Zm0 11a2.5 2.5 0 1 0 0 5 2.5 2.5 0 1 0 0-5Zm2.2-6.8L20 19M8.2 15.8L20 5',
 move:'M2 6q0-2 2-2h6l3 3h7q2 0 2 2v9q0 2-2 2H4q-2 0-2-2Zm7 7h6m-2.5-2.5L15 13l-2.5 2.5',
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

const ui=id=>document.getElementById(id)
const systemDark=matchMedia('(prefers-color-scheme: dark)')
function paintTheme(theme='system'){
 ui('appearance').value=theme
 document.documentElement.dataset.theme=theme==='system'?(systemDark.matches?'dark':'light'):theme
}
systemDark.addEventListener('change',()=>paintTheme(state.theme))
paintTheme()
async function changeTheme(theme){
 try{
  const result=await api('/api/ui/preferences',{method:'POST',json:{theme}})
  state.theme=result.theme||theme
 }catch(e){toast(e.message,true)}
 paintTheme(state.theme)
}
async function forgetRecent(){
 if(!await appConfirm({title:'清除最近连接',message:'清除本机上所有中继的最近连接记录？',okText:'清除'}))return
 try{
  await api('/api/ui/preferences',{method:'POST',json:{clear:true}})
  state.recent=[]
  drawRecent()
 }catch(e){toast(e.message,true)}
}
function clearPairCode(){
 ui('codeSeg0').value=ui('codeSeg1').value=''
 refreshAIPrompts()
}
let deviceProbeMap = {}
let probeInFlight = false
let lastAutoProbeAt = 0

function mergedRecentDevices(){
 const byID = new Map()
 const curScope = state.relay_scope || ''
 const curServer = (ui('ctrlServer')?.value || '').trim() || state.settings?.server || ''
 for (const h of (state.trusted_hosts || [])) {
  const id = String(h.device_id || '').replace(/\D/g, '')
  if (id.length !== 9) continue
  byID.set(id, {
   id,
   name: h.hostname || id,
   os: h.os || '',
   server: h.server || curServer,
   tls_pin: h.tls_pin || '',
   relay: curScope,
   trusted: true
  })
 }
 for (const r of (state.recent || [])) {
  const id = String(r.id || '').replace(/\D/g, '')
  if (id.length !== 9) continue
  const old = byID.get(id)
  if (old) {
   if (!old.name || old.name === id) old.name = r.name || id
   if (r.relay) old.relay = r.relay
  } else {
   byID.set(id, {
    id,
    name: r.name || id,
    os: '',
    server: curServer,
    tls_pin: '',
    relay: r.relay || curScope,
    trusted: false
   })
  }
 }
 return [...byID.values()]
}

async function probeRecentDevices(manual){
 if (probeInFlight) return
 const list = mergedRecentDevices()
 if (!list.length) {
  if (manual) toast('暂无已记录设备可刷新')
  return
 }
 probeInFlight = true
 const btn = ui('btnProbeDevices')
 if (btn) { btn.disabled = true; btn.textContent = '刷新中...' }
 try {
  const srv = (ui('ctrlServer')?.value || '').trim() || state.settings?.server || ''
  const res = await api('/api/ctrl/probe-devices', {
   method: 'POST',
   json: { server: srv, device_ids: list.map(d => d.id) }
  })
  deviceProbeMap = Object.assign({}, deviceProbeMap, res.statuses || {})
  if (res.state) {
   state.trusted_hosts = res.state.trusted_hosts || state.trusted_hosts
  }
  lastAutoProbeAt = Date.now()
  drawRecent()
  if (manual) {
   const vals = Object.values(res.statuses || {})
   const idle = vals.filter(v => v.trusted && v.online && !v.busy).length
   const busy = vals.filter(v => v.trusted && v.online && v.busy).length
   if (res.error && !vals.length) toast(res.error, true)
   else toast(`状态已刷新：${idle} 台可直连${busy ? '，' + busy + ' 台已被控' : ''}`)
  }
 } catch (e) {
  if (manual) toast(e.message, true)
 } finally {
  probeInFlight = false
  if (btn) { btn.disabled = false; btn.textContent = '刷新状态' }
 }
}

function useRecentByID(id){
 if(!id||state.controller?.connected)return
 ui('ctrlServer').value=state.settings.server
 for(let k=0;k<3;k++)ui('idSeg'+k).value=id.slice(3*k,3*k+3)
 clearPairCode()
 ui('codeSeg0').focus()
}

async function connectTrustedDevice(id, server, tlsPin, name){
 if (!id || state.controller?.connected) return
 try {
  const res = await api('/api/ctrl/connect-trusted', { method: 'POST', json: { id, server: server || state.settings?.server || '', tls_pin: tlsPin || '' } })
  toast('已通过白名单免密直连 ' + (res.target?.hostname || name || id))
  if (res.sys_info?.allow_desktop) goView('desktop')
  else goView('files')
 } catch (e) {
  toast(e.message, true)
  probeRecentDevices(false)
 }
}

function drawRecent(){
 const c=state.controller||{}
 const curTargetID=String(c.target?.device_id||'').replace(/\D/g,'')
 const items=mergedRecentDevices()
 const rankOf = d => {
  const p=deviceProbeMap[d.id]
  if (c.connected&&curTargetID===d.id) return 0
  if (p&&p.trusted&&p.online&&!p.busy) return 1
  if (p&&p.trusted&&p.online&&p.busy) return 2
  if (d.trusted||p?.trusted) return 3
  return 4
 }
 items.sort((a,b)=>rankOf(a)-rankOf(b))
 const list=items.map(d=>{
  const p=deviceProbeMap[d.id]
  const isCur=!!(c.connected&&curTargetID===d.id)
  const isTrusted=!!(d.trusted||p?.trusted)
  const os=(isCur?c.target?.os:'')||p?.os||d.os||''
  const name=(isCur?c.target?.hostname:'')||p?.hostname||d.name||d.id
  const mobile=os==='android'||os==='linux'
  const fmtID=d.id.replace(/(...)(...)(...)/,'$1 $2 $3')

  let dotCls='', statusTxt='需验证码', btnTxt='填入', btnCls='btn btn-sm', btnAct=`useRecentByID(${jq(d.id)})`, btnDis=false
  if (isCur) {
   dotCls='ok'
   statusTxt='已连接'
   const canDesk=!!c.sys_info?.allow_desktop
   btnTxt=canDesk?'进入桌面':'浏览文件'
   btnCls='btn btn-sm btn-primary'
   btnAct=canDesk?"goView('desktop')":"goView('files')"
  } else if (p && p.trusted && p.online && p.busy) {
   dotCls='warn'
   statusTxt='已被控'
   btnTxt='已被控'
   btnDis=true
  } else if (p && p.trusted && p.online) {
   dotCls='ok'
   statusTxt='在线 · 可直连'
   btnTxt='直连'
   btnCls='btn btn-sm btn-primary'
   btnAct=`connectTrustedDevice(${jq(d.id)},${jq(d.server||'')},${jq(d.tls_pin||'')},${jq(name)})`
   btnDis=!!c.connected
  } else if (isTrusted) {
   dotCls=''
   statusTxt=p?'离线 · 白名单':'白名单 · 免密'
   btnTxt='直连'
   btnCls='btn btn-sm btn-primary'
   btnAct=`connectTrustedDevice(${jq(d.id)},${jq(d.server||'')},${jq(d.tls_pin||'')},${jq(name)})`
   btnDis=!!c.connected
  } else {
   dotCls=''
   statusTxt='需验证码'
   btnDis=!!c.connected||(d.relay&&state.relay_scope&&d.relay!==state.relay_scope)
  }

  const forgetBtn = d.trusted ? `<button class="btn btn-sm" title="从免密直连列表移除" onclick="removeSavedTrustedHost(${jq(d.id)},${jq(d.server||'')},${jq(name)})">移除</button>` : ''
  return `<div class="recent"><div class="device-icon">${glyph(mobile?'phone':'devices')}</div><div><b>${esc(name)}${isTrusted?' <span class="badge badge-ok" style="margin-left:4px;font-size:11px">白名单</span>':''}</b><small>${os?esc(os)+' · ':''}${esc(fmtID)}</small></div>
    <span class="inline"><span class="dot ${dotCls}"></span>${statusTxt}</span>
    <div class="inline" style="gap:6px;justify-content:flex-end"><button class="${btnCls}" onclick="${btnAct}" ${btnDis?'disabled':''}>${btnTxt}</button>${forgetBtn}</div></div>`
 }).join('')
 ui('recentSection')?.classList.remove('hidden')
 ui('forget').hidden=!(state.recent&&state.recent.length)
 ui('btnProbeDevices').hidden=!items.length
 ui('recents').innerHTML=list||'<div class="vacant">连接成功后，设备会保存在这里；加入白名单后可刷新状态并免密直连（可直连设备自动置顶）。</div>'
 if (items.length && !c.connected && activeSubTab === 'home' && Date.now() - lastAutoProbeAt > 15000 && !probeInFlight) {
  probeRecentDevices(false)
 }
}
let shownCode=''
function toggleSecret(){
 shownCode=shownCode?'':state.agent?.formatted_code
 paintSecret()
}
function paintSecret(){
 const a=state.agent||{}
 if(!a.ready||a.formatted_code!==shownCode)shownCode=''
 ui('agentCode').textContent=shownCode||'•••• ••••'
 ui('eyeCode').disabled=!a.ready
 ui('pairCopy').disabled=!a.ready
 ui('eyeCode').title=shownCode?'隐藏验证码':'显示验证码'
 ui('eyeCode').setAttribute('aria-label',ui('eyeCode').title)
 ui('eyeCode').setAttribute('aria-pressed',String(!!shownCode))
}
function goView(key){
 activeSubTab=key
 shownCode=''
 for(const el of document.querySelectorAll('[data-view]'))el.classList.toggle('active',el.dataset.view===key)
 for(const el of document.querySelectorAll('[data-page]'))el.classList.toggle('hidden',!el.dataset.page.split(' ').includes(key))
 ui('pageName').textContent=({home:'首页',devices:'设备',desktop:'远程桌面',files:'文件管理',exec:'终端',transfers:'传输',mcp:'AI 接管'})[key]
 document.body.dataset.view=key
 document.querySelector('main').scrollTop=0
 syncDesktop()
 if(key==='home'&&!state.controller?.connected)probeRecentDevices(false)
 if(key==='files'){
  drawPath()
  if(state.controller?.connected&&!hasLoadedFiles&&!fileLoading)loadDir()
 }
 if(key==='exec')ui('execCmd').focus()
 if(key==='mcp')refreshAISkill()
 if(key==='desktop')rdOnEnterView()
 else rdOnLeaveView()
}
function syncDesktop(){
 paintTheme(state.theme)
 paintSecret()
 const c=state.controller||{},remote=c.connected&&activeSubTab!=='home'&&activeSubTab!=='devices'
 ui('relayState').classList.toggle('hidden',!!remote)
 ui('targetState').classList.toggle('hidden',!remote)
 ui('targetName').textContent=c.target?.hostname||c.target?.device_id||''
 ui('permissionNote').hidden=!remote
 ui('localName').textContent=state.hostname||'本机'
 ui('localHost').title=state.hostname||'本机'
 ui('localStatus').replaceChildren(ui('topDot').cloneNode(false),ui('topStatus').textContent)
 ui('localStatus').firstChild.removeAttribute('id')
 ui('sendFile').disabled=ui('uploadInput').disabled
 syncDownloadButton()
 syncThemedSelects()
 if(typeof rdSyncConnection==='function')rdSyncConnection()
 if(typeof renderWhitelistUI==='function')renderWhitelistUI()
 ui('localUp').disabled=localStack.length<2
 ui('targetName').title=c.target?.device_id||''
 ui('targetGlyph').innerHTML=glyph(c.target?.os==='android'?'phone':'devices')
 ui('ctrlBadge').hidden=!c.connected&&!c.waiting_confirm&&!c.notice
 ui('ctrlSysInfo').hidden=!c.connected
 drawRecent()
 syncProgress()
 ui('remoteOrigin').title=ui('targetName').textContent
 ui('editPath').disabled=ui('refreshFiles').disabled=!c.connected
 const dir=state.download_dir||''
 ui('downloadLocation').title=dir||'选择下载目录'
 ui('downloadLocation').querySelector('span').textContent=dir.split(/[\\/]/).filter(Boolean).pop()||''
 if(!hasLoadedFiles){drawPath();renderFileRows()}
}
function syncProgress(){
 const tasks=[...(state.uploads||[]),...(state.downloads||[])].filter(t=>['uploading','downloading'].includes(t.status))
 const html=tasks.map(t=>`<div class="task-progress">${glyph(t.status==='uploading'?'upload':'download')}<b>${esc(t.name)}</b><progress value="${Number(t.percent)}" max="100"></progress>${Number(t.percent)}%<span>${t.paused?'已暂停':fmtSpeed(t.speed_bps)}</span><button class="plain" title="${t.paused?'继续':'暂停'}" onclick="pauseTransfer(${jq(t.id)},${!t.paused})">${glyph(t.paused?'play':'pause')}</button></div>`).join('')
 ui('fileProgress').innerHTML=ui('queueProgress').innerHTML=html
}
async function pauseTransfer(id,paused){
 try{await api('/api/ui/pause',{method:'POST',json:{id,paused}})}catch(e){toast(e.message,true)}
}

let localStack=[],localEntries=[],localChoice=null,remoteChoice=null,remoteSelectMode=false
const selectedRemoteSet=new Set()
let remoteAnchorEntry=null
let suppressNextRowClick=false
let fileClipboard=null // { mode: 'copy'|'cut', items: [{path,name,is_dir}], targetId: string }
let fileOpBusy=false
let fileOpCancelled=false
let fileOpAbort=null
const visibleFile=e=>e.name.toLowerCase().includes(ui('fileSearch').value.trim().toLowerCase())
function fileIcon(e){
 const type=e.is_dir?'folder':/\.pdf$/i.test(e.name)?'pdf':/\.(zip|rar|7z|gz|tar)$/i.test(e.name)?'archive':
   /\.(png|jpg|webp|jpeg|gif|svg)$/i.test(e.name)?'image':/\.(js|cjs|py|ts|go|html|css|json)$/i.test(e.name)?'code':'text'
 const icon=({folder:'files',archive:'archive',image:'picture',code:'code'})[type]||'file'
 return '<i class="ft '+type+'">'+glyph(icon)+'</i>'
}
function fileCell(e,index,remote){
 const action=remote?'selectRemote':'selectLocal'
 const date=remote?`<td class="modified">${modifiedTime(e.mod_time)}</td>`:''
 const check=remote?`<td class="file-check"><input type="checkbox" aria-label="选择 ${esc(e.name)}" ${selectedRemoteSet.has(e)?'checked':''} onchange="toggleRemoteCheck(${index},this.checked)"></td>`:''
 const clickCall=remote?`${action}(${index},event)`:`${action}(${index})`
 return `${check}<td><button class="plain filename" title="${esc(e.name)}" onclick="${clickCall}">${fileIcon(e)}<span>${esc(e.name)}</span></button></td>
   ${date}<td class="file-size">${e.is_dir?'—':fmtSize(e.size)}</td>`
}
async function chooseLocal(){
 if(!window.showDirectoryPicker)return ui('localTree').click()
 try{
  const root=await window.showDirectoryPicker({mode:'read'})
  await readLocal([root])
 }catch(e){
  if(e.name==='AbortError')return
  toast('无法直接浏览，请通过文件夹选择器打开',true)
  ui('localTree').click()
 }
}
function importTree(files){
 if(!files.length)return
 const root={name:files[0].webkitRelativePath.split('/')[0],tree:new Map()}
 for(const f of files){
  let dir=root
  for(const name of f.webkitRelativePath.split('/').slice(1,-1)){
   if(!dir.tree.has(name))dir.tree.set(name,{name,is_dir:true,tree:new Map()})
   dir=dir.tree.get(name)
  }
  dir.tree.set(f.name,{name:f.name,size:f.size,file:f})
 }
 readLocal([root])
}
async function readLocal(stack){
 const dir=stack[stack.length-1]
 if(!dir)return
 const entries=[]
 try{
  if(dir.tree)entries.push(...dir.tree.values())
  else for await(const handle of dir.values()){
   const e={name:handle.name,is_dir:handle.kind==='directory',handle}
   if(!e.is_dir){
    try{e.size=(await handle.getFile()).size}catch{continue}
   }
   entries.push(e)
  }
 }catch(e){return toast(e.message,true)}
 localStack=stack
 ui('localUp').disabled=stack.length<2
 localEntries=entries.sort((a,b)=>Number(!!b.is_dir)-Number(!!a.is_dir)||a.name.localeCompare(b.name))
 localChoice=null
 ui('localPath').title=stack.map(h=>h.name).join(' / ')
 ui('localPath').textContent=dir.name
 drawLocal()
}
function localUp(){if(localStack.length>1)readLocal(localStack.slice(0,-1))}
function selectLocal(i){
 const e=localEntries[i]
 if(e.is_dir)return readLocal([...localStack,e.handle||e])
 localChoice=localChoice===e?null:e
 drawLocal()
}
function drawLocal(){
 ui('localPath').hidden=!localStack.length
 ui('localUp').hidden=!localStack.length
 ui('sendFile').title=localChoice?'上传 '+localChoice.name:'选择文件上传'
 if(!localStack.length){
  ui('localRows').innerHTML='<tr><td colspan="2" class="vacant"><button class="btn" onclick="chooseLocal()">选择本机文件夹</button></td></tr>'
  return
 }
 ui('localRows').innerHTML=localEntries.map((e,i)=>visibleFile(e)?`<tr class="${e===localChoice?'picked':''}">${fileCell(e,i,false)}</tr>`:'').join('')||
 '<tr><td colspan="2" class="vacant">'+'没有可显示的文件'+'</td></tr>'
}
async function sendSelection(){
 if(!localChoice)return ui('uploadInput').click()
 try{await handleUploadFiles([localChoice.file||await localChoice.handle.getFile()])}catch(e){toast(e.message,true)}
}
function setSelectMode(on){
 remoteSelectMode=!!on&&!!state.controller?.connected
 const pane=ui('remotePane')
 if(pane)pane.classList.toggle('select-mode',remoteSelectMode)
 const cancel=ui('cancelSelect')
 if(cancel)cancel.classList.toggle('hidden',!remoteSelectMode)
 const selBtn=ui('btnSelectFiles')
 if(selBtn)selBtn.classList.toggle('in-select-mode',remoteSelectMode)
 if(!remoteSelectMode){
  selectedRemoteSet.clear()
  remoteChoice=null
  remoteAnchorEntry=null
 }
 syncRemoteSelectionUI()
}
function toggleSelectMode(){
 if(!state.controller?.connected)return toast('请先连接目标机',true)
 setSelectMode(!remoteSelectMode)
}
function clearRemoteSelection(){
 remoteSelectMode=false
 selectedRemoteSet.clear()
 remoteChoice=null
 remoteAnchorEntry=null
 const pane=ui('remotePane')
 if(pane)pane.classList.remove('select-mode')
 const cancel=ui('cancelSelect')
 if(cancel)cancel.classList.add('hidden')
 const selBtn=ui('btnSelectFiles')
 if(selBtn)selBtn.classList.remove('in-select-mode')
 syncDownloadButton()
 syncFileClipBar()
}
function getSelectedRemotes(){
 if(!hasLoadedFiles)return []
 const valid=new Set(lastDirEntries)
 for(const item of [...selectedRemoteSet])if(!valid.has(item))selectedRemoteSet.delete(item)
 return [...selectedRemoteSet]
}
function selectedRemote(){return getSelectedRemotes().length>0}
function syncDownloadButton(){
 const btn=ui('getFile')
 if(!btn)return
 const connected=!!state.controller?.connected
 if(!connected&&remoteSelectMode){
  remoteSelectMode=false
  ui('remotePane')?.classList.remove('select-mode')
  ui('cancelSelect')?.classList.add('hidden')
 }
 const count=getSelectedRemotes().length
 btn.disabled=!connected
 btn.classList.toggle('in-select-mode',connected&&remoteSelectMode&&count===0)
 btn.classList.toggle('has-selection',connected&&remoteSelectMode&&count>0)
 const label=btn.querySelector('span')
 if(label)label.textContent=!remoteSelectMode?'下载':count>0?`下载 (${count})`:'下载所选'
 btn.title=!connected?'请先连接目标机':!remoteSelectMode?'点击后勾选要下载的文件或文件夹':count?`下载已勾选的 ${count} 项`:'请先勾选要下载的文件或文件夹'
 const selBtn=ui('btnSelectFiles')
 if(selBtn){
  selBtn.disabled=!connected
  selBtn.classList.toggle('in-select-mode',connected&&remoteSelectMode)
 }
 syncFileClipBar()
}
function remoteJoinPath(dir,name){
 const d=String(dir||'')
 if(!d)return name
 const sep=(!d.startsWith('/')&&d.includes('\\'))?'\\':'/'
 return d.replace(/[\\/]+$/,'')+sep+name
}
function remotePathEqual(a,b){
 const na=String(a||'').replace(/\\/g,'/').replace(/\/+$/,'')
 const nb=String(b||'').replace(/\\/g,'/').replace(/\/+$/,'')
 return targetIsWindows()?na.toLowerCase()===nb.toLowerCase():na===nb
}
function remoteParentPath(p){
 const parts=pathParts(String(p||''))
 return parts.length>1?parts[parts.length-2].path:''
}
function cutPathSet(){
 const s=new Set()
 if(fileClipboard&&fileClipboard.mode==='cut'){
  for(const it of fileClipboard.items)s.add(normDirPath(it.path))
 }
 return s
}
function syncFileClipBar(){
 const bar=ui('fileClipBar')
 if(!bar)return
 const connected=!!state.controller?.connected
 const curTargetId=(state.controller?.target?.device_id)||''
 if(fileClipboard&&(!connected||(fileClipboard.targetId&&curTargetId&&fileClipboard.targetId!==curTargetId))){
  fileClipboard=null
 }
 const hasClip=!!(fileClipboard&&fileClipboard.items.length>0&&connected)
 if(hasClip){
  const verb=fileClipboard.mode==='cut'?'已剪切':'已复制'
  const first=fileClipboard.items[0]?.name||''
  const desc=fileClipboard.items.length===1?`${verb}「${first}」`:`${verb} ${fileClipboard.items.length} 项`
  const sum=ui('fileClipSummary')
  sum.textContent=desc
  sum.title=fileClipboard.items.map(it=>it.path).join('\n')
  const pasteBtn=ui('btnPasteHere')
  if(pasteBtn){
   pasteBtn.disabled=remoteReadOnly||fileOpBusy||!hasLoadedFiles
   pasteBtn.classList.toggle('cut-mode',fileClipboard.mode==='cut')
  }
 }
 bar.classList.toggle('hidden',!hasClip)
}
function setFileClipboard(mode,items){
 if(!state.controller?.connected)return toast('请先连接目标机',true)
 if(mode==='cut'&&remoteReadOnly)return toast('当前连接为只读模式，无法剪切',true)
 const list=(items||[]).filter(Boolean).map(e=>({path:e.path,name:e.name,is_dir:!!e.is_dir}))
 if(!list.length)return toast('请先选择要操作的文件或文件夹',true)
 fileClipboard={mode,items:list,targetId:(state.controller.target?.device_id)||''}
 if(remoteSelectMode)setSelectMode(false)
 else syncFileClipBar()
 renderFileRows()
 const verb=mode==='cut'?'已剪切':'已复制'
 const label=list.length===1?`「${list[0].name}」`:`${list.length} 项`
 toast(`${verb} ${label}，切换到目标目录后点击「粘贴到此目录」或按 Ctrl+V`)
}
function clearFileClipboard(){
 if(!fileClipboard){syncFileClipBar();return}
 fileClipboard=null
 syncFileClipBar()
 if(hasLoadedFiles)renderFileRows()
}
function activeFileTargets(){
 const picked=getSelectedRemotes()
 if(picked.length)return picked
 return remoteChoice?[remoteChoice]:[]
}
function promptMoveOrCopyTo(mode,items){
 if(remoteReadOnly||!state.controller?.connected)return toast('当前连接不可写',true)
 const list=(items||[]).filter(Boolean).map(e=>({path:e.path,name:e.name,is_dir:!!e.is_dir}))
 if(!list.length)return toast('请先选择文件或文件夹',true)
 const verb=mode==='cut'?'移动':'复制'
 const title=list.length===1?`${verb}「${list[0].name}」到…`:`${verb} ${list.length} 项到…`
 openRemoteDirPicker({
  title,
  okText:`${verb}至此目录`,
  startDir:currentDir||'',
  onConfirm:destDir=>executeFileTransferOp(mode,list,destDir,false)
 })
}
async function pasteFileClipboard(destDirOverride){
 if(!fileClipboard||!fileClipboard.items.length)return
 const dest=destDirOverride!==undefined?destDirOverride:currentDir
 await executeFileTransferOp(fileClipboard.mode,fileClipboard.items,dest,true)
}
function cancelFileTransferOp(){
 if(!fileOpBusy)return
 fileOpCancelled=true
 fileOpAbort?.abort()
 const btn=ui('btnCancelFileOp')
 if(btn){btn.disabled=true;btn.textContent='取消中…'}
}
function renderFileOpProgress(show,mode,done,total,currentName){
 const box=ui('fileOpProgress')
 if(!box)return
 box.classList.toggle('hidden',!show)
 if(!show)return
 const verb=mode==='cut'?'正在移动':'正在复制'
 const pct=total>0?Math.min(100,Math.round(done*100/total)):0
 const ico=ui('fileOpIcon')
 if(ico)ico.innerHTML=glyph(mode==='cut'?'move':'copy')
 ui('fileOpLabel').textContent=`${verb} (${done}/${total})${currentName?' · '+currentName:''}`
 const bar=ui('fileOpBar')
 bar.max=Math.max(total,1)
 bar.value=done
 ui('fileOpPct').textContent=pct+'%'
 const btn=ui('btnCancelFileOp')
 if(btn&&!fileOpCancelled){btn.disabled=false;btn.textContent='取消'}
}
async function executeFileTransferOp(mode,items,destDir,fromClipboard){
 if(remoteReadOnly||!state.controller?.connected)return toast('当前连接不可写',true)
 if(!destDir)return toast('请先打开目标目录',true)
 if(fileOpBusy)return toast('正在执行文件操作，请稍候',true)
 fileOpBusy=true
 fileOpCancelled=false
 fileOpAbort=new AbortController()
 syncFileClipBar()
 const endpoint=mode==='cut'?'/api/ctrl/move':'/api/ctrl/copy'
 const verb=mode==='cut'?'移动':'复制'
 const total=items.length
 let doneCount=0,okCount=0,skipCount=0,conflictSkipCount=0,failCount=0,lastErr=''
 const conflicts=[]
 renderFileOpProgress(true,mode,0,total,items[0]?.name||'')

 const runOne=async(item,extra)=>{
  const sameParent=remotePathEqual(remoteParentPath(item.path),destDir)
  if(mode==='cut'&&sameParent){
   skipCount++
   doneCount++
   renderFileOpProgress(true,mode,doneCount,total,item.name)
   return
  }
  const dst=remoteJoinPath(destDir,item.name)
  const req=Object.assign({src:item.path,dst,auto_rename:mode==='copy'&&sameParent},extra||{})
  try{
   await api(endpoint,{method:'POST',json:req,signal:fileOpAbort.signal})
   okCount++
   doneCount++
   renderFileOpProgress(true,mode,doneCount,total,item.name)
  }catch(err){
   if(fileOpCancelled||err?.name==='AbortError')return
   const msg=String(err?.message||err||'')
   if(!extra&&(err?.code==='target_exists'||(!err?.code&&msg.startsWith('目标已存在')))){
    conflicts.push(item)
   }else{
    failCount++
    lastErr=msg
    doneCount++
    renderFileOpProgress(true,mode,doneCount,total,item.name)
   }
  }
 }

 try{
  const concurrency=Math.min(4,total)
  let cursor=0
  const workers=Array.from({length:concurrency},async()=>{
   while(!fileOpCancelled&&cursor<total){
    const item=items[cursor++]
    await runOne(item,null)
   }
  })
  await Promise.all(workers)

  if(!fileOpCancelled&&conflicts.length){
   const single=conflicts.length===1
   const choice=await appChoice({
    title:single?'目标已存在同名项':`目标已存在 ${conflicts.length} 个同名项`,
    message:single
     ?`目标目录中已存在「${conflicts[0].name}」。请选择「覆盖」替换原项、「保留两者」自动重命名保存，或「跳过」。`
     :`目标目录中已存在「${conflicts[0].name}」等 ${conflicts.length} 个同名项。请选择「全部覆盖」替换原项、「全部保留两者」自动重命名保存，或「全部跳过」。`,
    okText:single?'覆盖':'全部覆盖',
    altText:single?'保留两者':'全部保留两者',
    cancelText:single?'跳过':'全部跳过',
    danger:true
   })
   if(choice==='cancel'){
    conflictSkipCount+=conflicts.length
    doneCount+=conflicts.length
    renderFileOpProgress(true,mode,doneCount,total,'')
   }else{
    const extra={overwrite:choice==='ok',auto_rename:choice==='alt'}
    let cIdx=0
    const cWorkers=Array.from({length:Math.min(4,conflicts.length)},async()=>{
     while(!fileOpCancelled&&cIdx<conflicts.length){
      const item=conflicts[cIdx++]
      await runOne(item,extra)
     }
    })
    await Promise.all(cWorkers)
   }
  }
 }finally{
  const wasCancelled=fileOpCancelled
  fileOpBusy=false
  fileOpAbort=null
  fileOpCancelled=false
  renderFileOpProgress(false)
  if(fromClipboard&&mode==='cut'&&failCount===0&&conflictSkipCount===0&&!wasCancelled)fileClipboard=null
  if(remoteSelectMode&&okCount>0)setSelectMode(false)
  syncFileClipBar()
  if(wasCancelled||okCount>0||failCount===0){
   await loadDir(currentDir)
  }
  if(wasCancelled){
   toast(`已请求取消${verb}（已确认完成 ${okCount}/${total} 项，请核对正在处理的项目）`)
  }else if(failCount>0){
   toast(`${verb}完成 ${okCount} 项，失败 ${failCount} 项：${lastErr}`,true)
  }else if(okCount>0&&conflictSkipCount>0){
   toast(`已${verb} ${okCount} 项，跳过 ${conflictSkipCount} 个同名项`)
  }else if(okCount>0){
   toast(`已${verb} ${okCount} 项`)
  }else if(conflictSkipCount>0){
   toast(`已跳过 ${conflictSkipCount} 个同名冲突项`)
  }else if(skipCount>0){
   toast('文件已在目标目录中，无需移动')
  }
 }
}
async function promptRenameEntry(entry){
 if(!entry)return
 if(remoteReadOnly||!state.controller?.connected)return toast('当前连接不可写',true)
 const next=await appPrompt({
  title:entry.is_dir?'重命名文件夹':'重命名文件',
  message:`输入「${entry.name}」的新名称：`,
  defaultValue:entry.name,
  placeholder:'输入新名称',
  okText:'重命名'
 })
 if(!next)return
 const clean=next.trim()
 if(!clean||clean===entry.name)return
 if(/[\\/]/.test(clean))return toast('名称不能包含路径分隔符 / 或 \\',true)
 const parent=remoteParentPath(entry.path)||currentDir
 const dst=remoteJoinPath(parent,clean)
 try{
  await api('/api/ctrl/move',{method:'POST',json:{src:entry.path,dst}})
  toast('重命名成功')
  loadDir(currentDir)
 }catch(e){toast(e.message,true)}
}
let fileRequest = 0
let fileLoading = false
let fileError = ''
let orderBy = 'name'
let sortDirection = 1
const filenameOrder = new Intl.Collator('zh-CN', {numeric:true, sensitivity:'base'})

function toggleLocalPane(){
  const open = ui('localPane').hidden
  ui('localPane').hidden = !open
  ui('toggleLocal').setAttribute('aria-expanded', String(open))
  ui('fileSearch').placeholder = open ? '搜索两侧目录' : '搜索当前目录'
  ui('fileSearch').setAttribute('aria-label',ui('fileSearch').placeholder)
  if (!open) localChoice = null
  drawLocal()
}

function editPath(edit){
  const input = ui('filePath')
  ui('breadcrumbs').hidden = edit
  ui('editPath').hidden = edit
  input.hidden = !edit
  input.value = currentDir
  if (edit) {
    input.focus()
    input.select()
  }
}
function pathKey(event){
  if (event.key === 'Enter' && !event.isComposing) {
    const path = event.target.value.trim()
    editPath(false)
    loadDir(path)
  } else if (event.key === 'Escape') editPath(false)
}
document.addEventListener('keydown', event => {
  if (activeSubTab !== 'files' || document.querySelector('.modal-bg:not(.hidden)')) return
  const tag = (event.target && event.target.tagName || '').toLowerCase()
  const inInput = tag === 'input' || tag === 'textarea' || tag === 'select' || event.target?.isContentEditable
  if(event.key==='Escape') {
    hideFileCtxMenu()
    if (remoteSelectMode) setSelectMode(false)
    else if (fileClipboard) clearFileClipboard()
    return
  }
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase()==='l' && state.controller?.connected){
    event.preventDefault()
    editPath(true)
    return
  }
  if (inInput || !state.controller?.connected || !hasLoadedFiles) return
  const k = event.key.toLowerCase()
  if ((event.ctrlKey || event.metaKey) && k === 'a') {
    const rows = ui('fileRows').querySelectorAll('[data-entry]')
    if (rows.length) {
      event.preventDefault()
      if (!remoteSelectMode) {
        remoteSelectMode = true
        ui('remotePane')?.classList.add('select-mode')
        ui('cancelSelect')?.classList.remove('hidden')
        ui('btnSelectFiles')?.classList.add('in-select-mode')
      }
      toggleSelectAllRemote(true)
    }
    return
  }
  if ((event.ctrlKey || event.metaKey) && k === 'c') {
    const targets = activeFileTargets()
    if (targets.length) { event.preventDefault(); setFileClipboard('copy', targets) }
  } else if ((event.ctrlKey || event.metaKey) && k === 'x') {
    const targets = activeFileTargets()
    if (targets.length) { event.preventDefault(); setFileClipboard('cut', targets) }
  } else if ((event.ctrlKey || event.metaKey) && k === 'v') {
    if (fileClipboard && fileClipboard.items.length) { event.preventDefault(); pasteFileClipboard(currentDir) }
  } else if (event.key === 'F2') {
    const targets = activeFileTargets()
    if (targets.length === 1) { event.preventDefault(); promptRenameEntry(targets[0]) }
  }
})

// Paths use the remote system's separator, including a drive or network share root.
function pathParts(path){
  if (!path) return []
  const windows = !path.startsWith('/') && path.includes('\\')
  const sep = windows ? '\\' : '/'
  const root = windows ? path.match(/^(?:[A-Za-z]:\\|\\\\[^\\]+\\[^\\]+\\?)/)?.[0] : path.startsWith('/') ? '/' : ''
  const parts = root ? [{label:root,path:root}] : []
  let prefix = root || ''
  for (const label of path.slice(prefix.length).split(sep).filter(Boolean)){
    prefix += (prefix && !prefix.endsWith(sep) ? sep : '') + label
    parts.push({label,path:prefix})
  }
  return parts
}
function fileUp(){
  const parts = pathParts(currentDir)
  if (parts.length > 1) loadDir(parts[parts.length-2].path)
}
function drawPath(){
  const crumbs = ui('breadcrumbs')
  const parts = pathParts(currentDir)
  ui('parentDir').disabled = parts.length < 2
  crumbs.title = currentDir
  crumbs.replaceChildren()
  if (!parts.length) crumbs.textContent = state.controller?.connected ? '默认目录' : '未连接'
  function directoryMenu(items, kind){
    const menu = document.createElement('select')
    menu.className = kind
    menu.setAttribute('aria-label','上级目录')
    menu.add(new Option('…','',true,true))
    menu.options[0].disabled = true
    for (const p of items) menu.add(new Option(p.label,p.path))
    menu.onchange = () => { loadDir(menu.value); menu.selectedIndex=0; syncThemedSelect(menu) }
    crumbs.append(menu)
    enhanceSelect(menu)
  }
  if (parts.length > 1) directoryMenu(parts.slice(0,-1),'ancestors')
  const shown = parts.length > 4 ? [parts[0],null,...parts.slice(-2)] : parts
  for (const [index,part] of shown.entries()){
    if (index) {
      const arrow = document.createElement('i')
      arrow.innerHTML = glyph('chevron')
      crumbs.append(arrow)
    }
    if (!part){
      directoryMenu(parts.slice(1,-2),'intermediate')
      continue
    }
    const button = document.createElement('button')
    button.className = 'plain'
    button.title = part.path
    button.textContent = part.label
    if (index === shown.length-1){
      button.setAttribute('aria-current','location')
      button.onclick = () => editPath(true)
    } else button.onclick = () => loadDir(part.path)
    crumbs.append(button)
  }
}
async function loadDir(overridePath){
  if (!state.controller?.connected) {
    resetFileBrowser()
    return toast('请先连接目标机',true)
  }
  const path = overridePath ?? currentDir
  const request = ++fileRequest
  fileError = ''
  fileLoading = true
  ui('remoteScroll').setAttribute('aria-busy','true')
  ui('fileCount').textContent = '正在读取目录…'
  if (!hasLoadedFiles) renderFileRows()
  try {
    const res = await api('/api/ctrl/ls?path='+encodeURIComponent(path))
    if (request !== fileRequest || !state.controller?.connected) return
    if (res.path !== currentDir || !hasLoadedFiles) {
      ui('remoteScroll').scrollTop = 0
      ui('fileSearch').value = ''
      localChoice = null
      drawLocal()
    }
    currentDir = res.path
    hasLoadedFiles = true
    clearRemoteSelection()
    lastDirEntries = res.entries || []
    editPath(false)
  } catch (e) {
    if (request !== fileRequest) return
    fileError = e.message
    if (hasLoadedFiles) toast(fileError,true)
  } finally {
    if (request === fileRequest) {
      fileLoading = false
      drawPath()
      renderFileRows()
    }
  }
}
function sortFiles(button){
  const key = button.dataset.sort
  sortDirection = orderBy === key ? -sortDirection : key === 'name' ? 1 : -1
  orderBy = key
  ui('remoteScroll').scrollTop = 0
  renderFileRows()
}
function compareFiles(a,b){
  const foldersFirst = Number(!!b.is_dir) - Number(!!a.is_dir)
  if (foldersFirst) return foldersFirst
  const diff = orderBy==='size' ? a.size-b.size :
    orderBy==='mod_time' ? (a.mod_time||'').localeCompare(b.mod_time||'') : filenameOrder.compare(a.name,b.name)
  return diff * sortDirection || filenameOrder.compare(a.name,b.name)
}
function modifiedTime(value){
  const d = new Date(value)
  if (!value || isNaN(d)) return '—'
  const pad = n => String(n).padStart(2,'0')
  return `${d.getFullYear()}-${pad(d.getMonth()+1)}-${pad(d.getDate())}  ${pad(d.getHours())}:${pad(d.getMinutes())}`
}
function syncRemoteSelectionUI(){
  const rows = [...ui('fileRows').querySelectorAll('[data-entry]')]
  let checkedVisible = 0
  for (const row of rows){
    const entry = lastDirEntries[row.dataset.entry]
    const picked = !!entry && selectedRemoteSet.has(entry)
    row.classList.toggle('picked', picked)
    const cb = row.querySelector('.file-check input')
    if (cb) cb.checked = picked
    if (picked) checkedVisible++
  }
  const allCb = ui('selectAllRemote')
  if (allCb){
    allCb.disabled = !rows.length
    allCb.checked = rows.length > 0 && checkedVisible === rows.length
    allCb.indeterminate = checkedVisible > 0 && checkedVisible < rows.length
  }
  syncDownloadButton()
  updateFileCount()
}
function toggleSelectAllRemote(checked){
  if (!hasLoadedFiles) return
  for (const row of ui('fileRows').querySelectorAll('[data-entry]')){
    const entry = lastDirEntries[row.dataset.entry]
    if (!entry) continue
    if (checked) selectedRemoteSet.add(entry)
    else selectedRemoteSet.delete(entry)
  }
  const picked = getSelectedRemotes()
  remoteChoice = picked[picked.length - 1] || null
  syncRemoteSelectionUI()
}
function toggleRemoteCheck(i, checked){
  const entry = lastDirEntries[i]
  if (!entry) return
  if (checked) {
    selectedRemoteSet.add(entry)
    remoteChoice = entry
    remoteAnchorEntry = entry
  } else {
    selectedRemoteSet.delete(entry)
    const picked = getSelectedRemotes()
    remoteChoice = picked[picked.length - 1] || null
  }
  syncRemoteSelectionUI()
}
function enterSelectModeKeep(){
  if (!state.controller?.connected) return
  remoteSelectMode = true
  ui('remotePane')?.classList.add('select-mode')
  ui('cancelSelect')?.classList.remove('hidden')
  ui('btnSelectFiles')?.classList.add('in-select-mode')
}
function selectRemote(i, event){
  if (suppressNextRowClick) return
  const entry = lastDirEntries[i]
  if (!entry) return
  const shift = !!(event && event.shiftKey)
  const ctrl = !!(event && (event.ctrlKey || event.metaKey))
  if (shift && remoteAnchorEntry) {
    const rows = [...ui('fileRows').querySelectorAll('[data-entry]')]
    const aIdx = rows.findIndex(r => lastDirEntries[r.dataset.entry] === remoteAnchorEntry)
    const bIdx = rows.findIndex(r => Number(r.dataset.entry) === i)
    if (aIdx >= 0 && bIdx >= 0) {
      enterSelectModeKeep()
      if (!ctrl) selectedRemoteSet.clear()
      const lo = Math.min(aIdx, bIdx), hi = Math.max(aIdx, bIdx)
      for (let k = lo; k <= hi; k++) {
        const ent = lastDirEntries[rows[k].dataset.entry]
        if (ent) selectedRemoteSet.add(ent)
      }
      remoteChoice = entry
      syncRemoteSelectionUI()
      return
    }
  }
  if (ctrl) {
    if (!remoteSelectMode) {
      enterSelectModeKeep()
      if (remoteChoice && remoteChoice !== entry) selectedRemoteSet.add(remoteChoice)
    }
    toggleRemoteCheck(i, !selectedRemoteSet.has(entry))
    return
  }
  if (remoteSelectMode) {
    toggleRemoteCheck(i, !selectedRemoteSet.has(entry))
    return
  }
  if (entry.is_dir) return loadDir(entry.path)
  remoteChoice = entry
  remoteAnchorEntry = entry
  for (const row of ui('fileRows').querySelectorAll('[data-entry]')){
    row.classList.toggle('picked', lastDirEntries[row.dataset.entry] === remoteChoice)
  }
}
async function downloadSelection(){
  if (!state.controller?.connected) {
    resetFileBrowser()
    return toast('请先连接目标机', true)
  }
  if (!remoteSelectMode) {
    if (!hasLoadedFiles || !lastDirEntries.length) return toast('当前目录没有可下载的项目', true)
    selectedRemoteSet.clear()
    remoteChoice = null
    setSelectMode(true)
    return
  }
  const picked = getSelectedRemotes()
  if (!picked.length) {
    const pane = ui('remotePane')
    pane?.classList.remove('pulse-check')
    void pane?.offsetWidth
    pane?.classList.add('pulse-check')
    return toast('请先勾选要下载的文件或文件夹', true)
  }
  if (picked.length === 1) {
    const one = picked[0]
    setSelectMode(false)
    if (one.is_dir) return promptDownloadFolder(one.path)
    return downloadFile(one.path, one.size)
  }
  const files = picked.filter(e => !e.is_dir)
  const dirs = picked.filter(e => e.is_dir)
  const items = files.map(e => ({
    remote_path: e.path,
    rel_path: '',
    size: Number(e.size || 0),
    label: e.name,
  }))
  let totalSize = items.reduce((sum, it) => sum + it.size, 0)
  let folderCount = 0
  let truncated = false
  if (dirs.length) {
    toast(`正在扫描 ${dirs.length} 个文件夹内容...`)
    for (const d of dirs) {
      try {
        const res = await api('/api/ctrl/download/scan-dir', { method: 'POST', json: { path: d.path } })
        folderCount += res.folder_count || 1
        truncated = truncated || !!res.truncated
        for (const f of (res.files || [])) {
          const sz = Number(f.size || 0)
          totalSize += sz
          items.push({ remote_path: f.remote_path, rel_path: f.rel_path, size: sz, label: f.rel_path })
        }
      } catch (e) {
        toast(`扫描文件夹 ${d.name} 失败: ${e.message}`, true)
      }
    }
  }
  if (!items.length) return toast('所选文件夹内没有可下载的文件', true)
  setSelectMode(false)
  if (folderCount > 0 || totalSize >= LARGE_UPLOAD_BYTES || items.length >= MANY_UPLOAD_FILES) {
    openDlConfirm({
      title: `确认批量下载（${picked.length} 项）`,
      folderCount,
      totalSize,
      truncated,
      items,
    })
    return
  }
  enqueueDownloads(items)
}
function filterPanes(){
  localChoice=null
  clearRemoteSelection()
  ui('remoteScroll').scrollTop=0
  drawLocal()
  renderFileRows()
}
function refreshPanes(){
  if (!ui('localPane').hidden) readLocal(localStack)
  if (state.controller?.connected) loadDir()
}
function updateFileCount(){
  const count = ui('fileRows').querySelectorAll('[data-entry]').length
  const filtered = ui('fileSearch').value.trim()
  const status = filtered ? `${count} / ${lastDirEntries.length} 项` : `共 ${count} 项`
  const picked = getSelectedRemotes()
  let selText = ''
  if (picked.length) {
    const fileBytes = picked.filter(e => !e.is_dir).reduce((s, e) => s + Number(e.size || 0), 0)
    const dirCnt = picked.filter(e => e.is_dir).length
    const sizePart = fileBytes > 0 ? ' · ' + fmtSize(fileBytes) : ''
    const dirPart = dirCnt > 0 && dirCnt === picked.length ? '（文件夹）' : ''
    selText = `　已选 ${picked.length} 项${dirPart}${sizePart}`
  }
  ui('fileCount').textContent = fileLoading ? '正在读取目录…' : !hasLoadedFiles ? '' : status + selText
}
function renderFileRows(){
  const tbody = ui('fileRows')
  ui('remoteScroll').setAttribute('aria-busy',String(fileLoading))
  for (const b of document.querySelectorAll('[data-sort]')){
    const sorted = b.dataset.sort === orderBy
    b.parentElement.setAttribute('aria-sort',!sorted?'none':sortDirection===1?'ascending':'descending')
  }
  const entries = hasLoadedFiles ? lastDirEntries.map((e,i)=>({e,i})).filter(x=>visibleFile(x.e)) : []
  entries.sort((a,b)=>compareFiles(a.e,b.e))
  if (!entries.length){
    let message = ui('fileSearch').value.trim() ? '没有匹配的文件' : '此文件夹为空'
    let action = ''
    if (!state.controller?.connected) {
      message = '尚未连接远程设备'
      action = '<button class="btn" onclick="goView(\'home\')">去连接设备</button>'
    } else if (!hasLoadedFiles){
      message = fileLoading ? '正在读取目录…' : fileError || '请选择远程目录'
      if (!fileLoading) action='<button class="btn" onclick="loadDir()">重新加载</button>'
    }
    tbody.innerHTML = `<tr><td colspan="5" class="vacant"><div>${esc(message)}</div>${action}</td></tr>`
  } else {
    const cuts = cutPathSet()
    tbody.innerHTML = entries.map(({e,i})=>{
      const dl = e.is_dir
        ? `<button class="plain download-entry" title="下载文件夹" onclick="promptDownloadFolder(lastDirEntries[${i}].path)">${glyph('download')}</button>`
        : `<button class="plain download-entry" title="下载到本机" onclick="downloadFile(lastDirEntries[${i}].path, Number(lastDirEntries[${i}].size||0))">${glyph('download')}</button>`
      const edit = e.is_dir ? '' : `<button class="plain edit-entry" title="查看或编辑" onclick="editFile(lastDirEntries[${i}].path)">${glyph('pencil')}</button>`
      const cls = [selectedRemoteSet.has(e)?'picked':'', cuts.has(normDirPath(e.path))?'cut-item':''].filter(Boolean).join(' ')
      return `<tr data-entry="${i}" class="${cls}" oncontextmenu="openFileCtxMenu(event,${i})">
        ${fileCell(e,i,true)}
        <td class="file-actions">${dl}${edit}<button class="plain more-entry" title="更多操作" onclick="openFileCtxMenu(event,${i})">${glyph('more')}</button></td>
      </tr>`
    }).join('')
  }
  syncRemoteSelectionUI()
}
ui('remoteScroll')?.addEventListener('contextmenu', event => {
  if (!event.target.closest('[data-entry]') && typeof openBlankFileCtxMenu === 'function') {
    openBlankFileCtxMenu(event)
  }
})
;(function initFileMarqueeSelection(){
  const scrollEl = ui('remoteScroll')
  const boxEl = ui('remoteMarquee')
  if (!scrollEl || !boxEl) return
  let stateM = null
  let autoRaf = 0

  function updateMarquee(clientX, clientY) {
    if (!stateM) return
    const rect = scrollEl.getBoundingClientRect()
    const curX = Math.max(0, Math.min(scrollEl.scrollWidth, clientX - rect.left + scrollEl.scrollLeft))
    const curY = Math.max(0, Math.min(scrollEl.scrollHeight, clientY - rect.top + scrollEl.scrollTop))
    const left = Math.min(stateM.startX, curX)
    const top = Math.min(stateM.startY, curY)
    const width = Math.abs(curX - stateM.startX)
    const height = Math.abs(curY - stateM.startY)
    boxEl.style.left = left + 'px'
    boxEl.style.top = top + 'px'
    boxEl.style.width = width + 'px'
    boxEl.style.height = height + 'px'

    const right = left + width
    const bottom = top + height
    selectedRemoteSet.clear()
    for (const item of stateM.base) selectedRemoteSet.add(item)
    let lastHit = null
    for (const row of ui('fileRows').querySelectorAll('[data-entry]')) {
      const r = row.getBoundingClientRect()
      const rTop = r.top - rect.top + scrollEl.scrollTop
      const rBottom = r.bottom - rect.top + scrollEl.scrollTop
      const rLeft = r.left - rect.left + scrollEl.scrollLeft
      const rRight = r.right - rect.left + scrollEl.scrollLeft
      if (rBottom >= top && rTop <= bottom && rRight >= left && rLeft <= right) {
        const entry = lastDirEntries[row.dataset.entry]
        if (entry) {
          selectedRemoteSet.add(entry)
          lastHit = entry
        }
      }
    }
    if (lastHit) {
      remoteChoice = lastHit
      remoteAnchorEntry = lastHit
    }
    syncRemoteSelectionUI()
  }

  function tickAutoScroll() {
    if (!stateM || !stateM.active) { autoRaf = 0; return }
    const rect = scrollEl.getBoundingClientRect()
    const topEdge = rect.top + 48
    const botEdge = rect.bottom - 24
    let dy = 0
    if (stateM.lastY < topEdge) dy = -Math.min(18, Math.ceil((topEdge - stateM.lastY) / 3))
    else if (stateM.lastY > botEdge) dy = Math.min(18, Math.ceil((stateM.lastY - botEdge) / 3))
    if (dy !== 0) {
      const prev = scrollEl.scrollTop
      scrollEl.scrollTop += dy
      if (scrollEl.scrollTop !== prev) updateMarquee(stateM.lastX, stateM.lastY)
    }
    autoRaf = requestAnimationFrame(tickAutoScroll)
  }

  function finishMarquee() {
    if (autoRaf) { cancelAnimationFrame(autoRaf); autoRaf = 0 }
    if (!stateM) return
    const wasActive = stateM.active
    stateM = null
    boxEl.classList.add('hidden')
    scrollEl.classList.remove('marquee-dragging')
    if (wasActive) {
      suppressNextRowClick = true
      setTimeout(() => { suppressNextRowClick = false }, 0)
      if (!selectedRemoteSet.size) setSelectMode(false)
    }
  }

  scrollEl.addEventListener('mousedown', event => {
    if (event.button !== 0 || !state.controller?.connected || !hasLoadedFiles) return
    if (event.target.closest('thead,.file-actions,.file-check,input,select,.vacant')) return
    const rows = ui('fileRows').querySelectorAll('[data-entry]')
    if (!rows.length) return
    const rect = scrollEl.getBoundingClientRect()
    // Ignore clicks on the native scrollbars.
    if (event.clientX >= rect.left + scrollEl.clientWidth || event.clientY >= rect.top + scrollEl.clientHeight) return
    const additive = event.ctrlKey || event.metaKey || event.shiftKey
    stateM = {
      active: false,
      startClientX: event.clientX,
      startClientY: event.clientY,
      lastX: event.clientX,
      lastY: event.clientY,
      startX: event.clientX - rect.left + scrollEl.scrollLeft,
      startY: event.clientY - rect.top + scrollEl.scrollTop,
      base: additive ? new Set(selectedRemoteSet) : new Set(),
    }
  })

  window.addEventListener('mousemove', event => {
    if (!stateM) return
    stateM.lastX = event.clientX
    stateM.lastY = event.clientY
    if (!stateM.active) {
      if (Math.hypot(event.clientX - stateM.startClientX, event.clientY - stateM.startClientY) < 6) return
      stateM.active = true
      enterSelectModeKeep()
      scrollEl.classList.add('marquee-dragging')
      boxEl.classList.remove('hidden')
      try { window.getSelection()?.removeAllRanges() } catch {}
      if (!autoRaf) autoRaf = requestAnimationFrame(tickAutoScroll)
    }
    event.preventDefault()
    updateMarquee(event.clientX, event.clientY)
  })

  window.addEventListener('mouseup', finishMarquee)
  window.addEventListener('blur', finishMarquee)
})()
ui('fileRows').addEventListener('click',event=>{
  const row = event.target.closest('[data-entry]')
  if (row && !event.target.closest('button,input,.file-actions,.file-check')) selectRemote(Number(row.dataset.entry), event)
})
ui('fileRows').addEventListener('dblclick',event=>{
  if (remoteSelectMode) return
  const row = event.target.closest('[data-entry]')
  if (!row || event.target.closest('.file-actions,.file-check,input')) return
  const entry = lastDirEntries[row.dataset.entry]
  if (entry && !entry.is_dir) editFile(entry.path)
})
drawLocal()

// Themed custom dropdown menus for all <select> controls (replaces unstyled OS popups).
const themedSelects = new Map()
let activeSelect = null
const selectMenuEl = document.createElement('div')
selectMenuEl.id = 'arSelectMenu'
selectMenuEl.className = 'ar-select-menu hidden'
selectMenuEl.setAttribute('role', 'listbox')
document.body.appendChild(selectMenuEl)

function closeThemedSelect(returnFocus){
  if (!activeSelect) return
  const entry = themedSelects.get(activeSelect)
  selectMenuEl.classList.add('hidden')
  selectMenuEl.replaceChildren()
  if (entry) {
    entry.btn.setAttribute('aria-expanded', 'false')
    entry.btn.classList.remove('open')
    if (returnFocus) entry.btn.focus()
  }
  activeSelect = null
}
function syncThemedSelect(sel){
  const entry = themedSelects.get(sel)
  if (!entry) return
  const opt = sel.options[sel.selectedIndex] || sel.options[0]
  entry.label.textContent = opt ? opt.textContent : ''
  entry.btn.disabled = !!sel.disabled
  entry.btn.hidden = !!sel.hidden
  entry.btn.title = sel.title || (opt ? opt.textContent : '')
  if (sel.getAttribute('aria-label')) entry.btn.setAttribute('aria-label', sel.getAttribute('aria-label'))
}
function syncThemedSelects(){
  for (const [sel, entry] of [...themedSelects.entries()]) {
    if (!sel.isConnected) {
      entry.btn.remove()
      themedSelects.delete(sel)
      continue
    }
    syncThemedSelect(sel)
  }
}
function positionThemedMenu(btn){
  const rect = btn.getBoundingClientRect()
  const isBreadcrumb = btn.classList.contains('ar-select-crumb')
  const minW = isBreadcrumb ? Math.max(150, rect.width) : Math.max(rect.width, 132)
  selectMenuEl.style.minWidth = minW + 'px'
  selectMenuEl.style.maxWidth = Math.min(340, window.innerWidth - 16) + 'px'
  selectMenuEl.style.left = '0px'
  selectMenuEl.style.top = '0px'
  selectMenuEl.classList.remove('hidden')
  const mRect = selectMenuEl.getBoundingClientRect()
  const spaceBelow = window.innerHeight - rect.bottom - 10
  const spaceAbove = rect.top - 10
  const openUp = spaceBelow < mRect.height && spaceAbove > spaceBelow
  const top = openUp ? Math.max(8, rect.top - mRect.height - 6) : Math.min(window.innerHeight - mRect.height - 8, rect.bottom + 6)
  const left = Math.max(8, Math.min(rect.left, window.innerWidth - mRect.width - 8))
  selectMenuEl.style.top = top + 'px'
  selectMenuEl.style.left = left + 'px'
}
function openThemedSelect(sel){
  if (sel.disabled) return
  if (activeSelect === sel) return closeThemedSelect(true)
  closeThemedSelect(false)
  const host = document.fullscreenElement || document.body
  if (selectMenuEl.parentElement !== host) host.appendChild(selectMenuEl)
  const entry = themedSelects.get(sel)
  if (!entry) return
  activeSelect = sel
  selectMenuEl.replaceChildren()
  const isBreadcrumb = entry.btn.classList.contains('ar-select-crumb')
  for (let i = 0; i < sel.options.length; i++) {
    const opt = sel.options[i]
    if (isBreadcrumb && i === 0 && opt.disabled) continue
    const item = document.createElement('button')
    item.type = 'button'
    item.className = 'ar-select-opt'
    item.setAttribute('role', 'option')
    item.dataset.index = String(i)
    const selected = i === sel.selectedIndex && !opt.disabled
    item.setAttribute('aria-selected', String(selected))
    if (selected) item.classList.add('selected')
    if (opt.disabled) item.disabled = true
    item.innerHTML = `<span>${esc(opt.textContent)}</span>${selected ? '<i class="ar-opt-check">' + glyph('check') + '</i>' : ''}`
    item.onclick = () => {
      const changed = sel.selectedIndex !== i
      sel.selectedIndex = i
      syncThemedSelect(sel)
      closeThemedSelect(true)
      if (changed) sel.dispatchEvent(new Event('change', { bubbles: true }))
    }
    selectMenuEl.appendChild(item)
  }
  entry.btn.setAttribute('aria-expanded', 'true')
  entry.btn.classList.add('open')
  positionThemedMenu(entry.btn)
  const cur = selectMenuEl.querySelector('.ar-select-opt.selected') || selectMenuEl.querySelector('.ar-select-opt:not(:disabled)')
  if (cur) cur.scrollIntoView({ block: 'nearest' })
}
function enhanceSelect(sel){
  if (!sel || themedSelects.has(sel)) return
  const btn = document.createElement('button')
  btn.type = 'button'
  const isBreadcrumb = sel.closest('#breadcrumbs') !== null
  const isCompact = sel.classList.contains('select-compact') || sel.id === 'appearance'
  btn.className = 'ar-select'
    + (isCompact ? ' ar-select-compact' : '')
    + (isBreadcrumb ? ' ar-select-crumb ' + sel.className : '')
  btn.setAttribute('aria-haspopup', 'listbox')
  btn.setAttribute('aria-expanded', 'false')
  const label = document.createElement('span')
  label.className = 'ar-select-label'
  const arrow = document.createElement('i')
  arrow.className = 'ar-select-caret'
  arrow.innerHTML = glyph('down')
  btn.append(label)
  if (!isBreadcrumb) btn.append(arrow)
  btn.onclick = e => { e.preventDefault(); e.stopPropagation(); openThemedSelect(sel) }
  btn.onkeydown = e => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp' || e.key === ' ' || e.key === 'Enter') {
      e.preventDefault()
      openThemedSelect(sel)
    }
  }
  sel.classList.add('ar-select-native')
  sel.tabIndex = -1
  sel.setAttribute('aria-hidden', 'true')
  sel.insertAdjacentElement('afterend', btn)
  themedSelects.set(sel, { btn, label })
  // Intercept programmatic .value updates so custom trigger stays synced automatically.
  const desc = Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value')
  if (desc && desc.set && desc.get) {
    Object.defineProperty(sel, 'value', {
      configurable: true,
      get(){ return desc.get.call(this) },
      set(v){ desc.set.call(this, v); syncThemedSelect(this) }
    })
  }
  sel.addEventListener('change', () => syncThemedSelect(sel))
  syncThemedSelect(sel)
}
for (const sel of document.querySelectorAll('select')) enhanceSelect(sel)
document.addEventListener('click', e => {
  if (activeSelect && !selectMenuEl.contains(e.target)) {
    const entry = themedSelects.get(activeSelect)
    if (!entry || !entry.btn.contains(e.target)) closeThemedSelect(false)
  }
})
document.addEventListener('keydown', e => {
  if (!activeSelect) return
  if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closeThemedSelect(true); return }
  const opts = [...selectMenuEl.querySelectorAll('.ar-select-opt:not(:disabled)')]
  if (!opts.length) return
  let idx = opts.findIndex(o => o === document.activeElement)
  if (idx < 0) idx = opts.findIndex(o => o.classList.contains('selected'))
  if (e.key === 'ArrowDown') { e.preventDefault(); opts[(idx + 1 + opts.length) % opts.length].focus() }
  else if (e.key === 'ArrowUp') { e.preventDefault(); opts[(idx - 1 + opts.length) % opts.length].focus() }
  else if (e.key === 'Home') { e.preventDefault(); opts[0].focus() }
  else if (e.key === 'End') { e.preventDefault(); opts[opts.length - 1].focus() }
}, true)
window.addEventListener('resize', () => closeThemedSelect(false))
window.addEventListener('scroll', e => { if (activeSelect && !selectMenuEl.contains(e.target)) closeThemedSelect(false) }, true)

// ---- Human Remote Desktop (Sunlogin-style interactive viewport) ----
const RD_STREAM_KEY = 'ar_desktop_stream_v1'
const rdPresets = {
  smooth:   { max_width: 960,  quality: 55, fps: 20, max_bitrate_kbps: 2000 },
  balanced: { max_width: 1280, quality: 70, fps: 24, max_bitrate_kbps: 4500 },
  hd:       { max_width: 1920, quality: 82, fps: 30, max_bitrate_kbps: 10000 }
}
let rdStreamCfg = (function loadDesktopStreamCfg(){
  try {
    const s = JSON.parse(localStorage.getItem(RD_STREAM_KEY) || 'null')
    if (s && typeof s === 'object') return Object.assign({ preset: 'balanced', max_width: 1280, quality: 70, fps: 24, max_bitrate_kbps: 0, audio_enabled: false, mute_host: false }, s)
  } catch {}
  return { preset: 'balanced', max_width: 1280, quality: 70, fps: 24, max_bitrate_kbps: 0, audio_enabled: false, mute_host: false }
})()
const rdCodeMap = {
  Backspace:'backspace', Tab:'tab', Enter:'enter', NumpadEnter:'enter',
  Escape:'esc', Space:'space',
  PageUp:'pageup', PageDown:'pagedown', End:'end', Home:'home',
  ArrowLeft:'left', ArrowUp:'up', ArrowRight:'right', ArrowDown:'down',
  Insert:'insert', Delete:'delete',
  ShiftLeft:'shift', ShiftRight:'shift',
  ControlLeft:'ctrl', ControlRight:'ctrl',
  AltLeft:'alt', AltRight:'alt',
  MetaLeft:'win', MetaRight:'win',
  CapsLock:'capslock', NumLock:'numlock', ScrollLock:'scrolllock',
  PrintScreen:'printscreen', Pause:'pause', ContextMenu:'apps',
  Semicolon:';', Equal:'=', Comma:',', Minus:'-', Period:'.', Slash:'/',
  Backquote:'`', BracketLeft:'[', Backslash:'\\', BracketRight:']', Quote:"'",
  Numpad0:'numpad0', Numpad1:'numpad1', Numpad2:'numpad2', Numpad3:'numpad3', Numpad4:'numpad4',
  Numpad5:'numpad5', Numpad6:'numpad6', Numpad7:'numpad7', Numpad8:'numpad8', Numpad9:'numpad9',
  NumpadMultiply:'numpadmultiply', NumpadAdd:'numpadadd', NumpadSubtract:'numpadsubtract',
  NumpadDecimal:'numpaddecimal', NumpadDivide:'numpaddivide'
}

let rdWS = null
let rdStreamToken = 0
let rdConnected = false
let rdManualStopped = false
let rdControlMode = true
let rdScaleMode = 'fit' // 'fit' | 'actual'
let rdPendingMeta = null
let rdPendingAudioMeta = null
let rdPendingBinKind = ''
let rdAudioCtx = null
let rdAudioNextTime = 0
let rdHostMutedLive = false
let rdDecoding = false
let rdDrawQueue = []
let rdNeedKeyframe = false
let rdLastMoveAt = 0
let rdLastMoveX = -1
let rdLastMoveY = -1
let rdHeldKeys = new Set()
let rdHeldButtons = new Set()
let rdActivePointerId = null
let rdWasCtrlConnected = false

function rdMapKey(e){
  const c = e.code || ''
  if (rdCodeMap[c]) return rdCodeMap[c]
  if (/^Key[A-Z]$/.test(c)) return c.slice(3).toLowerCase()
  if (/^Digit[0-9]$/.test(c)) return c.slice(5)
  if (/^F([1-9]|1[0-2])$/.test(c)) return c.toLowerCase()
  const k = (e.key || '').toLowerCase()
  if (k.length === 1 && ((k >= 'a' && k <= 'z') || (k >= '0' && k <= '9'))) return k
  return ''
}

function rdIsStreaming(){
  return !!(rdWS && rdWS.readyState === WebSocket.OPEN)
}

const rdInteraction = new DesktopInteraction({
  correct(point) {
    const marker = ui('rdRemotePointer'), canvas = ui('rdCanvas')
    marker.hidden = !point
    if (!point) return
    marker.style.left = (point.x * 100 / Math.max(1, canvas.width - 1)) + '%'
    marker.style.top = (point.y * 100 / Math.max(1, canvas.height - 1)) + '%'
  },
  changed: () => rdApplyConfig(),
  recover() {
    rdDrawQueue = []
    rdNeedKeyframe = true
    rdSend({type:'force_frame'})
  }
})

function rdSend(obj){
  if (!rdIsStreaming()) return false
  if (rdInteraction.blocked && (obj.type === 'mouse' || obj.type === 'key') && obj.op !== 'up') return false
  rdInteraction.input(obj)
  try { rdWS.send(JSON.stringify(obj)); return true } catch { return false }
}

function rdSetStatus(kind, text){
  const dot = ui('rdDot'), lbl = ui('rdStatusText')
  if (dot) {
    dot.className = 'dot' + (kind === 'ok' ? ' ok' : kind === 'warn' ? ' warn' : kind === 'err' ? ' err' : '')
  }
  if (lbl) lbl.textContent = text
}

function rdShowOverlay(title, desc, opts = {}){
  const ov = ui('rdOverlay')
  if (!ov) return
  ov.classList.remove('hidden')
  ui('rdOverlayTitle').textContent = title
  ui('rdOverlayDesc').textContent = desc
  const pBtn = ui('rdOverlayPrimary')
  const rBtn = ui('rdOverlayRetry')
  const rsBtn = ui('rdOverlayResumeSelf')
  if (pBtn) pBtn.classList.toggle('hidden', opts.hideHome === true)
  if (rsBtn) rsBtn.classList.toggle('hidden', !opts.showResumeSelf)
  if (rBtn) {
    rBtn.classList.toggle('hidden', !opts.showRetry)
    if (opts.retryLabel) rBtn.textContent = opts.retryLabel
  }
}

function rdHideOverlay(){
  const ov = ui('rdOverlay')
  if (ov) ov.classList.add('hidden')
}

function rdSyncControlsUI(){
  const viewOnly = !!(state.controller?.sys_info?.desktop_view_only || state.controller?.sys_info?.read_only)
  if (viewOnly && rdControlMode) {
    rdControlMode = false
    rdApplyConfig()
  }
  const btn = ui('rdToggleBtn')
  if (btn) {
    const active = !!(rdWS && (rdWS.readyState === WebSocket.OPEN || rdWS.readyState === WebSocket.CONNECTING))
    btn.textContent = active ? '停止' : '开始'
    btn.className = active ? 'btn btn-sm' : 'btn btn-primary btn-sm'
    btn.disabled = !state.controller?.connected
  }
  const modeBtn = ui('rdModeBtn')
  const canvas = ui('rdCanvas')
  if (modeBtn) {
    modeBtn.disabled = viewOnly
    modeBtn.textContent = rdControlMode ? '控制中' : '仅查看'
    modeBtn.classList.toggle('rd-mode-ctrl', rdControlMode)
    modeBtn.classList.toggle('rd-mode-view', !rdControlMode)
  }
  if (canvas) {
    canvas.classList.toggle('controlling', rdControlMode)
    canvas.classList.toggle('view-only', !rdControlMode)
  }
  const targetOS = String(state.controller?.target?.os || state.controller?.sys_info?.os || '').toLowerCase()
  const isAndroidTarget = targetOS === 'linux' || targetOS === 'android'
  ui('rdAndroidKeys')?.classList.toggle('hidden', !isAndroidTarget)
  ui('rdWinKeys')?.classList.toggle('hidden', isAndroidTarget)
  const rail = ui('rdAndroidRail')
  if (rail) {
    rail.classList.toggle('hidden', !isAndroidTarget || !rdConnected)
    for (const b of rail.querySelectorAll('#rdRailBody button')) {
      const isToolOrZoom = b.classList.contains('rd-rail-tool') || !!b.closest('.rd-rail-zoom-row')
      b.disabled = !rdConnected || (!isToolOrZoom && !rdControlMode)
    }
  }
  if (canvas) {
    canvas.classList.toggle('rd-device-frame', isAndroidTarget)
  }
  rdSyncCanvasToolUI()
  const hint = ui('rdHintFoot')
  if (hint) {
    hint.textContent = rdCanvasTool === 'pan'
      ? '移屏模式：按住拖动画布位置 · 滚轮缩放画面 · 双击复位 · 切回「操控」恢复触控'
      : (isAndroidTarget
        ? '左键点击=触控 · 按住拖动=滑动 · 右键=返回 · 中键=主页 · Ctrl+滚轮=缩放画面'
        : '点击画面以捕获键盘 · 支持中文输入法 · Ctrl+滚轮=缩放画面 · 对方按 Esc 暂停操控')
    hint.classList.toggle('hidden', !rdConnected || (!rdControlMode && rdCanvasTool !== 'pan'))
  }
  rdLayoutCanvas()
  rdApplyRailLayout()
}

let rdCanvasTool = 'control' // 'control' | 'pan'
let rdCanvasZoom = 1
let rdCanvasPanX = 0
let rdCanvasPanY = 0

function rdSyncCanvasToolUI(){
  const vp = ui('rdViewport')
  if (vp) vp.classList.toggle('pan-tool', rdCanvasTool === 'pan')
  const topBtn = ui('rdPanToolBtn')
  if (topBtn) {
    topBtn.classList.toggle('rd-mode-ctrl', rdCanvasTool === 'pan')
    topBtn.textContent = rdCanvasTool === 'pan' ? '移屏中' : '拖动画布'
    topBtn.disabled = !rdConnected
  }
  const topZoom = ui('rdTopZoomGroup')
  if (topZoom) {
    topZoom.classList.toggle('hidden', !rdConnected || (rdCanvasTool !== 'pan' && rdCanvasZoom === 1))
  }
  const zoomText = rdCanvasZoom === 1 ? '1×' : rdCanvasZoom.toFixed(1).replace(/\.0$/, '') + '×'
  const tzr = ui('rdTopZoomReset')
  if (tzr) tzr.textContent = zoomText
  ui('rdRailToolCtrl')?.classList.toggle('active', rdCanvasTool === 'control')
  ui('rdRailToolPan')?.classList.toggle('active', rdCanvasTool === 'pan')
  const zr = ui('rdRailZoomReset')
  if (zr) zr.textContent = zoomText
}

function rdApplyCanvasTransform(){
  const stage = ui('rdCanvasStage')
  if (!stage) return
  if (rdCanvasZoom === 1 && rdCanvasPanX === 0 && rdCanvasPanY === 0) {
    stage.style.transform = ''
  } else {
    stage.style.transform = `translate(${Math.round(rdCanvasPanX)}px, ${Math.round(rdCanvasPanY)}px) scale(${rdCanvasZoom.toFixed(3)})`
  }
  rdSyncCanvasToolUI()
}

function rdSetCanvasTool(tool){
  rdCanvasTool = tool === 'pan' ? 'pan' : 'control'
  if (rdCanvasTool === 'pan') rdReleaseHeldInputs()
  if (rdIsStreaming()) rdApplyConfig()
  rdSyncControlsUI()
}

function rdTogglePanTool(){
  rdSetCanvasTool(rdCanvasTool === 'pan' ? 'control' : 'pan')
}

function rdStepCanvasZoom(delta){
  rdCanvasZoom = Math.max(0.45, Math.min(3.5, Math.round((rdCanvasZoom + delta) * 100) / 100))
  if (Math.abs(rdCanvasZoom - 1) < 0.04) rdCanvasZoom = 1
  rdApplyCanvasTransform()
}

function rdResetCanvasTransform(){
  rdCanvasZoom = 1
  rdCanvasPanX = 0
  rdCanvasPanY = 0
  rdApplyCanvasTransform()
}

function rdLayoutCanvas(){
  const vp = ui('rdViewport')
  const canvas = ui('rdCanvas')
  if (!vp || !canvas) return
  const cw = canvas.width || 0
  const ch = canvas.height || 0
  if (cw <= 0 || ch <= 0) {
    canvas.style.width = ''
    canvas.style.height = ''
    return
  }
  if (rdScaleMode !== 'fit') {
    canvas.style.width = cw + 'px'
    canvas.style.height = ch + 'px'
    rdApplyRailLayout()
    return
  }
  const cs = getComputedStyle(vp)
  const padX = (parseFloat(cs.paddingLeft) || 0) + (parseFloat(cs.paddingRight) || 0)
  const padY = (parseFloat(cs.paddingTop) || 0) + (parseFloat(cs.paddingBottom) || 0)
  const availW = Math.max(80, vp.clientWidth - padX)
  const availH = Math.max(80, vp.clientHeight - padY)
  const scale = Math.min(availW / cw, availH / ch)
  canvas.style.width = Math.max(1, Math.floor(cw * scale)) + 'px'
  canvas.style.height = Math.max(1, Math.floor(ch * scale)) + 'px'
  rdApplyRailLayout()
}

const RD_RAIL_KEY = 'agentrelay_rd_rail_v1'
let rdRailState = (() => {
  try {
    const raw = JSON.parse(localStorage.getItem(RD_RAIL_KEY) || '{}')
    return {
      x: typeof raw.x === 'number' ? raw.x : null,
      y: typeof raw.y === 'number' ? raw.y : null,
      scale: typeof raw.scale === 'number' ? Math.max(0.65, Math.min(1.5, raw.scale)) : 1,
      folded: !!raw.folded,
    }
  } catch {
    return { x: null, y: null, scale: 1, folded: false }
  }
})()

function rdSaveRailState(){
  try { localStorage.setItem(RD_RAIL_KEY, JSON.stringify(rdRailState)) } catch {}
}

function rdToggleRailFold(){
  rdRailState.folded = !rdRailState.folded
  rdSaveRailState()
  rdApplyRailLayout()
}

function rdResetRail(){
  rdRailState = { x: null, y: null, scale: 1, folded: false }
  rdSaveRailState()
  rdApplyRailLayout()
}

function rdApplyRailLayout(){
  const host = ui('rdStageBody') || ui('rdViewport')
  const rail = ui('rdAndroidRail')
  if (!host || !rail || rail.classList.contains('hidden')) return
  const scale = Math.max(0.65, Math.min(1.5, Number(rdRailState.scale) || 1))
  rdRailState.scale = scale
  rail.style.setProperty('--rd-rail-scale', scale.toFixed(3))
  rail.classList.toggle('folded', !!rdRailState.folded)
  const foldBtn = ui('rdRailFoldBtn')
  if (foldBtn) foldBtn.textContent = rdRailState.folded ? '+' : '−'

  const vw = host.clientWidth || 0
  const vh = host.clientHeight || 0
  const rw = rail.offsetWidth || 60
  const rh = rail.offsetHeight || 280
  if (vw <= 0 || vh <= 0) return

  let left, top
  if (rdRailState.x === null || rdRailState.y === null) {
    const cv = ui('rdCanvas')
    const cvRect = cv ? cv.getBoundingClientRect() : null
    const hostRect = host.getBoundingClientRect()
    if (cvRect && cvRect.width > 20) {
      const rightOfCanvas = (cvRect.right - hostRect.left) + 14
      left = rightOfCanvas + rw + 8 <= vw ? rightOfCanvas : (vw - rw - 12)
    } else {
      left = vw - rw - 14
    }
    top = Math.round((vh - rh) / 2)
  } else {
    left = rdRailState.x
    top = rdRailState.y
  }
  const margin = 8
  left = Math.max(margin, Math.min(Math.max(margin, vw - rw - margin), Math.round(left)))
  top = Math.max(margin, Math.min(Math.max(margin, vh - rh - margin), Math.round(top)))
  if (rdRailState.x !== null && rdRailState.y !== null) {
    rdRailState.x = left
    rdRailState.y = top
  }
  rail.style.left = left + 'px'
  rail.style.top = top + 'px'
  rail.style.right = 'auto'
  rail.style.bottom = 'auto'
}

function rdReleaseHeldInputs(){
  rdInteraction.cancelMove()
  if (rdHeldButtons.size) {
    for (const button of [...rdHeldButtons]) {
      rdSend({ type: 'mouse', op: 'up', button })
    }
    rdHeldButtons.clear()
  }
  if (rdHeldKeys.size) {
    for (const key of [...rdHeldKeys]) {
      rdSend({ type: 'key', op: 'up', key })
    }
    rdHeldKeys.clear()
  }
}

function rdSaveStreamCfg(){
  try { localStorage.setItem(RD_STREAM_KEY, JSON.stringify(rdStreamCfg)) } catch {}
}

function rdSyncStreamMenuUI(){
  const sel = ui('rdQuality')
  if (sel && sel.value !== (rdStreamCfg.preset || 'balanced')) {
    sel.value = rdStreamCfg.preset || 'balanced'
    syncThemedSelect(sel)
  }
  const fi = ui('rdFpsInput'), bi = ui('rdBitrateInput')
  if (fi) fi.value = String(rdStreamCfg.fps || 24)
  if (bi) bi.value = String(rdStreamCfg.max_bitrate_kbps || 0)
  const fl = ui('rdFpsLabel'), bl = ui('rdBitrateLabel'), wl = ui('rdWidthLabel')
  if (fl) fl.textContent = `${rdStreamCfg.fps || 24} FPS`
  const kbps = rdStreamCfg.max_bitrate_kbps || 0
  if (bl) bl.textContent = kbps > 0 ? `${(kbps / 1000).toFixed(kbps % 1000 === 0 ? 0 : 1)} Mbps` : '自动'
  if (wl) wl.textContent = rdStreamCfg.max_width >= 2560 ? '原画' : `${rdStreamCfg.max_width || 1280}px`
  for (const b of document.querySelectorAll('#rdWidthChips button')) {
    b.classList.toggle('active', Number(b.dataset.w) === Number(rdStreamCfg.max_width))
  }
  rdSyncAudioUI()
}

function rdSyncAudioUI(){
  const ab = ui('rdAudioBtn'), mb = ui('rdMuteHostBtn'), al = ui('rdAudioLabel')
  if (ab) {
    ab.classList.toggle('active', !!rdStreamCfg.audio_enabled)
    ab.textContent = rdStreamCfg.audio_enabled ? '声音：开' : '声音：关'
  }
  if (mb) {
    mb.classList.toggle('active', !!rdStreamCfg.mute_host)
    mb.textContent = rdStreamCfg.mute_host ? (rdHostMutedLive ? '静音对方：已屏蔽' : '静音对方：开') : '静音对方：关'
  }
  if (al) al.textContent = rdStreamCfg.audio_enabled ? (rdHostMutedLive ? '传输中 · 对方已静音' : '传输中') : '已关闭'
}

function rdAudioUnlock(){
  const AC = window.AudioContext || window.webkitAudioContext
  if (!AC) return null
  if (!rdAudioCtx) {
    try { rdAudioCtx = new AC() } catch { return null }
  }
  if (rdAudioCtx.state === 'suspended') {
    try { rdAudioCtx.resume() } catch {}
  }
  return rdAudioCtx
}

function rdAudioStop(){
  rdAudioNextTime = 0
  rdHostMutedLive = false
  if (rdAudioCtx) {
    try { rdAudioCtx.close() } catch {}
    rdAudioCtx = null
  }
  rdSyncAudioUI()
}

function rdAudioPlayPCM(buf, sampleRate, channels){
  if (!rdStreamCfg.audio_enabled || !buf || !buf.byteLength) return
  const ctx = rdAudioUnlock()
  if (!ctx) return
  const ch = Math.max(1, channels || 2)
  const sr = Math.max(8000, sampleRate || 24000)
  const frames = Math.floor(buf.byteLength / (ch * 2))
  if (frames <= 0) return
  const view = new DataView(buf)
  const audioBuf = ctx.createBuffer(ch, frames, sr)
  for (let c = 0; c < ch; c++) {
    const out = audioBuf.getChannelData(c)
    for (let i = 0; i < frames; i++) {
      out[i] = view.getInt16((i * ch + c) * 2, true) / 32768
    }
  }
  const now = ctx.currentTime
  if (rdAudioNextTime < now || rdAudioNextTime - now > 0.24) {
    rdAudioNextTime = now + 0.055
  }
  const src = ctx.createBufferSource()
  src.buffer = audioBuf
  src.connect(ctx.destination)
  src.start(rdAudioNextTime)
  rdAudioNextTime += audioBuf.duration
}

function rdToggleAudio(){
  rdStreamCfg.audio_enabled = !rdStreamCfg.audio_enabled
  if (rdStreamCfg.audio_enabled) rdAudioUnlock()
  else rdAudioStop()
  rdSaveStreamCfg()
  rdSyncAudioUI()
  rdSend({ type: 'config', audio_enabled: !!rdStreamCfg.audio_enabled, mute_host: !!rdStreamCfg.mute_host })
}

function rdToggleMuteHost(){
  rdStreamCfg.mute_host = !rdStreamCfg.mute_host
  rdSaveStreamCfg()
  rdSyncAudioUI()
  rdSend({ type: 'config', audio_enabled: !!rdStreamCfg.audio_enabled, mute_host: !!rdStreamCfg.mute_host })
}

function rdOnPresetChange(){
  const val = ui('rdQuality')?.value || 'balanced'
  if (rdPresets[val]) {
    const p = rdPresets[val]
    rdStreamCfg = Object.assign({}, rdStreamCfg, { preset: val, max_width: p.max_width, quality: p.quality, fps: p.fps, max_bitrate_kbps: p.max_bitrate_kbps })
  } else {
    rdStreamCfg.preset = 'custom'
    ui('rdStreamMenu')?.classList.remove('hidden')
  }
  rdSaveStreamCfg()
  rdSyncStreamMenuUI()
  rdApplyConfig()
}

function rdToggleStreamMenu(e){
  e.stopPropagation()
  ui('rdKeysMenu')?.classList.add('hidden')
  const menu = ui('rdStreamMenu')
  if (menu) {
    rdSyncStreamMenuUI()
    menu.classList.toggle('hidden')
  }
}

function rdOnCustomInput(){
  rdStreamCfg.preset = 'custom'
  rdStreamCfg.fps = parseInt(ui('rdFpsInput')?.value || '24', 10) || 24
  rdStreamCfg.max_bitrate_kbps = parseInt(ui('rdBitrateInput')?.value || '0', 10) || 0
  rdSyncStreamMenuUI()
}

function rdOnCustomCommit(){
  rdOnCustomInput()
  rdSaveStreamCfg()
  rdApplyConfig()
}

function rdSelectWidth(w){
  rdStreamCfg.preset = 'custom'
  rdStreamCfg.max_width = w
  rdStreamCfg.quality = w >= 1920 ? 82 : w >= 1280 ? 70 : 56
  rdSaveStreamCfg()
  rdSyncStreamMenuUI()
  rdApplyConfig()
}

function rdApplyConfig(){
  if (!rdIsStreaming()) return
  rdReleaseHeldInputs()
  rdDrawQueue = []
  rdNeedKeyframe = true
  rdLastMoveX = rdLastMoveY = -1
  const os = String(state.controller?.target?.os || state.controller?.sys_info?.os || '').toLowerCase()
  if (state.controller?.sys_info?.desktop_view_only || state.controller?.sys_info?.read_only) rdControlMode = false
  const disp = parseInt(ui('rdDisplay')?.value ?? '0', 10)
  rdSend({
    type: 'config',
    display_id: Number.isNaN(disp) ? 0 : disp,
    max_width: rdStreamCfg.max_width || 1280,
    quality: rdStreamCfg.quality || 70,
    fps: rdStreamCfg.fps || 24,
    max_bitrate_kbps: rdStreamCfg.max_bitrate_kbps || 0,
    audio_enabled: !!rdStreamCfg.audio_enabled,
    mute_host: !!rdStreamCfg.mute_host,
    input_window: rdControlMode && ui('rdPipeline')?.checked ? 2 : 1,
    ...rdInteraction.configure(os !== 'android' && os !== 'linux' && rdControlMode && rdCanvasTool === 'control' && ui('rdSeparate').checked)
  })
}

function rdPopulateDisplays(displays){
  const sel = ui('rdDisplay')
  if (!sel || !Array.isArray(displays) || !displays.length) return
  const prev = sel.value
  sel.replaceChildren()
  for (const d of displays) {
    const opt = document.createElement('option')
    opt.value = String(d.id)
    const size = d.bounds ? `${d.bounds.width}×${d.bounds.height}` : ''
    const name = d.primary ? '主屏' : `屏 ${d.id + 1}`
    opt.textContent = size ? `${name} · ${size}` : name
    sel.append(opt)
  }
  if (displays.length > 1) {
    const allOpt = document.createElement('option')
    allOpt.value = '-1'
    allOpt.textContent = `全部 (${displays.length}屏)`
    sel.append(allOpt)
  }
  if ([...sel.options].some(o => o.value === prev)) sel.value = prev
  syncThemedSelect(sel)
}

function rdDecodeBlobToBitmap(blob){
  if (typeof createImageBitmap === 'function') {
    return createImageBitmap(blob)
  }
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(blob)
    const img = new Image()
    img.onload = () => { URL.revokeObjectURL(url); resolve(img) }
    img.onerror = err => { URL.revokeObjectURL(url); reject(err) }
    img.src = url
  })
}

function rdEnqueueFrame(blob, meta){
  if (!rdInteraction.current(meta)) return
  meta.received = performance.now()
  // A full keyframe supersedes any queued older frames and clears keyframe recovery state.
  if (!meta || !meta.incremental) {
    rdNeedKeyframe = false
    rdDrawQueue = [{ blob, meta, token: rdStreamToken }]
  } else {
    if (rdNeedKeyframe) return
    rdDrawQueue.push({ blob, meta, token: rdStreamToken })
    if (rdDrawQueue.length > 6) {
      // Excessive backlog: wait for a fresh keyframe rather than patching stale canvas state.
      rdDrawQueue = []
      rdNeedKeyframe = true
      rdSend({ type: 'force_frame' })
      return
    }
  }
  if (!rdDecoding) rdDrainDrawQueue()
}

function rdDrainDrawQueue(){
  if (rdDecoding || !rdDrawQueue.length) return
  const next = rdDrawQueue.shift()
  if (next.token !== rdStreamToken) {
    if (rdDrawQueue.length) rdDrainDrawQueue()
    return
  }
  if (!rdInteraction.begin(next.meta)) {
    rdDrainDrawQueue()
    return
  }
  rdDecoding = true
  const canvas = ui('rdCanvas')
  if (!canvas) { rdDecoding = false; return }
  const ctx = canvas.getContext('2d')
  const finish = () => {
    rdDecoding = false
    if (rdDrawQueue.length) rdDrainDrawQueue()
  }
  const markReady = () => {
    if (next.token !== rdStreamToken || !rdIsStreaming()) return
    rdConnected = true
    rdInteraction.painted(next.meta)
    if (!next.meta.incremental) rdInteraction.render(ui('rdTiming'))
    rdHideOverlay()
    rdSetStatus('ok', rdControlMode ? '操控中' : '查看中')
    rdSyncControlsUI()
  }
  const { blob, meta } = next
  if (meta && meta.incremental && Array.isArray(meta.tiles) && meta.tiles.length) {
    // Dimension mismatch on an incremental patch would clear non-dirty pixels; request full keyframe.
    if (meta.image_width && meta.image_height && (canvas.width !== meta.image_width || canvas.height !== meta.image_height)) {
      rdDrawQueue = []
      rdNeedKeyframe = true
      rdSend({ type: 'force_frame' })
      finish()
      return
    }
    const tiles = meta.tiles
    Promise.allSettled(tiles.map(t => rdDecodeBlobToBitmap(blob.slice(t.offset, t.offset + t.length, 'image/jpeg'))))
      .then(results => {
        const failed = results.some(r => r.status !== 'fulfilled')
        if (failed || next.token !== rdStreamToken || !rdInteraction.current(meta)) {
          for (const r of results) {
            if (r.status === 'fulfilled' && r.value && typeof r.value.close === 'function') r.value.close()
          }
          if (failed && next.token === rdStreamToken && rdInteraction.current(meta)) {
            rdDrawQueue = []
            rdNeedKeyframe = true
            rdSend({ type: 'force_frame' })
          }
          finish()
          return
        }
        rdInteraction.decoded(meta)
        for (let i = 0; i < results.length; i++) {
          const bmp = results[i].value
          ctx.drawImage(bmp, tiles[i].x, tiles[i].y)
          if (typeof bmp.close === 'function') bmp.close()
        }
        markReady()
        finish()
      })
    return
  }

  rdDecodeBlobToBitmap(blob).then(bmp => {
    if (next.token !== rdStreamToken || !rdInteraction.current(meta)) {
      if (typeof bmp.close === 'function') bmp.close()
      finish()
      return
    }
    rdInteraction.decoded(meta)
    const w = bmp.width || bmp.naturalWidth
    const h = bmp.height || bmp.naturalHeight
    if (w && h && (canvas.width !== w || canvas.height !== h)) {
      canvas.width = w
      canvas.height = h
      rdLayoutCanvas()
    }
    ctx.drawImage(bmp, 0, 0)
    if (typeof bmp.close === 'function') bmp.close()
    markReady()
    finish()
  }).catch(() => {
    if (next.token === rdStreamToken && rdInteraction.current(meta)) rdInteraction.recover()
    finish()
  })
}

function rdStartStream(manual){
  if (manual) rdManualStopped = false
  if (!state.controller?.connected) {
    rdStopStream(false)
    rdSetStatus('', '未连接')
    rdShowOverlay('远程桌面未连接', '请先在首页填写目标设备的识别码与验证码建立连接，并确保目标设备已开启「桌面画面与键鼠操控」。', { hideHome: false, showRetry: false })
    rdSyncControlsUI()
    return
  }
  if (rdWS && (rdWS.readyState === WebSocket.OPEN || rdWS.readyState === WebSocket.CONNECTING)) return

  rdStreamToken++
  rdInteraction.reset()
  rdInteraction.correct(null)
  ui('rdTiming').textContent = '等待画面…'
  rdConnected = false
  rdPendingMeta = null
  rdPendingAudioMeta = null
  rdPendingBinKind = ''
  if (rdStreamCfg.audio_enabled) rdAudioUnlock()
  rdDrawQueue = []
  rdNeedKeyframe = true
  rdSetStatus('warn', '连接画面中...')
  rdShowOverlay('正在连接远程桌面…', '正在拉取目标屏幕布局与首帧画面，请稍候。', { hideHome: true, showRetry: false })

  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:'
  rdInteraction.connecting()
  const ws = new WebSocket(`${proto}//${location.host}/api/ctrl/desktop/ws?token=${encodeURIComponent(TOKEN)}`)
  ws.binaryType = 'blob'
  rdWS = ws
  rdSyncControlsUI()

  ws.onopen = () => {
    if (rdWS !== ws) return
    rdApplyConfig()
  }

  ws.onmessage = ev => {
    if (rdWS !== ws) return
    if (typeof ev.data === 'string') {
      let msg
      try { msg = JSON.parse(ev.data) } catch { return }
      rdInteraction.sample(msg)
      if (msg.type === 'screens') {
        rdPopulateDisplays(msg.displays)
      } else if (msg.type === 'frame_meta') {
        if (!rdInteraction.receive(msg)) {
          rdPendingMeta = null
          rdPendingBinKind = ''
          return
        }
        rdInteraction.render(ui('rdTiming'))
        rdPendingMeta = !msg.unchanged && msg.bytes > 0 ? msg : null
        rdPendingBinKind = rdPendingMeta ? 'frame' : ''
        const stats = ui('rdStats')
        if (stats) {
          const fpsTxt = msg.unchanged ? '静止' : `${(msg.fps || 0).toFixed(1)} FPS`
          const mbpsTxt = msg.bitrate_kbps ? ` · ${(msg.bitrate_kbps / 1000).toFixed(1)} Mbps` : ''
          const resTxt = msg.image_width && msg.image_height ? ` · ${msg.image_width}×${msg.image_height}` : ''
          stats.textContent = `${fpsTxt} · 截图 ${msg.rtt_ms ?? '--'} ms${mbpsTxt}${resTxt}`
        }
        if (msg.unchanged && rdConnected) {
          rdSetStatus('ok', rdControlMode ? '操控中' : '查看中')
        }
      } else if (msg.type === 'audio_meta') {
        rdHostMutedLive = !!msg.host_muted
        rdSyncAudioUI()
        if (!msg.silent && msg.bytes > 0) {
          rdPendingAudioMeta = msg
          rdPendingBinKind = 'audio'
        } else {
          rdPendingAudioMeta = null
          rdPendingBinKind = ''
        }
      } else if (msg.type === 'audio_state') {
        rdHostMutedLive = !!msg.host_muted
        rdSyncAudioUI()
      } else if (msg.type === 'audio_error') {
        toast(msg.message || '远程声音不可用', true)
      } else if (msg.type === 'error') {
        rdReleaseHeldInputs()
        rdStreamToken++
        rdInteraction.correct(null)
        rdDrawQueue = []
        rdNeedKeyframe = true
        rdConnected = false
        if (msg.code === 'paused') {
          rdSetStatus('warn', '对方已暂停')
          const isSelf = !!(state.agent?.desktop_paused && state.controller?.target?.device_id && state.controller.target.device_id === state.agent.device_id)
          const tip = isSelf
            ? '本机刚才触发了物理 Esc 暂停桌面操控（主连接仍保持）。点击下方「恢复本机桌面操控」即可立刻继续。'
            : '目标机用户按下了 Esc 暂停本次会话的桌面操控（主连接仍保持）。需在目标机点击「恢复桌面」或断开后重新连接。'
          rdShowOverlay('对方已暂停桌面操控', tip, { hideHome: true, showRetry: true, showResumeSelf: isSelf, retryLabel: '重试' })
        } else if (msg.code === 'denied') {
          rdSetStatus('err', '未授权桌面')
          const os = String(state.controller?.target?.os || state.controller?.sys_info?.os || '').toLowerCase()
          const fallbackMsg = (os === 'linux' || os === 'android')
            ? '请在手机端设置中开启「Root 模式」与「远程屏幕画面与触控」（且不能处于只读或目录限制模式），或申请单次提权。'
            : '请在目标设备的设置中开启「桌面画面与键鼠操控」，且不能处于只读或目录限制模式。'
          rdShowOverlay('目标设备未开启桌面操控', msg.message || fallbackMsg, { hideHome: true, showRetry: true, retryLabel: '已开启，重试' })
        } else if (msg.code === 'disconnected') {
          rdSetStatus('', '已断开')
          rdShowOverlay('远程连接已断开', msg.message || '请回到首页重新连接目标设备。', { hideHome: false, showRetry: false })
        } else {
          rdSetStatus('err', '画面异常')
          rdShowOverlay('画面获取失败', msg.message || '无法读取目标桌面画面。', { hideHome: true, showRetry: true, retryLabel: '重试' })
        }
        rdSyncControlsUI()
      }
    } else if (ev.data instanceof Blob) {
      const kind = rdPendingBinKind
      rdPendingBinKind = ''
      if (kind === 'audio') {
        const am = rdPendingAudioMeta
        rdPendingAudioMeta = null
        const token = rdStreamToken
        ev.data.arrayBuffer().then(ab => {
          if (token === rdStreamToken && rdWS === ws && rdStreamCfg.audio_enabled) rdAudioPlayPCM(ab, am?.sample_rate, am?.channels)
        }).catch(() => {})
        return
      }
      const meta = rdPendingMeta
      rdPendingMeta = null
      rdEnqueueFrame(ev.data, meta)
    }
  }

  ws.onerror = () => {
    if (rdWS !== ws) return
    rdSetStatus('err', '连接失败')
  }

  ws.onclose = () => {
    if (rdWS !== ws) return
    rdReleaseHeldInputs()
    rdAudioStop()
    rdStreamToken++
    rdInteraction.finish(ui('rdTiming'))
    rdInteraction.correct(null)
    rdWS = null
    rdConnected = false
    rdDrawQueue = []
    if (activeSubTab === 'desktop' && state.controller?.connected && !rdManualStopped) {
      rdSetStatus('', '已停止')
      rdShowOverlay('远程桌面流已停止', '点击下方按钮重新启动画面传输。', { hideHome: true, showRetry: true, retryLabel: '重新开始' })
    }
    rdSyncControlsUI()
  }
}

function rdStopStream(manual){
  if (manual) rdManualStopped = true
  rdReleaseHeldInputs()
  rdAudioStop()
  rdStreamToken++
  rdInteraction.finish(ui('rdTiming'))
  rdInteraction.correct(null)
  const ws = rdWS
  rdWS = null
  rdConnected = false
  rdPendingMeta = null
  rdPendingAudioMeta = null
  rdPendingBinKind = ''
  rdDrawQueue = []
  rdNeedKeyframe = false
  rdCanvasTool = 'control'
  rdResetCanvasTransform()
  if (ws) {
    try { ws.close() } catch {}
  }
  const stats = ui('rdStats')
  if (stats) stats.textContent = '-- FPS · -- ms'
  rdSetStatus('', state.controller?.connected ? '已暂停' : '未连接')
  if (manual && state.controller?.connected) {
    rdShowOverlay('已停止远程桌面画面', '已释放画面与键鼠传输，文件管理和终端连接不受影响。', { hideHome: true, showRetry: true, retryLabel: '重新开始' })
  }
  rdSyncControlsUI()
}

function rdToggleStream(){
  if (rdWS && (rdWS.readyState === WebSocket.OPEN || rdWS.readyState === WebSocket.CONNECTING)) {
    rdStopStream(true)
  } else {
    rdStartStream(true)
  }
}

function rdOnEnterView(){
  rdSyncControlsUI()
  if (!state.controller?.connected) {
    rdStartStream(false)
    return
  }
  if (!rdManualStopped) rdStartStream(false)
}

function rdOnLeaveView(){
  const menu = ui('rdKeysMenu')
  if (menu) menu.classList.add('hidden')
  const sm = ui('rdStreamMenu')
  if (sm) sm.classList.add('hidden')
  if (document.fullscreenElement === ui('rdStage')) {
    document.exitFullscreen?.().catch(() => {})
  }
  rdStopStream(false)
}

function rdSyncConnection(){
  const nowConn = !!state.controller?.connected
  const changed = nowConn !== rdWasCtrlConnected
  rdWasCtrlConnected = nowConn
  if (activeSubTab !== 'desktop') return
  if (!nowConn) {
    rdStopStream(false)
    rdSetStatus('', '未连接')
    rdShowOverlay('远程桌面未连接', '请先在首页填写目标设备的识别码与验证码建立连接，并确保目标设备已开启「桌面画面与键鼠操控」。', { hideHome: false, showRetry: false })
    rdSyncControlsUI()
  } else if (changed && !rdManualStopped) {
    rdStartStream(false)
  } else {
    rdSyncControlsUI()
  }
}

function rdToggleScale(){
  rdScaleMode = rdScaleMode === 'fit' ? 'actual' : 'fit'
  const vp = ui('rdViewport')
  const btn = ui('rdScaleBtn')
  if (vp) {
    vp.classList.toggle('fit', rdScaleMode === 'fit')
    vp.classList.toggle('actual', rdScaleMode === 'actual')
  }
  if (btn) btn.textContent = rdScaleMode === 'fit' ? '适应窗口' : '1:1 原尺寸'
  rdLayoutCanvas()
  rdResetCanvasTransform()
}

function rdToggleControl(){
  if (state.controller?.sys_info?.desktop_view_only || state.controller?.sys_info?.read_only) return
  rdControlMode = !rdControlMode
  if (!rdControlMode) rdReleaseHeldInputs()
  rdApplyConfig()
  if (rdConnected) rdSetStatus('ok', rdControlMode ? '操控中' : '查看中')
  rdSyncControlsUI()
}

function rdRetryStream(){
  rdManualStopped = false
  if (!state.controller?.connected) {
    rdStartStream(true)
    return
  }
  if (rdIsStreaming()) {
    rdSetStatus('warn', '重试中...')
    rdSend({ type: 'refresh_screens' })
    rdApplyConfig()
    return
  }
  rdStopStream(false)
  rdStartStream(true)
}

async function rdResumeLocalAndRetry(){
  try {
    render(await api('/api/agent/desktop/resume', { method: 'POST' }))
    toast('已恢复本机桌面操控')
    rdRetryStream()
  } catch (e) {
    toast(e.message, true)
  }
}

function rdRefresh(){
  if (!rdIsStreaming()) {
    rdStartStream(true)
    return
  }
  rdSend({ type: 'refresh_screens' })
  rdSend({ type: 'force_frame' })
}

function rdToggleKeysMenu(e){
  e.stopPropagation()
  const menu = ui('rdKeysMenu')
  if (menu) menu.classList.toggle('hidden')
}

function rdSendShortcut(combo){
  const menu = ui('rdKeysMenu')
  if (menu) menu.classList.add('hidden')
  const sm = ui('rdStreamMenu')
  if (sm) sm.classList.add('hidden')
  if (!rdControlMode) {
    toast('当前为「仅查看」模式，请先切换为「控制中」', true)
    return
  }
  if (!rdIsStreaming()) return
  rdSend({ type: 'key', op: 'press', key: combo })
  rdFocusInput()
}

function rdToggleFullscreen(){
  const stage = ui('rdStage')
  if (!stage) return
  if (document.fullscreenElement === stage) {
    document.exitFullscreen?.().catch(() => {})
  } else {
    stage.requestFullscreen?.().catch(() => {})
  }
}

function rdFocusInput(){
  const ime = ui('rdIme')
  const canvas = ui('rdCanvas')
  if (ime) {
    try { ime.focus({ preventScroll: true }) } catch { ime.focus() }
  }
  if (canvas) canvas.classList.add('focused')
}

function rdPointerCoords(e){
  const canvas = ui('rdCanvas')
  if (!canvas || canvas.width <= 0 || canvas.height <= 0) return null
  const rect = canvas.getBoundingClientRect()
  if (rect.width <= 0 || rect.height <= 0) return null
  const rx = (e.clientX - rect.left) / rect.width
  const ry = (e.clientY - rect.top) / rect.height
  const x = Math.max(0, Math.min(canvas.width - 1, Math.round(rx * (canvas.width - 1))))
  const y = Math.max(0, Math.min(canvas.height - 1, Math.round(ry * (canvas.height - 1))))
  return { x, y, ref_w: canvas.width, ref_h: canvas.height }
}

function rdMouseButtonName(btn){
  if (btn === 0) return 'left'
  if (btn === 1) return 'middle'
  if (btn === 2) return 'right'
  return ''
}

;(function initRemoteDesktopControls(){
  const canvas = ui('rdCanvas')
  const ime = ui('rdIme')
  if (!canvas || !ime) return

  canvas.addEventListener('contextmenu', e => e.preventDefault())
  canvas.addEventListener('focus', () => rdFocusInput())
  const vpEl = ui('rdViewport')
  if (vpEl && typeof ResizeObserver === 'function') {
    new ResizeObserver(() => rdLayoutCanvas()).observe(vpEl)
  }
  window.addEventListener('resize', () => rdLayoutCanvas())
  document.addEventListener('fullscreenchange', () => setTimeout(rdLayoutCanvas, 40))

  // Draggable & scalable Android quick-control rail
  const railHost = ui('rdStageBody') || vpEl
  const rail = ui('rdAndroidRail')
  const handle = ui('rdRailHandle')
  const resizeGrip = ui('rdRailResize')
  if (rail && railHost) {
    let dragMode = ''
    let startX = 0, startY = 0, origLeft = 0, origTop = 0, origScale = 1, origH = 280

    const startDrag = (e, mode) => {
      if (e.button !== 0) return
      e.preventDefault()
      e.stopPropagation()
      dragMode = mode
      startX = e.clientX
      startY = e.clientY
      const rr = rail.getBoundingClientRect()
      const vr = railHost.getBoundingClientRect()
      origLeft = rr.left - vr.left
      origTop = rr.top - vr.top
      origScale = Number(rdRailState.scale) || 1
      origH = Math.max(80, rr.height)
      rail.classList.toggle('dragging', mode === 'move')
      rail.classList.toggle('resizing', mode === 'resize')
    }

    if (handle) {
      handle.addEventListener('pointerdown', e => {
        if (e.target.closest('button')) return
        startDrag(e, 'move')
      })
      handle.addEventListener('dblclick', e => {
        e.stopPropagation()
        rdResetRail()
      })
    }
    rail.addEventListener('pointerdown', e => {
      if (e.target.closest('button') || e.target.closest('.rd-rail-resize') || e.target.closest('.rd-rail-handle')) return
      startDrag(e, 'move')
    })
    if (resizeGrip) {
      resizeGrip.addEventListener('pointerdown', e => startDrag(e, 'resize'))
    }
    rail.addEventListener('wheel', e => {
      if (!e.ctrlKey && !e.target.closest('.rd-rail-handle')) return
      e.preventDefault()
      e.stopPropagation()
      const delta = e.deltaY < 0 ? 0.08 : -0.08
      rdRailState.scale = Math.max(0.65, Math.min(1.5, (Number(rdRailState.scale) || 1) + delta))
      rdApplyRailLayout()
      rdSaveRailState()
    }, { passive: false })

    window.addEventListener('pointermove', e => {
      if (!dragMode) return
      if (dragMode === 'move') {
        rdRailState.x = origLeft + (e.clientX - startX)
        rdRailState.y = origTop + (e.clientY - startY)
        rdApplyRailLayout()
      } else if (dragMode === 'resize') {
        const dx = e.clientX - startX
        const dy = e.clientY - startY
        const delta = (dy / origH) * 0.85 + (dx / 140) * 0.45
        rdRailState.scale = Math.max(0.65, Math.min(1.5, origScale + delta))
        if (rdRailState.x === null || rdRailState.y === null) {
          rdRailState.x = origLeft
          rdRailState.y = origTop
        }
        rdApplyRailLayout()
      }
    })

    const endDrag = () => {
      if (!dragMode) return
      dragMode = ''
      rail.classList.remove('dragging', 'resizing')
      rdSaveRailState()
    }
    window.addEventListener('pointerup', endDrag)
    window.addEventListener('pointercancel', endDrag)
  }

  // Pan & Zoom remote screen canvas (via Pan tool or Ctrl+Wheel)
  if (vpEl) {
    let panDrag = null
    vpEl.addEventListener('pointerdown', e => {
      if (rdCanvasTool !== 'pan' || e.button !== 0 || !rdConnected) return
      if (e.target.closest('#rdAndroidRail,.rd-overlay')) return
      e.preventDefault()
      panDrag = { sx: e.clientX, sy: e.clientY, ox: rdCanvasPanX, oy: rdCanvasPanY }
      vpEl.classList.add('panning')
    })
    window.addEventListener('pointermove', e => {
      if (!panDrag) return
      rdCanvasPanX = panDrag.ox + (e.clientX - panDrag.sx)
      rdCanvasPanY = panDrag.oy + (e.clientY - panDrag.sy)
      rdApplyCanvasTransform()
    })
    const endPan = () => {
      if (!panDrag) return
      panDrag = null
      vpEl.classList.remove('panning')
    }
    window.addEventListener('pointerup', endPan)
    window.addEventListener('pointercancel', endPan)
    vpEl.addEventListener('dblclick', e => {
      if (rdCanvasTool !== 'pan' || e.target.closest('#rdAndroidRail,.rd-overlay')) return
      rdResetCanvasTransform()
    })
    vpEl.addEventListener('wheel', e => {
      if (!rdConnected || e.target.closest('#rdAndroidRail,.rd-overlay')) return
      if (rdCanvasTool !== 'pan' && !e.ctrlKey) return
      e.preventDefault()
      e.stopPropagation()
      rdStepCanvasZoom(e.deltaY < 0 ? 0.12 : -0.12)
    }, { passive: false, capture: true })
  }

  canvas.addEventListener('pointerdown', e => {
    if (rdCanvasTool === 'pan') return
    e.preventDefault()
    rdFocusInput()
    if (!rdControlMode || !rdIsStreaming() || !rdConnected) return
    const button = rdMouseButtonName(e.button)
    if (!button) return
    const pos = rdPointerCoords(e)
    if (!pos) return
    rdActivePointerId = e.pointerId
    try { canvas.setPointerCapture(e.pointerId) } catch {}
    rdHeldButtons.add(button)
    rdLastMoveX = pos.x
    rdLastMoveY = pos.y
    rdSend({ type: 'mouse', op: 'down', button, ...pos })
  })

  canvas.addEventListener('pointermove', e => {
    if (rdCanvasTool === 'pan') return
    if (!rdControlMode || !rdIsStreaming() || !rdConnected) return
    const pos = rdPointerCoords(e)
    if (!pos) return
    if (pos.x === rdLastMoveX && pos.y === rdLastMoveY) {
      rdInteraction.cancelMove()
      return
    }
    const minGap = e.buttons ? 20 : 35
    rdInteraction.move(() => {
      rdLastMoveAt = performance.now()
      rdLastMoveX = pos.x
      rdLastMoveY = pos.y
      rdSend({ type: 'mouse', op: 'move', ...pos })
    }, minGap - (performance.now() - rdLastMoveAt))
  })

  canvas.addEventListener('pointerup', e => {
    if (rdActivePointerId !== null && e.pointerId === rdActivePointerId) {
      try { canvas.releasePointerCapture(e.pointerId) } catch {}
      rdActivePointerId = null
    }
    const button = rdMouseButtonName(e.button)
    if (!button || !rdHeldButtons.has(button)) return
    rdHeldButtons.delete(button)
    if (!rdControlMode || !rdIsStreaming() || !rdConnected) return
    const pos = rdPointerCoords(e)
    if (pos) rdSend({ type: 'mouse', op: 'up', button, ...pos })
    else rdSend({ type: 'mouse', op: 'up', button })
  })

  canvas.addEventListener('pointercancel', e => {
    if (rdActivePointerId !== null && e.pointerId === rdActivePointerId) {
      try { canvas.releasePointerCapture(e.pointerId) } catch {}
      rdActivePointerId = null
    }
    for (const button of [...rdHeldButtons]) {
      rdHeldButtons.delete(button)
      if (rdControlMode && rdIsStreaming() && rdConnected) {
        rdSend({ type: 'mouse', op: 'up', button })
      }
    }
  })

  canvas.addEventListener('wheel', e => {
    if (!rdControlMode || !rdIsStreaming() || !rdConnected) return
    e.preventDefault()
    const pos = rdPointerCoords(e)
    if (!pos) return
    const toNotch = v => v === 0 ? 0 : Math.sign(v) * Math.max(1, Math.min(6, Math.round(Math.abs(v) / 100)))
    const dy = -toNotch(e.deltaY)
    const dx = toNotch(e.deltaX)
    if (!dx && !dy) return
    rdSend({ type: 'mouse', op: 'scroll', dx, dy, ...pos })
  }, { passive: false })

  ime.addEventListener('focus', () => canvas.classList.add('focused'))
  ime.addEventListener('blur', () => {
    canvas.classList.remove('focused')
    rdReleaseHeldInputs()
  })

  ime.addEventListener('keydown', e => {
    if (!rdControlMode || !rdIsStreaming() || !rdConnected) return
    if (e.isComposing || e.key === 'Process' || e.keyCode === 229) return
    const key = rdMapKey(e)
    if (!key) return
    e.preventDefault()
    e.stopPropagation()
    rdHeldKeys.add(key)
    rdSend({ type: 'key', op: 'down', key })
  })

  ime.addEventListener('keyup', e => {
    if (!rdControlMode || !rdIsStreaming() || !rdConnected) return
    if (e.isComposing || e.key === 'Process' || e.keyCode === 229) return
    const key = rdMapKey(e)
    if (!key) return
    e.preventDefault()
    e.stopPropagation()
    rdHeldKeys.delete(key)
    rdSend({ type: 'key', op: 'up', key })
  })

  ime.addEventListener('compositionend', e => {
    ime.value = ''
    if (!rdControlMode || !rdIsStreaming() || !rdConnected) return
    if (e.data) rdSend({ type: 'key', op: 'type', text: e.data })
  })

  ime.addEventListener('input', e => {
    if (e.isComposing) return
    const txt = ime.value
    ime.value = ''
    // Forward direct non-composing text committed by CJK IMEs (e.g. full-width punctuation "，。？！").
    if (txt && rdControlMode && rdIsStreaming() && rdConnected) {
      rdSend({ type: 'key', op: 'type', text: txt })
    }
  })

  document.addEventListener('click', e => {
    const wrap = ui('rdKeysBtn')?.parentElement
    const menu = ui('rdKeysMenu')
    if (menu && wrap && !wrap.contains(e.target)) menu.classList.add('hidden')
    const sWrap = ui('rdStreamBtn')?.parentElement
    const sMenu = ui('rdStreamMenu')
    if (sMenu && sWrap && !sWrap.contains(e.target)) sMenu.classList.add('hidden')
  })

  rdSyncStreamMenuUI()

  document.addEventListener('fullscreenchange', () => {
    const fsBtn = ui('rdFsBtn')
    const inFs = document.fullscreenElement === ui('rdStage')
    if (fsBtn) fsBtn.innerHTML = glyph('fullscreen') + `<span>${inFs ? '退出全屏' : '全屏'}</span>`
    closeThemedSelect(false)
  })

  const releaseOnBlur = () => {
    rdReleaseHeldInputs()
    rdSend({type:'input_reset'})
  }
  window.addEventListener('blur', releaseOnBlur)
  document.addEventListener('visibilitychange', () => { if (document.hidden) releaseOnBlur() })
})()

// ---- Device Whitelist, One-Time Bind Invites & Session Elevation ----
let wlModalCtx = { mode: 'bind', keyId: '' }
let lastBindInvite = ''
let quickTrustTimer = null
let quickTrustLeft = 0
let lastCtrlPermEventSeq = -1

function getCtrlMissingPerms(si, targetOS){
  const os = String(targetOS || si?.os || '').toLowerCase()
  const canDesktopTarget = !os || os === 'windows' || os === 'linux' || os === 'android'
  const needWrite = !!si?.read_only || !!si?.permissions?.file_read_only || si?.permissions?.allow_files===false
  const needDesktop = canDesktopTarget && (!si?.allow_desktop || !!si?.desktop_view_only)
  const needExec = !!si?.files_only || !!si?.read_only
  return { needWrite, needDesktop, needExec, any: needWrite || needDesktop || needExec }
}

function fmtPermBadges(p){
  if (!p) return ''
  const tags = []
  if (p.full_trust) tags.push('<span class="badge badge-err" style="font-weight:700">完全信赖</span>')
 if (p.require_confirm) tags.push('<span class="badge badge-warn">连接需确认</span>')
  else tags.push('<span class="badge badge-ok">申请免确认</span>')
  if (p.read_only) tags.push('<span class="badge badge-warn">只读</span>')
  else if (p.allow_files) tags.push('<span class="badge badge-info">文件读写</span>')
  if (p.allow_desktop) tags.push(p.desktop_view_only || p.read_only ? '<span class="badge badge-muted">桌面仅查看</span>' : '<span class="badge badge-ok">桌面操控</span>')
  if (p.allow_exec && !p.read_only && !p.root_dir) tags.push('<span class="badge badge-err">命令执行</span>')
  if (p.root_dir) tags.push(`<span class="badge badge-muted" title="${esc(p.root_dir)}">目录限制</span>`)
  return tags.join(' ') || '<span class="badge badge-muted">无权限</span>'
}

function renderWhitelistUI(){
  const a = state.agent || {}
  const c = state.controller || {}

  // Host home action buttons
  ui('btnTrustCurrent')?.classList.toggle('hidden', !a.paired_can_trust)
  ui('btnWlTrustCurrDev')?.classList.toggle('hidden', !a.paired_can_trust)
  if (!a.paired_can_trust && ui('quickTrustModal') && !ui('quickTrustModal').classList.contains('hidden')) {
    closeQuickTrustModal()
  }
  ui('btnRevokeElev')?.classList.toggle('hidden', !(a.paired && a.session_elevated))
  ui('btnWlClearBind')?.classList.toggle('hidden', !(a.active_bind_count > 0))

  // Host elevation approval banner
  const eb = ui('elevateBanner')
  if (eb) {
    if (a.pending_elevation) {
      const pe = a.pending_elevation
      const req = pe.requested || {}
      const parts = []
      if (!req.read_only && !req.file_read_only && req.allow_files) parts.push('文件读写')
      if (req.allow_desktop) parts.push(req.desktop_view_only ? '查看桌面' : '远程桌面操控')
      if (req.allow_exec) parts.push('执行系统命令（解除设备目录限制）')
      const reason = pe.reason ? ` · 说明：${pe.reason}` : ''
      ui('elevateText').textContent = `${pe.client_name} 申请提权：[${parts.join(' + ') || '扩展权限'}]${reason} (${pe.requested_at})`
      eb.classList.remove('hidden')
    } else {
      eb.classList.add('hidden')
    }
  }

  // Host whitelist list on Devices page
  const rows = ui('whitelistRows')
  if (rows) {
    const peers = a.trusted_peers || []
    if (!peers.length) {
      rows.innerHTML = '<div class="vacant" style="padding:18px 8px">暂无白名单设备。生成一次性绑定码，或在设备连接后一键加入白名单。</div>'
    } else {
      rows.innerHTML = peers.map(p => {
        const active = a.paired && a.paired_key_id === p.key_id
        return `<div class="recent" style="grid-template-columns:auto 1fr auto auto">
          <div class="device-icon">${glyph('shield')}</div>
          <div>
            <b>${esc(p.name || p.key_id)} ${active ? '<span class="badge badge-ok" style="margin-left:4px">当前在线</span>' : ''}</b>
            <small>设备指纹 ${esc(p.key_id)}${p.last_seen_at ? ' · 最近连接 ' + esc(p.last_seen_at) : ''}</small>
            <div style="display:flex;gap:5px;flex-wrap:wrap;margin-top:4px">${fmtPermBadges(p.permissions)}</div>
          </div>
          <button class="btn btn-sm" onclick="openWhitelistModal('edit',${jq(p.key_id)})">改权限</button>
          <button class="btn btn-sm btn-danger" onclick="removeWhitelistPeer(${jq(p.key_id)},${jq(p.name || p.key_id)})">移除</button>
        </div>`
      }).join('')
    }
  }

  // Controller live permission change / elevation revocation notification
  const curPermSeq = Number(c.perm_event_seq || 0)
  if (lastCtrlPermEventSeq < 0) {
    lastCtrlPermEventSeq = curPermSeq
  } else if (c.connected && curPermSeq > lastCtrlPermEventSeq) {
    lastCtrlPermEventSeq = curPermSeq
    if (c.perm_event_msg) {
      toast(c.perm_event_msg, c.perm_event_knd === 'warn')
    }
  }

  // Controller one-time elevation button (only show when at least one elevatable permission is missing)
  const elBtn = ui('btnCtrlElevate')
  if (elBtn) {
    const miss = getCtrlMissingPerms(c.sys_info || {}, c.target?.os)
    elBtn.classList.toggle('hidden', !(c.connected && miss.any))
  }
}

function syncWlPermToggles(){
 const full=ui("wlFullTrust").checked
 const fields=['AllowFiles', 'ReadOnly', 'RootDir', 'AllowExec', 'AllowDesktop', 'DesktopViewOnly']
 for(const field of fields) ui("wl"+field).disabled=full
 if(full)return
  const ro = ui('wlReadOnly')?.checked
  const ad = ui('wlAllowDesktop')?.checked
  const root = (ui('wlRootDir')?.value || '').trim()
  const dvo = ui('wlDesktopViewOnly')
  const ae = ui('wlAllowExec')
  if (dvo) {
    dvo.disabled = !ad || ro
    if (ro && ad) dvo.checked = true
    if (!ad) dvo.checked = false
  }
  if (ae) {
    ae.disabled = ro || !!root
    if (ae.disabled) ae.checked = false
  }
}

function openQuickTrustModal(){
  const a = state.agent || {}
  if (!a.paired_can_trust) {
    toast('当前没有可加入白名单的已连接设备', true)
    return
  }
  const peerLabel = (a.paired || '').replace(/\s*\([^)]*\)\s*$/, '') || '可信设备'
  const kid = a.paired_key_id || '-'
  ui('qtPeerMeta').textContent = `当前连接：${a.paired || peerLabel} · 设备指纹 ${kid}`
  ui('qtName').value = peerLabel
  if (quickTrustTimer) { clearInterval(quickTrustTimer); quickTrustTimer = null }
  quickTrustLeft = 5
  const btn = ui('btnQuickTrustSubmit')
  btn.disabled = true
  btn.textContent = `确认信任并赋予默认权限 (${quickTrustLeft}s)`
  ui('quickTrustModal').classList.remove('hidden')
  quickTrustTimer = setInterval(() => {
    quickTrustLeft -= 1
    if (quickTrustLeft <= 0) {
      clearInterval(quickTrustTimer)
      quickTrustTimer = null
      btn.disabled = false
      btn.textContent = '确认信任并赋予默认权限'
    } else {
      btn.textContent = `确认信任并赋予默认权限 (${quickTrustLeft}s)`
    }
  }, 1000)
}

function closeQuickTrustModal(){
  if (quickTrustTimer) { clearInterval(quickTrustTimer); quickTrustTimer = null }
  quickTrustLeft = 0
  ui('quickTrustModal')?.classList.add('hidden')
}

async function submitQuickTrust(){
  if (quickTrustLeft > 0) return
  const btn = ui('btnQuickTrustSubmit')
  const name = (ui('qtName')?.value || '').trim()
  btn.disabled = true
  btn.textContent = '正在加入白名单...'
  try {
    const res = await api('/api/agent/whitelist/trust-current', { method: 'POST', json: { name, use_default: true } })
    closeQuickTrustModal()
    if (res.state) render(res.state)
    toast('已将当前设备加入白名单并赋予默认权限，下次连接仍需本机确认')
  } catch (e) {
    btn.disabled = false
    btn.textContent = '确认信任并赋予默认权限'
    toast(e.message, true)
  }
}

function openWhitelistModal(mode, keyId){
  wlModalCtx = { mode, keyId: keyId || '' }
  const a = state.agent || {}
  const title = ui('wlModalTitle'), sub = ui('wlModalSubmit')
  let name='',perms={allow_files:true,read_only:true,allow_exec:false,allow_desktop:false,require_confirm:true,root_dir:''}
  if (mode === 'bind') {
    title.textContent = '生成一次性绑定码 · 预设权限'
    sub.textContent = '生成绑定码'
  } else if (mode === 'trust_current') {
    title.textContent = '将当前设备加入白名单'
    sub.textContent = '加入白名单'
    name = (a.paired || '').replace(/\s*\([^)]*\)\s*$/, '')
  } else if (mode === 'edit') {
    title.textContent = '修改白名单设备权限'
    sub.textContent = '保存权限'
    const found = (a.trusted_peers || []).find(p => p.key_id === keyId)
    if (found) {
      name = found.name || ''
      perms = Object.assign(perms, {require_confirm:false}, found.permissions || {})
    }
  }
  ui('wlName').value = name
  if(perms.full_trust)perms={full_trust:true,allow_files:true,read_only:true,require_confirm:!!perms.require_confirm}

 ui('wlFullTrust').checked=!!perms.full_trust
  ui('wlSkipConfirm').checked = !perms.require_confirm
  ui('wlAllowFiles').checked = !!perms.allow_files
  ui('wlReadOnly').checked = !!perms.read_only
  ui('wlAllowDesktop').checked = !!perms.allow_desktop
  ui('wlDesktopViewOnly').checked = !!perms.desktop_view_only
  ui('wlAllowExec').checked = !!perms.allow_exec
  ui('wlRootDir').value = perms.root_dir || ''
  syncWlPermToggles()
  ui('wlPermModal').classList.remove('hidden')
}

function closeWhitelistModal(){
  ui('wlPermModal')?.classList.add('hidden')
}

async function submitWhitelistModal(){
  const name = (ui('wlName').value || '').trim()
  const permissions = {
    full_trust: !!ui('wlFullTrust').checked,
  require_confirm: !ui('wlSkipConfirm').checked,
    allow_files: !!ui('wlAllowFiles').checked,
    read_only: !!ui('wlReadOnly').checked,
    allow_desktop: !!ui('wlAllowDesktop').checked,
    desktop_view_only: !!ui('wlDesktopViewOnly').checked,
    allow_exec: !!ui('wlAllowExec').checked,
    root_dir: (ui('wlRootDir').value || '').trim()
  }
 if(permissions.full_trust && !await appConfirm({title:'确认完全信赖此设备？',message:'此设备将能访问全部可用目录、执行系统命令并操控支持的桌面，即使主机开启只读或设置了目录限制。',okText:'完全信赖'}))return
  try {
    if (wlModalCtx.mode === 'bind') {
      const offer = await api('/api/agent/whitelist/bind-offer', { method: 'POST', json: { name, permissions } })
      lastBindInvite = offer.invite || ''
      ui('bindOfferCode').textContent = lastBindInvite
      ui('bindOfferMeta').textContent = `有效期至 ${new Date(offer.expires_at).toLocaleTimeString()} · 在手机或另一台电脑点击「粘贴绑定码」即可完成免密绑定`
      ui('bindOfferBox').classList.remove('hidden')
      closeWhitelistModal()
      goView('devices')
      copyText(lastBindInvite, '已生成并复制一次性绑定码（5 分钟有效）')
    } else if (wlModalCtx.mode === 'trust_current') {
      const res = await api('/api/agent/whitelist/trust-current', { method: 'POST', json: { name, permissions } })
      closeWhitelistModal()
      if (res.state) render(res.state)
      toast('已将当前设备加入白名单，下次可免密直连')
    } else if (wlModalCtx.mode === 'edit') {
      const res = await api('/api/agent/whitelist', { method: 'POST', json: { key_id: wlModalCtx.keyId, name, permissions } })
      closeWhitelistModal()
      if (res.state) render(res.state)
      toast('白名单权限已更新')
    }
  } catch (e) {
    toast(e.message, true)
  }
}

function copyBindOffer(){
  if (lastBindInvite) copyText(lastBindInvite, '已复制一次性绑定码')
}

async function clearBindOffers(){
  try {
    render(await api('/api/agent/whitelist/bind-clear', { method: 'POST' }))
    ui('bindOfferBox')?.classList.add('hidden')
    lastBindInvite = ''
    toast('已作废所有未使用绑定码')
  } catch (e) { toast(e.message, true) }
}

async function removeWhitelistPeer(keyId, name){
  if (!await appConfirm({ title: '移除白名单设备', message: `移除「${name}」后，该设备将无法免密直连（若正在连接将立刻断开）。`, okText: '移除' })) return
  try {
    render(await api('/api/agent/whitelist/remove', { method: 'POST', json: { key_id: keyId } }))
    toast('已从白名单移除 ' + name)
  } catch (e) { toast(e.message, true) }
}

async function sendElevationResp(allow){
  try {
    render(await api('/api/agent/elevation/respond', { method: 'POST', json: { allow } }))
    toast(allow ? '已批准本次会话临时提权' : '已拒绝本次提权申请')
  } catch (e) { toast(e.message, true) }
}

async function revokeHostElevation(){
  try {
    render(await api('/api/agent/elevation/revoke', { method: 'POST' }))
    toast('已收回本次会话临时提权')
  } catch (e) { toast(e.message, true) }
}

async function removeSavedTrustedHost(deviceId, server, name){
  if (!deviceId) return
  if (!await appConfirm({ title: '移除免密直连记录', message: `从本机移除「${name || deviceId}」的免密直连记录？（不会修改对方白名单）`, okText: '移除' })) return
  try {
    render(await api('/api/ctrl/trusted-hosts/remove', { method: 'POST', json: { device_id: deviceId, server: server || '' } }))
    toast('已移除 ' + (name || deviceId))
  } catch (e) { toast(e.message, true) }
}

async function pasteBindInvite(){
  let txt = ''
  try { txt = await navigator.clipboard.readText() } catch {}
  if (!txt || !txt.includes('AR-TRUST:')) {
    txt = window.prompt('请粘贴目标电脑生成的一次性绑定码（AR-TRUST:...）：', txt || '') || ''
  }
  if (!txt.trim()) return
  try {
    const res = await api('/api/ctrl/connect-bind', { method: 'POST', json: { invite: txt.trim() } })
    toast('绑定成功并已免密直连 ' + (res.target?.hostname || res.target?.device_id || ''))
    if (res.sys_info?.allow_desktop) goView('desktop')
    else goView('files')
  } catch (e) { toast(e.message, true) }
}

function openCtrlElevateModal(){
  const c = state.controller || {}
  const si = c.sys_info || {}
  const miss = getCtrlMissingPerms(si, c.target?.os)
  if (!miss.any) {
    toast('当前会话已拥有全部可用权限')
    return
  }
  ui('elRowUnlockWrite').classList.toggle('hidden', !miss.needWrite)
  ui('elRowDesktopCtrl').classList.toggle('hidden', !miss.needDesktop)
  ui('elRowAllowExec').classList.toggle('hidden', !miss.needExec)
  ui('elUnlockWrite').checked = miss.needWrite
  ui('elDesktopCtrl').checked = miss.needDesktop
  ui('elAllowExec').checked = miss.needExec && !miss.needWrite && !miss.needDesktop
  ui('elReason').value = ''
  ui('ctrlElevModal').classList.remove('hidden')
}

function closeCtrlElevateModal(){
  ui('ctrlElevModal')?.classList.add('hidden')
}

async function submitCtrlElevation(){
  const btn = ui('btnSubmitElev')
  const c = state.controller || {}
  const si = c.sys_info || {}
  const miss = getCtrlMissingPerms(si, c.target?.os)
  const reqWrite = miss.needWrite && !!ui('elUnlockWrite').checked
  const reqDesktop = miss.needDesktop && !!ui('elDesktopCtrl').checked
  const reqExec = miss.needExec && !!ui('elAllowExec').checked
  if (!reqWrite && !reqDesktop && !reqExec) {
    toast('请至少勾选一项要申请的权限', true)
    return
  }
  const permissions={allow_files:reqWrite,read_only:!reqWrite,allow_desktop:reqDesktop,allow_exec:reqExec}
 const reason = (ui('elReason').value || '').trim()
  btn.disabled = true
  btn.textContent = '等待对方确认...'
  try {
    const res = await api('/api/ctrl/elevate', { method: 'POST', json: { permissions, reason } })
    closeCtrlElevateModal()
    if (res.state) render(res.state)
    toast(res.message || (res.approved ? '已获批本次会话提权' : '对方拒绝了提权'), !res.approved)
  } catch (e) {
    toast(e.message, true)
  } finally {
    btn.disabled = false
    btn.textContent = '发送提权申请'
  }
}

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
function useRecent(i){
 const r=state.recent[i]
 if(!r||state.controller?.connected)return
 ui('ctrlServer').value=state.settings.server
 for(let k=0;k<3;k++)ui('idSeg'+k).value=r.id.slice(3*k,3*k+3)
 clearPairCode()
 ui('codeSeg0').focus()
}
function drawRecent(){
 const c=state.controller||{}
 const list=(state.recent||[]).map((r,i)=>{
  const online=c.connected&&r.relay===state.ctrl_scope&&r.id===String(c.target?.device_id).replace(/\D/g,'')
  const os=online?c.target?.os:''
  const mobile=os==='android'
  return `<div class="recent"><div class="device-icon">${glyph(mobile?'phone':'devices')}</div><div><b>${esc(r.name||r.id)}</b><small>${os?esc(os)+' · ':''}${esc(r.id.replace(/(...)(...)(...)/,'$1 $2 $3'))}</small></div>
    <span class="inline"><span class="dot ${online?'ok':''}"></span>${online?'已连接':'未连接'}</span>
    <button class="btn btn-sm" onclick="${online?"goView('files')":'useRecent('+i+')'}" ${(c.connected&&!online)||(!online&&r.relay!==state.relay_scope)?'disabled':''}>${online?'浏览文件':'填入'}</button></div>`
 }).join('')
 ui('forget').hidden=!list
 ui('recents').innerHTML=list||'<div class="vacant">连接成功后，设备名和识别码会保存在本机。验证码不会保存。</div>'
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
 if(!remoteSelectMode){
  selectedRemoteSet.clear()
  remoteChoice=null
 }
 syncRemoteSelectionUI()
}
function clearRemoteSelection(){
 remoteSelectMode=false
 selectedRemoteSet.clear()
 remoteChoice=null
 const pane=ui('remotePane')
 if(pane)pane.classList.remove('select-mode')
 const cancel=ui('cancelSelect')
 if(cancel)cancel.classList.add('hidden')
 syncDownloadButton()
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
  if(event.key==='Escape') { hideFileCtxMenu(); if (remoteSelectMode) setSelectMode(false) }
  if (event.ctrlKey && event.key.toLowerCase()==='l' && state.controller?.connected){
    event.preventDefault()
    editPath(true)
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
  } else {
    selectedRemoteSet.delete(entry)
    const picked = getSelectedRemotes()
    remoteChoice = picked[picked.length - 1] || null
  }
  syncRemoteSelectionUI()
}
function selectRemote(i, event){
  const entry = lastDirEntries[i]
  if (!entry) return
  if (remoteSelectMode) {
    toggleRemoteCheck(i, !selectedRemoteSet.has(entry))
    return
  }
  if (entry.is_dir) return loadDir(entry.path)
  remoteChoice = entry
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
    tbody.innerHTML = entries.map(({e,i})=>{
      const dl = e.is_dir
        ? `<button class="plain download-entry" title="下载文件夹" onclick="promptDownloadFolder(lastDirEntries[${i}].path)">${glyph('download')}</button>`
        : `<button class="plain download-entry" title="下载到本机" onclick="downloadFile(lastDirEntries[${i}].path, Number(lastDirEntries[${i}].size||0))">${glyph('download')}</button>`
      const edit = e.is_dir ? '' : `<button class="plain edit-entry" title="查看或编辑" onclick="editFile(lastDirEntries[${i}].path)">${glyph('pencil')}</button>`
      return `<tr data-entry="${i}" class="${selectedRemoteSet.has(e)?'picked':''}" oncontextmenu="openFileCtxMenu(event,${i})">
        ${fileCell(e,i,true)}
        <td class="file-actions">${dl}${edit}<button class="plain more-entry" title="更多操作" onclick="openFileCtxMenu(event,${i})">${glyph('more')}</button></td>
      </tr>`
    }).join('')
  }
  syncRemoteSelectionUI()
}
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
const rdPresets = {
  smooth:   { max_width: 960,  quality: 55, fps: 20 },
  balanced: { max_width: 1280, quality: 70, fps: 24 },
  hd:       { max_width: 1920, quality: 82, fps: 30 }
}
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

function rdSend(obj){
  if (!rdIsStreaming()) return false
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
    modeBtn.textContent = rdControlMode ? '控制中' : '仅查看'
    modeBtn.classList.toggle('rd-mode-ctrl', rdControlMode)
    modeBtn.classList.toggle('rd-mode-view', !rdControlMode)
  }
  if (canvas) {
    canvas.classList.toggle('controlling', rdControlMode)
    canvas.classList.toggle('view-only', !rdControlMode)
  }
  const hint = ui('rdHintFoot')
  if (hint) hint.classList.toggle('hidden', !rdConnected || !rdControlMode)
}

function rdReleaseHeldInputs(){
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

function rdApplyConfig(){
  const preset = rdPresets[ui('rdQuality')?.value] || rdPresets.balanced
  const disp = parseInt(ui('rdDisplay')?.value ?? '0', 10)
  rdSend({
    type: 'config',
    display_id: Number.isNaN(disp) ? 0 : disp,
    max_width: preset.max_width,
    quality: preset.quality,
    fps: preset.fps,
    draw_cursor: true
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
        if (failed || next.token !== rdStreamToken) {
          for (const r of results) {
            if (r.status === 'fulfilled' && r.value && typeof r.value.close === 'function') r.value.close()
          }
          if (failed && next.token === rdStreamToken) {
            rdDrawQueue = []
            rdNeedKeyframe = true
            rdSend({ type: 'force_frame' })
          }
          finish()
          return
        }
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
    if (next.token !== rdStreamToken) {
      if (typeof bmp.close === 'function') bmp.close()
      finish()
      return
    }
    const w = bmp.width || bmp.naturalWidth
    const h = bmp.height || bmp.naturalHeight
    if (w && h && (canvas.width !== w || canvas.height !== h)) {
      canvas.width = w
      canvas.height = h
    }
    ctx.drawImage(bmp, 0, 0)
    if (typeof bmp.close === 'function') bmp.close()
    markReady()
    finish()
  }).catch(() => finish())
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
  rdConnected = false
  rdPendingMeta = null
  rdDrawQueue = []
  rdNeedKeyframe = true
  rdSetStatus('warn', '连接画面中...')
  rdShowOverlay('正在连接远程桌面…', '正在拉取目标屏幕布局与首帧画面，请稍候。', { hideHome: true, showRetry: false })

  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:'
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
      if (msg.type === 'screens') {
        rdPopulateDisplays(msg.displays)
      } else if (msg.type === 'frame_meta') {
        rdPendingMeta = msg
        const stats = ui('rdStats')
        if (stats) {
          const fpsTxt = msg.unchanged ? '静止' : `${(msg.fps || 0).toFixed(1)} FPS`
          const kbTxt = !msg.unchanged && msg.bytes ? ` · ${Math.max(1, Math.round(msg.bytes / 1024))} KB` : ''
          const resTxt = msg.image_width && msg.image_height ? ` · ${msg.image_width}×${msg.image_height}` : ''
          stats.textContent = `${fpsTxt} · ${msg.rtt_ms ?? '--'} ms${kbTxt}${resTxt}`
        }
        if (msg.unchanged && rdConnected) {
          rdSetStatus('ok', rdControlMode ? '操控中' : '查看中')
        }
      } else if (msg.type === 'error') {
        rdReleaseHeldInputs()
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
          rdShowOverlay('目标设备未开启桌面操控', msg.message || '请在目标设备的设置中开启「桌面画面与键鼠操控」，且不能处于只读或目录限制模式。', { hideHome: true, showRetry: true, retryLabel: '已开启，重试' })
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
    rdStreamToken++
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
  rdStreamToken++
  const ws = rdWS
  rdWS = null
  rdConnected = false
  rdPendingMeta = null
  rdDrawQueue = []
  rdNeedKeyframe = false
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
}

function rdToggleControl(){
  rdControlMode = !rdControlMode
  if (!rdControlMode) rdReleaseHeldInputs()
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
    rdSend({ type: 'force_frame' })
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

  canvas.addEventListener('pointerdown', e => {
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
    if (!rdControlMode || !rdIsStreaming() || !rdConnected) return
    const pos = rdPointerCoords(e)
    if (!pos) return
    if (pos.x === rdLastMoveX && pos.y === rdLastMoveY) return
    const now = performance.now()
    const minGap = e.buttons ? 20 : 35
    if (now - rdLastMoveAt < minGap) return
    rdLastMoveAt = now
    rdLastMoveX = pos.x
    rdLastMoveY = pos.y
    rdSend({ type: 'mouse', op: 'move', ...pos })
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
  })

  document.addEventListener('fullscreenchange', () => {
    const fsBtn = ui('rdFsBtn')
    const inFs = document.fullscreenElement === ui('rdStage')
    if (fsBtn) fsBtn.innerHTML = glyph('fullscreen') + `<span>${inFs ? '退出全屏' : '全屏'}</span>`
    closeThemedSelect(false)
  })

  window.addEventListener('blur', rdReleaseHeldInputs)
  document.addEventListener('visibilitychange', () => { if (document.hidden) rdReleaseHeldInputs() })
})()

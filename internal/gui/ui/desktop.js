const paths={
 search:'M17 10a7 7 0 1 0-14 0 7 7 0 1 0 14 0Zm-2 5 6 6',
 split:'M4 4h16q1 0 1 1v14q0 1-1 1H4q-1 0-1-1V5q0-1 1-1ZM11 4v16',
 chevron:'M9 6l6 6-6 6',
 pencil:'M4 16 16 4l4 4L8 20l-5 1ZM13 7l4 4',
 picture:'M4 3h16q1 0 1 1v16q0 1-1 1H4q-1 0-1-1V4q0-1 1-1ZM3 17l6-6 4 4 3-3 5 5M17 8a1.5 1.5 0 1 0-3 0 1.5 1.5 0 0 0 3 0',
 code:'M7 7l-5 5 5 5m10-10 5 5-5 5M14 4l-4 16',
 archive:'M4 6v15h16V6M3 3h18v4H3ZM9 11h6',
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
 ui('pageName').textContent=({home:'首页',devices:'设备',files:'文件管理',exec:'终端',transfers:'传输',mcp:'AI 接管'})[key]
 document.body.dataset.view=key
 document.querySelector('main').scrollTop=0
 syncDesktop()
 if(key==='files'){
  drawPath()
  if(state.controller?.connected&&!hasLoadedFiles&&!fileLoading)loadDir()
 }
 if(key==='exec')ui('execCmd').focus()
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
 ui('getFile').disabled=!c.connected||!selectedRemote()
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

let localStack=[],localEntries=[],localChoice=null,remoteChoice=null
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
 return `<td><button class="plain filename" title="${esc(e.name)}" onclick="${action}(${index})">${fileIcon(e)}<span>${esc(e.name)}</span></button></td>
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
function selectedRemote(){return hasLoadedFiles&&remoteChoice&&lastDirEntries.includes(remoteChoice)}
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
  if(event.key==='Escape') hideFileCtxMenu()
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
    menu.onchange = () => { loadDir(menu.value); menu.selectedIndex=0 }
    crumbs.append(menu)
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
    remoteChoice = null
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
function selectRemote(i){
  const entry = lastDirEntries[i]
  if (!entry) return
  if (entry.is_dir) return loadDir(entry.path)
  remoteChoice = entry === remoteChoice ? null : entry
  for (const row of ui('fileRows').querySelectorAll('[data-entry]')){
    row.classList.toggle('picked',lastDirEntries[row.dataset.entry]===remoteChoice)
  }
  ui('getFile').disabled = !selectedRemote()
  updateFileCount()
}
function downloadSelection(){
  if (!selectedRemote()) return toast('请先点击选中要下载的文件', true)
  downloadFile(remoteChoice.path,remoteChoice.size)
}
function filterPanes(){
  localChoice=remoteChoice=null
  ui('getFile').disabled=true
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
  ui('fileCount').textContent = fileLoading ? '正在读取目录…' : !hasLoadedFiles ? '' :
    selectedRemote() ? status + '　已选 1 项 · ' + fmtSize(remoteChoice.size) : status
}
function renderFileRows(){
  const tbody = ui('fileRows')
  ui('remoteScroll').setAttribute('aria-busy',String(fileLoading))
  ui('getFile').disabled = !selectedRemote()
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
    tbody.innerHTML = `<tr><td colspan="4" class="vacant"><div>${esc(message)}</div>${action}</td></tr>`
  } else {
    tbody.innerHTML = entries.map(({e,i})=>{
      const dl = e.is_dir
        ? `<button class="plain download-entry" title="下载文件夹" onclick="promptDownloadFolder(lastDirEntries[${i}].path)">${glyph('download')}</button>`
        : `<button class="plain download-entry" title="下载到本机" onclick="downloadFile(lastDirEntries[${i}].path, Number(lastDirEntries[${i}].size||0))">${glyph('download')}</button>`
      const edit = e.is_dir ? '' : `<button class="plain edit-entry" title="查看或编辑" onclick="editFile(lastDirEntries[${i}].path)">${glyph('pencil')}</button>`
      return `<tr data-entry="${i}" class="${e===remoteChoice?'picked':''}" oncontextmenu="openFileCtxMenu(event,${i})">
        ${fileCell(e,i,true)}
        <td class="file-actions">${dl}${edit}<button class="plain more-entry" title="更多操作" onclick="openFileCtxMenu(event,${i})">${glyph('more')}</button></td>
      </tr>`
    }).join('')
  }
  updateFileCount()
}
ui('fileRows').addEventListener('click',event=>{
  const row = event.target.closest('[data-entry]')
  if (row && !event.target.closest('button,.file-actions')) selectRemote(Number(row.dataset.entry))
})
ui('fileRows').addEventListener('dblclick',event=>{
  const row = event.target.closest('[data-entry]')
  if (!row || event.target.closest('.file-actions')) return
  const entry = lastDirEntries[row.dataset.entry]
  if (entry && !entry.is_dir) editFile(entry.path)
})
drawLocal()

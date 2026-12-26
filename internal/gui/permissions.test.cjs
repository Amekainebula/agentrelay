const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const vm = require('node:vm')

for (const mobile of [false, true]) {
  const dir = mobile ? 'android/assets/' : 'internal/gui/ui/'
  const source = fs.readFileSync(dir + (mobile ? 'mobile.js' : 'desktop.js'), 'utf8')
  const html = fs.readFileSync(dir + 'index.html', 'utf8')
  const extract = name => {
    const start = source.search(new RegExp('(?:async )?function ' + name + '\\('))
    assert.ok(start >= 0, name)
    return source.slice(start, source.indexOf('\n}', start) + 2)
  }
  test(dir + 'inline scripts and full trust controls', () => {
    for (const match of html.matchAll(/<script[^>]*>([\s\S]*?)<\/script>/g)) new vm.Script(match[1])
    const prefix = mobile ? 'hwl' : 'wl'
    const nodes = {}
    const field = id => {
      assert.ok(html.includes('id="' + id + '"'), id)
      return nodes[id] ||= {}
    }
    const sync = mobile ? 'syncHostWlToggles' : 'syncWlPermToggles'
    const ctx = vm.createContext({ui:field, mobile:field})
    vm.runInContext(extract(sync),ctx)
    for (const full of [true,false]) {
      field(prefix+'FullTrust').checked=full
      ctx[sync]()
      assert.equal(field(prefix+'RootDir').disabled,full)
      assert.equal(field(prefix+'AllowFiles').disabled,full)
      assert.ok(!field(prefix+'SkipConfirm').disabled)
    }
  })
  test(dir + 'only checked permissions are requested', async () => {
    const submit = mobile ? 'rmSubmitElevation' : 'submitCtrlElevation'
    const missing = mobile ? 'rmGetMissingPerms' : 'getCtrlMissingPerms'
    for (const selected of ['DesktopCtrl','UnlockWrite','AllowExec']) {
      let request
      const field = id => ({checked:id.endsWith(selected),value:''})
      const api = async (_,args) => { request=args.json.permissions;return {} }
      const noop = () => {}
      const ctx = vm.createContext({ui:field,mobile:field,api,rmAPI:api,toast:noop,showAlert:noop,
        rmCloseElevModal:noop,closeCtrlElevateModal:noop,rmTargetOS:'windows',rmReadOnly:true,
        rmAllowDesktop:false,rmFilesOnly:true,state:{controller:{sys_info:{read_only:true,files_only:true}}}})
      vm.runInContext(extract(missing)+'\n'+extract(submit),ctx)
      await ctx[submit]()
      assert.equal(request.allow_files,selected==='UnlockWrite')
      assert.equal(request.allow_desktop,selected==='DesktopCtrl')
      assert.equal(request.allow_exec,selected==='AllowExec')
      assert.equal(request.read_only,selected!=='UnlockWrite')
    }
  })
}

test('Mobile history follows installation, preserves namesakes, and forgets a legacy ID', async () => {
  const source=fs.readFileSync('android/assets/mobile.js','utf8')
  const db=new Map()
  const ctx=vm.createContext({localStorage:{getItem:k=>db.get(k),setItem:(k,v)=>db.set(k,v)},
    RM_TRUSTED_KEY:'hosts',RM_RECENT_KEY:'recent',rmProbeMap:{},rmRenderRecent(){},appConfirm:async()=>true})
  for(const fn of ['rmLoadTrustedHosts','rmSaveTrustedHost','rmLoadRecent','rmSaveRecent','rmMergedDevices','rmForgetDevice']){
    const start=source.indexOf((fn==='rmForgetDevice'?'async ':'')+'function '+fn+'(')
    vm.runInContext(source.slice(start,source.indexOf('\n}',start)+2),ctx)
  }
  function add(id,key,server='wss://relay'){
    ctx.rmSaveRecent({id,name:'PC',server})
    ctx.rmSaveTrustedHost({device_id:id,hostname:'PC',instance_id:key,server})
  }
  add('111111111','one')
  add('222222222','two')
  add('333333333','one','wss://other')
  add('444444444','')
  ctx.rmSaveTrustedHost({device_id:'111111111',hostname:'PC',server:'wss://relay'})
  add('555555555','one')
  ctx.rmUnifiedCache=ctx.rmMergedDevices()
  assert.deepEqual(Array.from(ctx.rmUnifiedCache,d=>d.id).sort(),['222222222','333333333','444444444','555555555'])
  await ctx.rmForgetDevice(ctx.rmUnifiedCache.findIndex(d=>d.id==='444444444'))
  assert.deepEqual(Array.from(ctx.rmMergedDevices(),d=>d.id).sort(),['222222222','333333333','555555555'])
})

test('Desktop fits keyboard viewport, clamps pan and only sends committed text once',()=>{
  const src=fs.readFileSync('android/assets/mobile.js','utf8')
  const fields={rmKeyInput:{value:'中文 abc'},rmViewport:{clientWidth:760,clientHeight:126},rmCanvasWrap:{offsetWidth:224,offsetHeight:126,style:{}}}
  const messages=[]
  const ctx=vm.createContext({mobile:id=>fields[id],rmDesktopOpen:true,rmControlMode:true,
    rmStreamLive:true,rmDesktopViewOnly:false,rmZoom:2,rmPanX:500,rmPanY:-500,
    rmSend:msg=>{messages.push(msg);return true}})
  for(const name of ['rmFitSize','rmNeedsPortrait','rmUpdateTransform','rmCommitText','rmDockKey']){
    const pos=src.indexOf('function '+name+'(')
    vm.runInContext(src.slice(pos,src.indexOf('\n}',pos)+2),ctx)
  }
  for(const [vw,vh] of [[760,126],[360,600],[1080,400],[844,220]]){
    const fit=ctx.rmFitSize(vw,vh,1920,1080)
    assert.ok(fit.width<=vw+0.01&&fit.height<=vh+0.01)
    assert.ok(Math.abs(fit.width/fit.height-16/9)<0.001)
  }
  assert.equal(ctx.rmNeedsPortrait(800,80),true)
  assert.equal(ctx.rmNeedsPortrait(800,300),false)
  assert.equal(ctx.rmNeedsPortrait(360,500),false)
  ctx.rmUpdateTransform()
  assert.equal(ctx.rmPanX,0)
  assert.equal(ctx.rmPanY,-63)
  ctx.rmCommitText()
  ctx.rmCommitText()
  assert.equal(messages.length,1)
  assert.equal(messages[0].text,'中文 abc')
  ctx.rmDesktopViewOnly=true
  fields.rmKeyInput.value='blocked'
  ctx.rmCommitText()
  ctx.rmDockKey('enter')
  assert.equal(messages.length,1)
})

for (const mobile of [false, true]) {
  const file = mobile ? 'android/assets/mobile.js' : 'internal/gui/ui/desktop.js'
  const source = fs.readFileSync(file, 'utf8')
  const fn = name => {
    const start = source.search(new RegExp('(?:async )?function ' + name + '\\('))
    assert.ok(start >= 0)
    return source.slice(start, source.indexOf('\n}', start) + 2)
  }
  function setup(api, count, choice='alt') {
    const noop = () => {}
    const items = Array.from({length:count}, (_,i)=>({name:'item'+i,path:'src/item'+i}))
    const alerts = []
    const ctx = vm.createContext({
      AbortController, api, rmAPI:api, ui:noop, mobile:noop,
      toast:(...a)=>alerts.push(a), showAlert:(...a)=>alerts.push(a),
      syncFileClipBar:noop, rmSyncFileBars:noop, renderFileOpProgress:noop, rmRenderFileOpProgress:noop,
      remotePathEqual:()=>false, rmSameRemotePath:()=>false, remoteParentPath:noop, rmParentDir:noop,
      remoteJoinPath:(_,name)=>'dest/'+name, rmJoinPath:(_,name)=>'dest/'+name,
      remoteReadOnly:false, rmReadOnly:false, remoteSelectMode:false,
      fileOpBusy:false, rmFileOpBusy:false, currentDir:'dest', rmCurDir:'dest',
      state:{controller:{connected:true}}, rmConnected:true, rmClip:{mode:'copy',items},
      loadDir:noop, rmLoadDir:noop, appConfirm:async()=>false, appChoice:async()=>choice
    })
    const start = mobile ? 'rmPasteClipboard' : 'executeFileTransferOp'
    const stop = mobile ? 'rmCancelFileOp' : 'cancelFileTransferOp'
    vm.runInContext(fn(start)+'\n'+fn(stop),ctx)
    return {run:()=>ctx[start]('copy',items,'dest',false),cancel:ctx[stop],alerts}
  }
  test(file+' cancel aborts four active requests and stops queuing', async()=>{
    const signals=[]
    const app=setup((_,opts)=>new Promise((resolve,reject)=>{
      signals.push(opts.signal)
      opts.signal.addEventListener('abort',()=>reject(Object.assign(Error('cancelled'),{name:'AbortError'})))
    }),9)
    const task=app.run()
    app.cancel()
    await task
    assert.equal(signals.length,4)
    assert.ok(signals.every(s=>s.aborted))
  })
  test(file+' handles coded conflicts (overwrite/keep-both/skip) and legacy messages', async()=>{
    for (const [message,code,choice,count,wantOverwrite,wantRename] of [
      ['conflict','target_exists','alt',2,false,true],
      ['conflict','target_exists','ok',2,true,false],
      ['conflict','target_exists','cancel',1,false,false],
      ['目标已存在: b',undefined,'alt',2,false,true],
      ['目标已存在','other','alt',1,false,false]
    ]) {
      let calls=0
      const app=setup(async(_,opts)=>{
        if(++calls===1) throw Object.assign(Error(message),{code})
        assert.equal(opts.json.auto_rename,wantRename)
        assert.equal(opts.json.overwrite,wantOverwrite)
      },1,choice)
      await app.run()
      assert.equal(calls,count)
    }
  })
  if(mobile) test('mobile bridge does not replay writes after a network error', async()=>{
    let calls=0
    const ctx=vm.createContext({rmEnsureBridge:()=>({http_url:'http://localhost/'}),fetch:async()=>{calls++;throw TypeError('networkerror')}})
    vm.runInContext(fn('rmAPI'),ctx)
    for (const path of ['/api/fs/copy','/api/fs/move']) await assert.rejects(ctx.rmAPI(path,{method:'POST'}))
    assert.equal(calls,2)
  })
}

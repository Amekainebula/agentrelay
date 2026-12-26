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

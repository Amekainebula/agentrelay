"""Exercise both real WebView drawing queues with synthetic JPEGs in headless Chromium."""
from pathlib import Path
import os
import re
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
CHECK = r"""
<script>
const state = {controller:{connected:true,target:{os:'windows'}}}
const messages = []
const socket = {readyState: WebSocket.OPEN, send(raw){ messages.push(JSON.parse(raw)) }}
const finish = text => document.body.setAttribute('data-replay',text)
window.onerror = msg => finish('error '+msg)
;(async () => {
  const mobileTest = '__PREFIX__' === 'rm'
  if (mobileTest) {rmWS=socket;rmControlMode=true;rmTouchMode='trackpad'}
  else {rdWS=socket;rdControlMode=true}
  const player = __PREFIX__Interaction
  const enqueue = __PREFIX__EnqueueFrame
  const cv = document.getElementById('__PREFIX__Canvas')
  const apply = __PREFIX__ApplyConfig
  const assert = (v,msg) => {if(!v) throw Error(msg)}
  const wait = async fn => {
    for(let i=0; i<200; ++i){
      if(fn())return
      await new Promise(r=>setTimeout(r,10))
    }
    throw Error('no draw '+JSON.stringify(messages.slice(-2)))
  }
  const fixture = (w,h,color) => {
    const scratch = document.createElement('canvas')
    scratch.width=w; scratch.height=h
    const ctx=scratch.getContext('2d')
    ctx.fillStyle=color;ctx.fillRect(0,0,w,h)
    return new Blob([Uint8Array.from(atob(scratch.toDataURL('image/jpeg',.95).split(',')[1]),
      c=>c.charCodeAt(0))],{type:'image/jpeg'})
  }
  player.connecting()
  apply()
  const config = messages.at(-1)
  assert(config.separate_cursor && config.metrics, 'missing opt-in')
  const first = {config_id:config.config_id,cfg_gen:3,frame_id:1,
    separate_cursor:true,cursor_image_x:0,cursor_image_y:0,cursor_in_image:true,
    image_width:320,image_height:180,confirmed_pointer:0}
  const full = fixture(320,180,'red')
  player.receive(first);enqueue(full,first)
  await wait(()=>player.drawn===1)
  const timing = player.firstFrame
  assert(timing?.frameID===1 && timing.receiveMs>=0 && timing.decodeMs>=timing.receiveMs &&
    timing.canvasMs>=timing.decodeMs && player.streamFirstMs>=timing.canvasMs,'first frame clock order')
  assert(document.getElementById('__PREFIX__Timing').textContent.includes('画布提交不含'),'timing display')
  const pixel = x=>cv.getContext('2d').getImageData(x,8,1,1).data
  assert(pixel(8)[0]>240,'missing initial red')
  const marker=fixture(32,32,'lime')
  const action={type:'mouse',op:'click',x:8,y:8}
  __PREFIX__Send(action)
  const next={...first,frame_id:2,base_frame_id:1,incremental:true,
    tiles:[{x:0,y:0,offset:0,length:marker.size}],confirmed_click:action.event_id,
    confirmed_pointer:action.event_id}
  player.receive(next);enqueue(marker,next)
  await wait(()=>player.drawn===2)
  assert(pixel(8)[1]>240 && pixel(80)[0]>240,'tile or baseline')
  assert(player.report().afterClick?.n===1,'click watermark')
  player.receive({...next,unchanged:true,cursor_image_x:319,cursor_image_y:179})
  if(mobileTest) assert(rmCurX===319 && rmCurY===179,'trackpad correction')
  else assert(ui('rdRemotePointer').style.left==='100%','pointer correction')
  const stale={...first,frame_id:3}
  player.receive(stale);enqueue(full,stale)
  document.getElementById('__PREFIX__Separate').checked=false
  apply()
  const last={...first,config_id:player.config,cfg_gen:4,frame_id:4,separate_cursor:false}
  player.receive(last);enqueue(fixture(320,180,'blue'),last)
  await wait(()=>player.drawn===4)
  assert(player.firstFrame.frameID===4 && player.firstFrame.configID===player.config,'stale timing')
  assert(!player.separate && pixel(8)[2]>240,'stale decode or baked mode')
  if(mobileTest){
    // Rotate mid-drag. A stale touchend must not send a second release.
    const vp = mobile('rmViewport')
    cv.getBoundingClientRect=()=>({left:0,top:0,width:320,height:180,right:320,bottom:180})
    rmTouchMode='direct'
    const touch=(name,x)=>{
      const event=new Event(name,{cancelable:true})
      Object.defineProperty(event,'touches',{value:x==null?[]:[{clientX:x,clientY:30}]})
      vp.dispatchEvent(event)
    }
    touch('touchstart',10);touch('touchmove',90)
    apply()
    touch('touchend')
    const ops=messages.filter(m=>m.type==='mouse').map(m=>m.op)
    assert(ops.includes('down') && ops.filter(op=>op==='up').length===1,'drag cleanup '+ops)
  }
  finish('PASS')
})().catch(e=>finish('ERROR '+e.message))
</script></body></html>
"""


def main():
    browser = os.getenv("CHROME") or shutil.which("chromium") or shutil.which("google-chrome")
    browser = browser or r"C:\Program Files\Google\Chrome\Application\chrome.exe"
    dist = ROOT / "dist"
    dist.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=dist, ignore_cleanup_errors=True) as directory:
        scratch = Path(directory)
        for prefix, path, name in [("rd", "internal/gui/ui", "desktop"), ("rm", "android/assets", "mobile")]:
            folder = ROOT / path
            html = (folder / "index.html").read_text(encoding="utf-8")
            # Omit native app startup, the actual HTTP API and the Android bridge.
            marker = f'<script src="{name}.js"></script>'
            page = html[:html.index(marker)+len(marker)] + CHECK.replace("__PREFIX__", prefix)
            for file in [folder / (name + ".js"), folder / (name + ".css"), ROOT / "android/assets/interaction.js"]:
                shutil.copyfile(file, scratch / file.name)
            test_page = scratch / (name + ".html")
            test_page.write_text(page, encoding="utf-8")
            result = subprocess.run([browser, "--headless", "--no-first-run", "--disable-extensions",
                "--disable-background-networking", "--disable-gpu", "--virtual-time-budget=5000",
                "--user-data-dir=" + str(scratch / ("profile-" + prefix)), "--dump-dom", test_page.as_uri()],
                capture_output=True, timeout=35, check=True)
            status = re.search(r'<body[^>]*data-replay="([^"]+)"', result.stdout.decode("utf-8", "replace"))
            if not status or status[1] != "PASS":
                raise SystemExit(f"{prefix}: {status[1] if status else 'missing status'}")
            print(f"{prefix}: PASS (mock transport, full JPEG, marker tile, cursor, stale decode)")


if __name__ == "__main__":
    main()

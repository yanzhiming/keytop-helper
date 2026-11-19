import { before, after, test } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { createSSRApp, h, reactive, ref } from 'vue'
import { renderToString } from '@vue/server-renderer'
import naive from 'naive-ui'
let vite, Notice, Panel
before(async()=>{
 globalThis.sessionStorage={getItem(){return null},setItem(){}}
 vite=await createServer({server:{middlewareMode:true,hmr:false},optimizeDeps:{noDiscovery:true,include:[]},appType:'custom'})
 Notice=(await vite.ssrLoadModule('/src/components/AppUpdateNotice.vue')).default
 Panel=(await vite.ssrLoadModule('/src/components/AppUpdatePanel.vue')).default
})
after(async()=>{await vite?.close();delete globalThis.sessionStorage})
async function render(component,patch={},native=false){
 let installs=0
 const updates={state:reactive({currentVersion:'1.2.9',latestVersion:'1.2.10',available:true,supported:true,platform:'linux',arch:'amd64',downloadUrl:'https://cnb.cool/yanzhiming/keytop-helper/-/releases/download/v1.2.10/parking-ledger-linux-amd64.zip',releaseUrl:'https://cnb.cool/yanzhiming/keytop-helper/-/releases/tag/v1.2.10',...patch}),checking:ref(false),error:ref(''),check(){},canNativeUpdate:native,openAndroidUpdate(){installs++}}
 const app=createSSRApp({render:()=>h(component)}).use(naive).provide('appUpdates',updates)
 const html=await renderToString(app)
 assert.equal(installs,0,'displaying a notification must never start an update')
 return html
}
test('desktop front end displays current/new versions and exact platform download',async()=>{
 const html=await render(Notice)
 assert(html.includes('发现新版本 v1.2.10'))
 assert(html.includes('当前 v1.2.9'))
 assert(html.includes('Linux'))
 assert(html.includes('parking-ledger-linux-amd64.zip'))
 assert(html.includes('下载新版'))
})
test('Android notice offers the native manual update action instead of a web APK link',async()=>{
 const html=await render(Notice,{platform:'android',arch:'arm64',downloadUrl:'https://cnb.cool/example.apk'},true)
 assert(html.includes('Android'))
 assert(html.includes('ARM64'))
 assert(html.includes('下载更新'))
 assert(!html.includes('href="https://cnb.cool/example.apk"'))
})
test('no notice is displayed without a newer supported release, while settings keep manual checking',async()=>{
 const html=await render(Notice,{available:false})
 assert(!html.includes('发现新版本'))
 const panel=await render(Panel,{available:false,latestVersion:'1.2.9'})
 assert(panel.includes('检查更新'))
 assert(panel.includes('已是最新正式版本'))
 assert(panel.includes('1.2.9'))
})

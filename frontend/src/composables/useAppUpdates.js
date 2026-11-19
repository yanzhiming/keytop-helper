import { reactive, ref, onMounted, onBeforeUnmount } from 'vue'
import { api } from '../api'
import { androidApp } from '../android'

const CHECK_INTERVAL=6*60*60*1000
export function useAppUpdates(){
 const state=reactive({currentVersion:'',latestVersion:'',available:false,supported:true,platform:'',arch:'',downloadUrl:'',releaseUrl:'',checkedAt:''})
 const checking=ref(false),error=ref('')
 let firstTimer,interval,lastAttempt=0,disposed=false,request
 async function check(force=false){
  if(checking.value)return
  checking.value=true;error.value='';lastAttempt=Date.now()
  request=new AbortController()
  const timeout=setTimeout(()=>request?.abort(),15000)
  try{
   const result=await api('/api/updates/check'+(force?'?force=1':''),{signal:request.signal})
   if(!result.ok)throw Error(result.message||'检查更新失败')
   if(!disposed)Object.assign(state,result)
  }catch(e){if(!disposed)error.value=e.name==='AbortError'?'检查更新超时，请稍后重试':e.message||'暂时无法检查更新'}
  finally{clearTimeout(timeout);checking.value=false;request=null}
 }
 function onForeground(){
  if(document.visibilityState==='visible'&&Date.now()-lastAttempt>(error.value?60000:CHECK_INTERVAL))check()
 }
 function onOnline(){if(Date.now()-lastAttempt>60000)check(true)}
 function openAndroidUpdate(){if(androidApp?.checkUpdate)androidApp.checkUpdate()}
 onMounted(()=>{
  firstTimer=setTimeout(()=>check(),2000)
  interval=setInterval(()=>{if(document.visibilityState==='visible')check()},CHECK_INTERVAL)
  document.addEventListener('visibilitychange',onForeground);window.addEventListener('online',onOnline)
 })
 onBeforeUnmount(()=>{disposed=true;clearTimeout(firstTimer);clearInterval(interval);request?.abort();document.removeEventListener('visibilitychange',onForeground);window.removeEventListener('online',onOnline)})
 return {state,checking,error,check,canNativeUpdate:!!androidApp?.checkUpdate,openAndroidUpdate}
}

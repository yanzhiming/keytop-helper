<script setup>
import { ref, computed, watch, onMounted, onBeforeUnmount } from 'vue'
import { postJson } from '../api'
import { androidApp } from '../android'
const props=defineProps({active:Boolean,configured:Boolean,scanRequest:Number})
const emit=defineEmits(['imported','busy','scan-started'])
const password=ref(''),confirmation=ref(''),qr=ref(''),expires=ref(0),now=ref(Date.now()),busy=ref(false),error=ref('')
const scanned=ref(''),summary=ref(null),staff=ref(''),scanning=ref(false)
const qrBox=ref(null),qrSize=ref(280)
let qrObserver
watch(qrBox,element=>{qrObserver?.disconnect();if(element){qrObserver=new ResizeObserver(([entry])=>{qrSize.value=Math.max(160,Math.min(360,Math.floor(entry.contentRect.width)))});qrObserver.observe(element)}})
let lastAutoScan=0
function autoScan(){if(props.active&&props.scanRequest&&props.scanRequest!==lastAutoScan){lastAutoScan=props.scanRequest;emit('scan-started');scan()}}
watch(()=>[props.active,props.scanRequest],autoScan,{flush:'post'})
let timer
const seconds=computed(()=>Math.max(0,Math.ceil((expires.value*1000-now.value)/1000)))
const remaining=computed(()=>`${Math.floor(seconds.value/60)}:${String(seconds.value%60).padStart(2,'0')}`)
function reset(){password.value='';confirmation.value='';qr.value='';scanned.value='';summary.value=null;staff.value='';error.value='';expires.value=0;scanning.value=false}
watch(()=>props.active,value=>{if(!value)reset()})
watch(busy,value=>emit('busy',value))
watch(seconds,value=>{if(value===0&&qr.value){qr.value='';error.value='二维码已过期，请重新生成'}})
watch(password,()=>summary.value=null)
async function generate(){
 if([...password.value].length<8){error.value='分享密码至少需要 8 个字符';return}
 if(password.value!==confirmation.value){error.value='两次输入的密码不一致';return}
 busy.value=true;error.value='';qr.value=''
 try{const r=await postJson('/api/settings/share',{password:password.value});if(!r.ok)throw Error(r.message||'生成失败');if(!props.active)return;expires.value=r.expiresAt;now.value=Date.now();qr.value=r.qr}
 catch(e){error.value=e.message||'生成失败'}finally{busy.value=false}
}
function scan(){
 error.value='';summary.value=null;scanned.value=''
 if(!androidApp?.scanConfig){error.value='请更新安卓应用后使用扫码配置';return}
 scanning.value=true
 try{androidApp.scanConfig()}catch{scanning.value=false;error.value='无法打开相机，请重试'}
}
function onScan(event){
 if(!props.active)return
 scanning.value=false;error.value='';summary.value=null
 if(event.detail?.error){error.value=event.detail.error;return}
 if(event.detail?.cancelled)return
 const value=event.detail?.qr
 if(typeof value!=='string'||!value.startsWith('KTHSET1:')||value.length>1800){error.value='请扫描本应用生成的配置二维码';return}
 scanned.value=value
}
async function inspect(){
 busy.value=true;error.value='';summary.value=null
 try{const r=await postJson('/api/settings/share/inspect',{qr:scanned.value,password:password.value});if(!r.ok)throw Error(r.message||'读取失败');if(!props.active)return;summary.value=r}
 catch(e){error.value=e.message||'读取失败'}finally{busy.value=false}
}
async function importSettings(){
 if(!staff.value.trim()){error.value='请填写本机登记人';return}
 busy.value=true;error.value=''
 try{const r=await postJson('/api/settings/share/import',{qr:scanned.value,password:password.value,staff:staff.value.trim()});if(!r.ok)throw Error(r.message||'导入失败');reset();emit('imported')}
 catch(e){error.value=e.message||'导入失败'}finally{busy.value=false}
}
onMounted(()=>{window.addEventListener('keytop-config-scan',onScan);autoScan();timer=setInterval(()=>now.value=Date.now(),1000)})
onBeforeUnmount(()=>{window.removeEventListener('keytop-config-scan',onScan);clearInterval(timer);qrObserver?.disconnect();emit('busy',false);reset()})
</script>
<template>
 <n-flex vertical :size="16">
  <template v-if="!androidApp">
   <n-alert type="info">分享已保存的停车平台信息和飞书台账信息，包含账号密码及密钥。请先保存设置；不分享登记人、台账记录和其他基本设置。安卓扫码后使用分享密码解密，无需连接电脑。</n-alert>
   <n-form label-placement="top" :show-feedback="false" class="settings-form" v-if="!qr">
    <n-form-item label="分享密码"><n-input v-model:value="password" type="password" show-password-on="click" :maxlength="256" placeholder="至少 8 个字符，单独告知接收人" :disabled="busy" :input-props="{autocomplete:'new-password'}" /></n-form-item>
    <n-form-item label="确认分享密码"><n-input v-model:value="confirmation" type="password" :maxlength="256" :disabled="busy" :input-props="{autocomplete:'new-password'}" @keydown.enter.prevent="generate" /></n-form-item>
   </n-form>
   <n-button v-if="!qr" type="primary" :loading="busy" :disabled="!configured" @click="generate">生成配置二维码</n-button>
   <n-text v-if="!configured" type="warning">请先完成并保存停车平台配置。</n-text>
   <template v-if="qr">
    <div ref="qrBox" class="config-share-qr" role="img" aria-label="配置分享二维码"><n-qr-code type="svg" :value="qr" :size="qrSize" :padding="0" error-correction-level="M" color="#000000" background-color="#ffffff" /></div>
    <n-text style="text-align:center">{{ remaining }} 后过期 · 安卓顶部 → 扫码配置</n-text>
    <n-alert type="warning">请单独告知分享密码。二维码到期后不能导入，已导入的配置仍可使用；关闭此页只会隐藏二维码。</n-alert>
    <n-button @click="qr='';password='';confirmation=''">隐藏二维码</n-button>
   </template>
  </template>
  <template v-else-if="!configured">
   <n-alert type="info">在电脑端设置的“配置分享”中生成二维码。扫码并输入分享密码后，仅导入停车平台和飞书台账信息；请填写本机登记人。</n-alert>
   <n-button type="primary" :disabled="busy||scanning" @click="scan">{{ scanning?'正在扫码…':scanned?'重新扫码':'扫描配置二维码' }}</n-button>
   <template v-if="scanned">
    <n-tag type="success">已识别配置二维码</n-tag>
    <n-form label-placement="top" :show-feedback="false" class="settings-form">
     <n-form-item label="分享密码"><n-input v-model:value="password" type="password" show-password-on="click" :maxlength="256" placeholder="输入电脑端设置的分享密码" :disabled="busy" :input-props="{autocomplete:'off'}" @keydown.enter.prevent="inspect" /></n-form-item>
    </n-form>
    <n-button :loading="busy" @click="inspect">解密并预览配置</n-button>
   </template>
   <template v-if="summary">
    <n-descriptions bordered :column="1" label-placement="left">
     <n-descriptions-item label="科拓账号">{{ summary.username }}</n-descriptions-item>
     <n-descriptions-item label="停车场">{{ summary.lotId }}</n-descriptions-item>
     <n-descriptions-item label="抵扣券">{{ summary.couponName }}</n-descriptions-item>
     <n-descriptions-item label="飞书同步">{{ summary.feishuEnabled?'启用':'停用' }}</n-descriptions-item>
     <n-descriptions-item v-if="summary.tableId" label="数据表">{{ summary.tableId }}</n-descriptions-item>
    </n-descriptions>
    <n-input v-model:value="staff" :maxlength="80" :disabled="busy" placeholder="填写本机登记人姓名" :input-props="{'aria-label':'本机登记人'}" />
    <n-button type="primary" :loading="busy" @click="importSettings">确认导入并完成首配</n-button>
   </template>
  </template>
  <template v-else><n-alert type="info">本机已完成配置。扫码导入仅用于首次配置，其他迁移请使用备份恢复。</n-alert><n-tag v-if="scanned" type="success">已识别配置二维码；现有配置已保留</n-tag><n-button :disabled="scanning" @click="scan">重新扫码</n-button></template>
  <n-alert v-if="error" type="error">{{ error }}</n-alert>
 </n-flex>
</template>
<style scoped>
.config-share-qr{display:flex;justify-content:center;align-self:stretch;flex-shrink:0;background:#fff;border-radius:8px;padding:24px}
</style>

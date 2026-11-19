<script setup>
import { ref, watch } from 'vue'
import { postJson } from '../api'
const emit=defineEmits(['restored','busy'])
const mode=ref(''),busy=ref(false),fileInput=ref(null),fileName=ref(''),backupData=ref('')
const password=ref(''),confirmation=ref(''),error=ref(''),message=ref('')
watch(busy,value=>emit('busy',value))
function close(){if(busy.value)return;mode.value='';password.value='';confirmation.value='';backupData.value='';error.value=''}
function download(){message.value='';error.value='';password.value='';confirmation.value='';mode.value='download'}
async function chooseFile(event){
 const file=event.target.files?.[0];event.target.value='';if(!file)return
 message.value='';error.value=''
 if(!file.name.toLowerCase().endsWith('.plbackup')||file.size>512*1024){message.value='请选择不超过 512 KB 的 .plbackup 设置备份';return}
 try{
  const encoded=await new Promise((resolve,reject)=>{const reader=new FileReader();reader.onload=()=>resolve(String(reader.result).split(',')[1]);reader.onerror=()=>reject(Error('读取备份文件失败'));reader.readAsDataURL(file)})
  fileName.value=file.name;backupData.value=encoded;password.value='';confirmation.value='';mode.value='restore'
 }catch(e){message.value=e.message}
}
async function submit(){
 if([...password.value].length<8){error.value='备份密码至少需要 8 个字符';return}
 if(mode.value==='download'&&password.value!==confirmation.value){error.value='两次输入的密码不一致';return}
 busy.value=true;error.value=''
 try{
  if(mode.value==='download'){
   const response=await fetch('/api/settings/backup',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({password:password.value})})
   if(!response.ok||!response.headers.get('Content-Type')?.startsWith('application/octet-stream')){const r=await response.json();throw Error(r.message||'备份失败')}
   const blob=await response.blob(),url=URL.createObjectURL(blob),anchor=document.createElement('a')
   anchor.href=url;anchor.download=response.headers.get('Content-Disposition')?.match(/filename="([^"]+)"/)?.[1]||'keytop-settings.plbackup';anchor.click();setTimeout(()=>URL.revokeObjectURL(url),1000)
   message.value='加密设置备份已下载，恢复时需要相同的备份密码'
  }else{
   const result=await postJson('/api/settings/restore',{password:password.value,backup:backupData.value})
   if(!result.ok)throw Error(result.message||'恢复失败')
   message.value='设置已恢复';emit('restored')
  }
  busy.value=false;close()
 }catch(e){error.value=e.message||'操作失败'}finally{busy.value=false}
}
</script>
<template>
 <n-flex vertical :size="16">
  <n-alert type="info">备份已保存的基本设置、停车平台和飞书台账配置，包含账号及密钥。文件使用密码加密，仅在此处上传恢复；修改设置后请先保存再备份。</n-alert>
  <n-flex><n-button type="primary" :disabled="busy" @click="download">下载设置备份</n-button><n-button :disabled="busy" @click="fileInput?.click()">上传并恢复备份</n-button></n-flex>
  <input ref="fileInput" type="file" accept=".plbackup" hidden aria-label="上传设置备份文件" @change="chooseFile" />
  <n-text depth="3">格式：.plbackup。恢复只替换这三个设置分组，保留台账记录和窗口端口；备份可在其他电脑使用同一密码恢复。</n-text>
  <n-alert v-if="message" type="info">{{ message }}</n-alert>
 </n-flex>
 <n-modal :show="!!mode" preset="card" :title="mode==='download'?'下载加密设置备份':'上传并恢复设置备份'" style="width:460px;max-width:94vw" :closable="!busy" :mask-closable="!busy" :close-on-esc="!busy" @update:show="value=>{if(!value)close()}">
  <n-form :show-feedback="false" label-placement="top">
   <n-text v-if="mode==='restore'" style="display:block;margin-bottom:16px">备份文件：{{ fileName }}</n-text>
   <n-form-item label="备份密码"><n-input v-model:value="password" type="password" show-password-on="click" :maxlength="256" :disabled="busy" placeholder="至少 8 个字符" :input-props="{'aria-label':'备份密码',autocomplete:mode==='download'?'new-password':'off'}" /></n-form-item>
   <n-form-item v-if="mode==='download'" label="再次输入备份密码"><n-input v-model:value="confirmation" type="password" show-password-on="click" :maxlength="256" :disabled="busy" :input-props="{'aria-label':'确认备份密码',autocomplete:'new-password'}" /></n-form-item>
  </n-form>
  <n-text depth="3">{{ mode==='download'?'请妥善保管密码，恢复时需要使用。':'恢复后当前已保存的设置将被备份中的设置替换。' }}</n-text>
  <n-alert v-if="error" type="error" style="margin-top:12px">{{ error }}</n-alert>
  <template #footer><n-flex justify="end"><n-button :disabled="busy" @click="close">取消</n-button><n-button type="primary" :loading="busy" @click="submit">{{ mode==='download'?'下载备份':'恢复设置' }}</n-button></n-flex></template>
 </n-modal>
</template>

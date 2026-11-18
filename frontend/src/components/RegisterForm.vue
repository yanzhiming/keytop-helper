<script setup>
import { ref, computed, watch, inject, nextTick, onBeforeUnmount } from 'vue'
import { HomeOutline, DocumentTextOutline, CheckmarkDoneOutline } from '@vicons/ionicons5'
import { useDialog } from 'naive-ui'
import PlateInput from './PlateInput.vue'
import RedemptionPreview from './RedemptionPreview.vue'
import { isValidPlate } from '../plates'
import { postJson, CODES, normPlate } from '../api'
const props=defineProps({staffName:{type:String,default:null}})
const emit=defineEmits(['done'])
const showBanner=inject('showBanner'),clearBanner=inject('clearBanner'),dialog=useDialog()
const roomNo=ref(''),remark=ref(''),plate=ref(''),code=ref(''),mode=ref('plate'),busy=ref(false)
const plateRef=ref(null),roomRef=ref(null),preview=ref(null),previewLoading=ref(false),previewError=ref('')
let timer,seq=0,request
const vehicle=computed(()=>({mode:mode.value,plate:normPlate(plate.value),code:code.value.trim().toUpperCase()}))
const ready=computed(()=>mode.value==='noplate'?vehicle.value.code.length>=1:isValidPlate(vehicle.value.plate))
const blocked=computed(()=>!preview.value || previewLoading.value || preview.value.blocked || preview.value.duplicate?.unresolved)
watch([plate,code,mode],()=>{
  clearTimeout(timer);request?.abort();const id=++seq
  preview.value=null;previewError.value='';previewLoading.value=false
  if(!ready.value)return
  previewLoading.value=true
  timer=setTimeout(()=>loadPreview(id),450)
})
async function loadPreview(id=++seq){
  if(id!==seq)return
  request?.abort();const controller=new AbortController();request=controller;previewLoading.value=true;previewError.value=''
  try{
    const response=await postJson('/api/redeem/preview',vehicle.value,{signal:controller.signal})
    if(id!==seq)return
    if(!response.ok)throw new Error(response.detail||CODES[response.code]||response.code)
    preview.value=response.preview
  }catch(error){if(id===seq && error.name!=='AbortError'){previewError.value=error.message;preview.value=null}}
  finally{if(id===seq)previewLoading.value=false}
}
async function submit(confirmDuplicate=false){
  if(busy.value)return
  if(!props.staffName){showBanner('err',CODES.INVALID_STAFF);return}
  if(!ready.value){showBanner('err',mode.value==='noplate'?CODES.INVALID_CODE:CODES.INVALID_PLATE);plateRef.value?.focusPlate();return}
  if(blocked.value){if(!preview.value && !previewLoading.value)await loadPreview();showBanner('warn','请先核对抵扣预览，再确认抵扣');return}
  busy.value=true;clearBanner()
  try{
    const result=await postJson('/api/redeem',{...vehicle.value,roomNo:roomNo.value.trim(),remark:remark.value.trim(),staff:props.staffName,confirmDuplicate,previewToken:preview.value.token})
    if(result.preview)preview.value=result.preview
    if(result.ok){
      const rec=result.record,cp=result.coupon
      showBanner('ok',`抵扣成功，可继续录入下一辆\n${rec.plate} · 房间 ${rec.roomNo||'未填'}\n抵扣 ${cp.amount} 张，共 ${rec.duration}\n台账：${rec.feishuState==='SYNCED'?'已同步飞书':rec.feishuState==='PENDING'?'已保存本地，后台补写中':'已保存本地'}`)
      roomNo.value='';remark.value='';plate.value='';code.value='';preview.value=null
      nextTick(()=>mode.value==='noplate' ? plateRef.value?.focusCode() : plateRef.value?.focusPlate())
    }else if(result.code==='DUPLICATE'){
      dialog.warning({title:'确认再次抵扣',content:`${result.detail||''} 已登记。查重依据：${result.preview?.duplicateBasis||'车辆记录'}。是否确实需要再次抵扣？`,positiveText:'再次抵扣',negativeText:'取消',onPositiveClick:()=>submit(true)})
    }else showBanner(result.code==='PREVIEW_CHANGED'?'warn':'err',result.detail||CODES[result.code]||result.code)
    emit('done')
  }catch(error){showBanner('err','请求未完成，请先刷新台账确认结果后再操作：'+error.message);emit('done')}
  finally{busy.value=false}
}
onBeforeUnmount(()=>{clearTimeout(timer);request?.abort();seq++})
</script>

<template>
  <n-card class="form-card" :bordered="false">
    <n-form label-placement="top" :show-feedback="false" @submit.prevent="submit()">
      <n-form-item label="房间号（选填）">
        <n-input ref="roomRef" class="room-input" v-model:value="roomNo" placeholder="如 8302" :maxlength="5" :input-props="{autocomplete:'off','aria-label':'房间号'}" @keydown.enter.prevent="submit()">
          <template #prefix><n-icon><HomeOutline /></n-icon></template>
        </n-input>
      </n-form-item>
      <n-form-item label="车牌号" required><PlateInput ref="plateRef" v-model="plate" v-model:code="code" v-model:mode="mode" @enter="submit()" /></n-form-item>
      <n-form-item label="抵扣前预览">
        <n-flex vertical style="width:100%">
          <n-alert v-if="!ready" type="info">输入完整车牌后，自动核验在场信息并计算用券数量。</n-alert>
          <n-spin v-else-if="previewLoading" size="small" description="正在核验车辆与抵扣券…" />
          <n-alert v-else-if="previewError" type="warning">
            {{ previewError }}<template #action><n-button size="small" @click="loadPreview()">重新查询</n-button></template>
          </n-alert>
          <template v-else-if="preview">
            <RedemptionPreview :preview="preview" />
            <n-alert v-if="preview.blocked" type="error">{{ preview.warnings.join('；') }}</n-alert>
            <n-alert v-else-if="preview.lowStock" type="warning">券库存较低，请及时补充。</n-alert>
            <n-alert v-if="preview.duplicate" :type="preview.duplicate.unresolved ? 'error' : 'warning'">{{ preview.duplicate.processing ? '该车辆正在提交抵扣，请等待当前操作完成。' : preview.duplicate.unresolved ? '该车辆有待核实的抵扣结果，请先到台账核实，避免重复扣券。' : `该车已有登记（${preview.duplicate.time} ${preview.duplicate.staff}）。查重依据：${preview.duplicateBasis}。` }}</n-alert>
          </template>
        </n-flex>
      </n-form-item>
      <n-form-item label="备注（选填）">
        <n-input v-model:value="remark" placeholder="如 房间号后补 / 客人晚到" :maxlength="40" :input-props="{autocomplete:'off','aria-label':'备注'}"><template #prefix><n-icon><DocumentTextOutline /></n-icon></template></n-input>
      </n-form-item>
      <n-button type="primary" size="large" :loading="busy" :disabled="busy || blocked" @click="submit()"><template #icon><n-icon><CheckmarkDoneOutline /></n-icon></template>确认登记并抵扣</n-button>
    </n-form>
  </n-card>
</template>

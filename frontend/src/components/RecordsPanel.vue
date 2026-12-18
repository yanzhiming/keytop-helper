<script setup>
import { androidApp } from '../android'
import { computed,h,ref,reactive,watch,onMounted,onBeforeUnmount,inject } from 'vue'
import { NButton,NTag,NTooltip,NDrawer,NDrawerContent } from 'naive-ui'
import { RefreshOutline } from '@vicons/ionicons5'
import PlateBadge from './PlateBadge.vue'
import PlateInput from './PlateInput.vue'
import OperationsModal from './OperationsModal.vue'
import { api,postJson,CODES } from '../api'
import { isValidPlate } from '../plates'
import { formatRecordTime } from '../time'
async function copyPlate(plate) {
 try { if(androidApp?.copyText)androidApp.copyText(String(plate||''));else await navigator.clipboard.writeText(String(plate||'')); showBanner('ok','车牌号已复制') }
 catch { showBanner('err','复制失败，请检查浏览器剪贴板权限') }
}

const props=defineProps({labelSuccess:{type:String,default:'成功'},staffName:{type:String,default:null},mobile:Boolean,show:Boolean})
const emit=defineEmits(['changed','update:show'])
const showBanner=inject('showBanner')
const rows=ref([]),scope=ref('today'),page=ref(1),pages=ref(1),total=ref(0),loading=ref(false),failed=ref(false)
const staff=ref([]),summary=ref({}),filtersOpen=ref(false),operations=ref(false),operationsTab=ref('summary')
const filters=reactive({q:'',from:null,to:null,staff:null,status:null,sync:null})
const editMode=ref('plate'),editCode=ref('')
const editedVehicle=computed(()=>editMode.value==='noplate'?editCode.value.trim().toUpperCase():editPlate.value)
function recordMode(row){return row.mode||(String(row.remark||'').includes('无牌车')||/^WPC/i.test(row.plate||'')?'noplate':'plate')}
const editing=ref(null),editPlate=ref(''),editRoom=ref(''),reason=ref(''),saving=ref(false),audits=ref([]),auditLoading=ref(false)
const canEditPlate=computed(()=>editing.value?.canEditPlate===true)
const vehicleLockHint=computed(()=>editing.value?.outcome==='UNKNOWN'?'请先核实抵扣结果，再处理车牌异常':editing.value?.outcome==='PROCESSING'?'正在处理的记录暂不可修正':'正常成功记录的车牌已锁定，可修改房间号与修正原因')
const verification=ref(null),verificationReason=ref('')
const pulling=ref(false),feishuEnabled=ref(false),lastPull=ref(null)
let reloadTimer
const cloudTime=computed(()=>lastPull.value?.at?new Date(lastPull.value.at).toLocaleTimeString('zh-CN',{hour:'2-digit',minute:'2-digit'}):'')
function onWindowFocus(){load()}
let loadSeq=0,searchTimer
const statusOptions=[{label:'成功',value:'success'},{label:'失败',value:'failed'},{label:'待核实',value:'unknown'}]
const syncOptions=[{label:'已同步',value:'SYNCED'},{label:'待补写',value:'PENDING'},{label:'仅本地',value:'DISABLED'}]
function params(){
  const query=new URLSearchParams({scope:scope.value==='today'?'today':'all',page:String(page.value),pageSize:'12'})
  for(const [key,value]of Object.entries(filters))if(value)query.set(key,value)
  if(scope.value==='anomalies')query.set('anomalies','1')
  return query
}
const exportLink=computed(()=>{Object.values(filters);scope.value;return '/api/records/export?'+params()})
const columns=computed(()=>[
  {title:'登记日期 ↓',key:'time',width:124,ellipsis:{tooltip:true},render:r=>formatRecordTime(r.time)},
  {title:'车牌号',key:'plate',width:150,render:r=>h('div',{},[h('button',{type:'button',class:'plate-copy ledger-sensitive','aria-label':'复制车牌号 '+r.plate,title:'点击复制车牌号',onClick:event=>{event.stopPropagation();copyPlate(r.plate)}},[h(PlateBadge,{plate:r.plate})]),r.issues?.length?h(NTooltip,{}, {trigger:()=>h(NTag,{size:'tiny',type:'warning',style:'margin-left:4px'},()=> '异常'),default:()=>r.issues.map(i=>i.message).join('；')}):null])},
  {title:'房间号',key:'roomNo',width:76,render:r=>h(NButton,{class:'ledger-sensitive',text:true,type:r.roomNo?'primary':'error','aria-label':'修改房间号 '+(r.roomNo||'未填'),onClick:()=>openDetail(r)},()=>r.roomNo||'补填')},
  {title:'登记人',key:'staff',width:76,render:r=>h('span',{class:'ledger-sensitive'},r.staff||'—')},
  {title:'抵扣',key:'status',width:68,render:r=>h(NTag,{size:'small',bordered:false,type:r.outcome==='PROCESSING'?'info':r.outcome==='UNKNOWN'?'warning':r.status===props.labelSuccess?'success':'error'},()=>r.outcome==='UNKNOWN'?'待核实':r.status===props.labelSuccess?'成功':r.status)},
  {title:'台账',key:'feishuState',width:74,render:r=>h(NTag,{size:'small',bordered:false,type:r.feishuState==='SYNCED'?'success':r.feishuState==='PENDING'?'warning':'default'},()=>({SYNCED:'已同步',PENDING:'待补写'}[r.feishuState]||'仅本地'))},
  {title:'操作',key:'actions',width:54,fixed:'right',render:r=>h(NButton,{text:true,type:'primary',onClick:()=>openDetail(r)},()=>r.outcome==='UNKNOWN'?'核实':'详情')}
])
const tableWidth=computed(()=>columns.value.reduce((sum,column)=>sum+column.width,0))
async function load(){
  const seq=++loadSeq;loading.value=true
  try{const r=await api('/api/records?'+params());if(seq!==loadSeq)return;if(!r.ok)throw Error(r.code);rows.value=r.records;total.value=r.total;page.value=r.page;pages.value=r.pages;staff.value=r.staff;summary.value=r.summary;feishuEnabled.value=!!r.feishuEnabled;lastPull.value=r.lastPull||null;failed.value=false}
  catch{if(seq===loadSeq){failed.value=true;rows.value=[]}}
  finally{if(seq===loadSeq)loading.value=false}
}
async function refresh(){if(pulling.value)return;pulling.value=true;try{if(feishuEnabled.value){const r=await postJson('/api/feishu/pull',{});if(!r.ok&&r.code!=='FEISHU_DISABLED')showBanner('warn','飞书更新失败，保留本地台账：'+(r.message||r.code))}await load()}catch(error){showBanner('warn','云端暂时不可用，显示本地台账');await load()}finally{pulling.value=false}}
function apply(){page.value=1;load()}
function setScope(value){scope.value=value;apply()}
function setPage(value){page.value=value;load()}
watch(()=>filters.q,()=>{clearTimeout(searchTimer);searchTimer=setTimeout(apply,300)})
function reset(){Object.assign(filters,{q:'',from:null,to:null,staff:null,status:null,sync:null});apply()}
async function openDetail(row){
  editing.value=row;editMode.value=recordMode(row);editCode.value=editMode.value==='noplate'?row.plate||'':'';editPlate.value=editMode.value==='plate'?row.plate||'':'';editRoom.value=row.roomNo||'';reason.value='';verification.value=null;verificationReason.value='';audits.value=[];auditLoading.value=true
  try{const r=await api('/api/record/audit?localId='+encodeURIComponent(row.localId));if(editing.value?.localId===row.localId)audits.value=r.entries||[]}
  catch{showBanner('err','读取修改历史失败')}
  finally{auditLoading.value=false}
}
async function saveEdit(){
  const row=editing.value;if(!row || saving.value)return
  const plateChanged=canEditPlate.value&&(editedVehicle.value.trim()!==row.plate||editMode.value!==recordMode(row))
  if(plateChanged && editMode.value==='noplate'&&(!editedVehicle.value||editedVehicle.value.length>20)){showBanner('err',CODES.INVALID_CODE);return}
  if(plateChanged && editMode.value==='plate'&&!isValidPlate(editPlate.value)){showBanner('err',CODES.INVALID_PLATE);return}
  if(plateChanged && !reason.value.trim()){showBanner('err','修改车牌需填写修正原因');return}
  saving.value=true
  try{
    const body={localId:row.localId,roomNo:editRoom.value,actor:props.staffName,reason:reason.value.trim()||'修改房间号'}
    if(plateChanged){body.mode=editMode.value;if(editMode.value==='noplate')body.code=editedVehicle.value;else body.plate=editPlate.value}
    const r=await postJson('/api/record/edit',body)
    if(!r.ok)throw Error(CODES[r.code]||r.message||r.code)
    showBanner('ok',r.record.feishuState==='PENDING'?'本地已保存并留痕，飞书待补写':'修改已保存并留痕')
    editing.value=null;await load();emit('changed')
  }catch(error){showBanner('err','修改失败：'+error.message)}finally{saving.value=false}
}
async function verify(){
  if(!editing.value || saving.value)return
  if(!verification.value){showBanner('err','请明确选择已抵扣或未抵扣');return}
  if(!verificationReason.value.trim()){showBanner('err','请填写在停车平台查证的依据');return}
  saving.value=true
  try{
    const r=await postJson('/api/record/verify',{localId:editing.value.localId,outcome:verification.value,reason:verificationReason.value,actor:props.staffName})
    if(!r.ok)throw Error(CODES[r.code]||r.code)
    showBanner('ok','核实结果已保存；本操作没有再次扣券');editing.value=null;await load();emit('changed')
  }catch(error){showBanner('err',error.message)}finally{saving.value=false}
}
function openOperations(tab='summary'){operationsTab.value=tab;operations.value=true}
defineExpose({reload:load,openOperations})
onMounted(()=>{
  load()
  reloadTimer=setInterval(()=>{if(!document.hidden&&!loading.value&&!editing.value)load()},15000)
  window.addEventListener('focus',onWindowFocus)
})
onBeforeUnmount(()=>{
  loadSeq++;clearTimeout(searchTimer);clearInterval(reloadTimer)
  window.removeEventListener('focus',onWindowFocus)
})
</script>

<template>
  <component :is="mobile ? NDrawer : 'section'" class="records-shell"
    v-bind="mobile ? { show, width: '94vw', placement: 'right', displayDirective: 'show', style: 'max-width:960px' } : {}"
    @update:show="emit('update:show', $event)">
    <component :is="mobile ? NDrawerContent : 'div'" class="records-shell-content"
      v-bind="mobile ? { title: '停车台账', closable: true, bodyContentStyle: { height: '100%', padding: '0', overflow: 'hidden' } } : {}">
  <n-card class="rec-card" :class="{ 'ledger-private': !mobile }" :bordered="false"
    aria-label="停车台账，仅鼠标悬浮时显示敏感信息">
    <n-flex justify="space-between" align="center" :wrap="false" class="records-toolbar">
      <n-tabs :value="scope" type="line" size="small" @update:value="setScope"><n-tab name="today">今日</n-tab><n-tab name="all">全部</n-tab><n-tab name="anomalies">异常</n-tab></n-tabs>
      <n-button size="small" :loading="loading||pulling" aria-label="刷新台账" @click="refresh"><template #icon><n-icon><RefreshOutline /></n-icon></template>刷新</n-button>
    </n-flex>
    <n-flex :wrap="false" class="records-search">
      <n-input v-model:value="filters.q" clearable placeholder="搜索车牌、房间号或备注" :input-props="{'aria-label':'搜索台账'}" size="small" />
      <n-button size="small" :type="filtersOpen?'primary':'default'" @click="filtersOpen=!filtersOpen">筛选</n-button>
      <n-button size="small" @click="openOperations()">交班 / 补写</n-button>
    </n-flex>
    <n-text class="records-statistics" depth="3">成功 {{ summary.success||0 }} · 待核实 {{ summary.unknown||0 }} · 待补写 {{ summary.pending||0 }} · 异常 {{ summary.anomalies||0 }}<span v-if="cloudTime"> · 飞书 {{ cloudTime }} 更新</span></n-text>
    <n-alert v-if="failed" type="error">读取失败，请刷新重试。</n-alert>
    <n-data-table flex-height table-layout="fixed" :columns="columns" :data="rows" :loading="loading" :bordered="false" :single-line="false" :scroll-x="tableWidth" :row-key="row=>row.localId" size="small" class="records-table"><template #empty><n-empty description="没有符合条件的记录" /></template></n-data-table>
    <n-flex justify="space-between" align="center" class="records-footer">
      <n-flex :size="8" align="center"><n-text depth="3">共 {{ total }} 条</n-text><n-button tag="a" :href="exportLink" size="tiny" text type="primary">导出</n-button></n-flex>
      <n-pagination :page="page" :page-count="pages" :disabled="loading" simple @update:page="setPage" />
    </n-flex>
  </n-card>
    </component>
  </component>
  <n-drawer v-model:show="filtersOpen" :width="360" placement="left" style="max-width:94vw">
    <n-drawer-content title="台账筛选" closable>
      <n-form label-placement="top" :show-feedback="false" class="filter-form">
        <n-form-item label="开始日期"><n-date-picker v-model:formatted-value="filters.from" type="date" value-format="yyyy-MM-dd" clearable placeholder="开始日期" @update:formatted-value="apply" /></n-form-item>
        <n-form-item label="结束日期"><n-date-picker v-model:formatted-value="filters.to" type="date" value-format="yyyy-MM-dd" clearable placeholder="结束日期" @update:formatted-value="apply" /></n-form-item>
        <n-form-item label="登记人"><n-select v-model:value="filters.staff" :options="staff.map(name=>({label:name,value:name}))" clearable placeholder="全部登记人" @update:value="apply" /></n-form-item>
        <n-form-item label="抵扣状态"><n-select v-model:value="filters.status" :options="statusOptions" clearable placeholder="全部抵扣状态" @update:value="apply" /></n-form-item>
        <n-form-item label="同步状态"><n-select v-model:value="filters.sync" :options="syncOptions" clearable placeholder="全部同步状态" @update:value="apply" /></n-form-item>
      </n-form>
      <template #footer><n-space><n-button @click="reset">重置筛选</n-button><n-button type="primary" @click="filtersOpen=false">完成</n-button></n-space></template>
    </n-drawer-content>
  </n-drawer>
  <n-drawer :show="!!editing" :width="580" placement="left" class="detail-drawer" style="max-width:94vw" :mask-closable="!saving" :close-on-esc="!saving" @update:show="value=>{if(!value&&!saving)editing=null}">
    <n-drawer-content title="登记详情与修正" :closable="!saving">
    <template v-if="editing">
      <n-descriptions :column="2" size="small" bordered label-placement="top">
        <n-descriptions-item label="登记时间">{{ formatRecordTime(editing.time) }}</n-descriptions-item><n-descriptions-item label="登记人">{{ editing.staff }}</n-descriptions-item>
        <n-descriptions-item label="抵扣结果">{{ editing.status }} · {{ editing.duration||'未返回时长' }}</n-descriptions-item><n-descriptions-item label="券数量">{{ editing.couponAmount==null?'历史记录未记录张数':editing.couponAmount+' 张' }}</n-descriptions-item>
      </n-descriptions>
      <n-alert v-if="editing.issues?.length" type="warning" style="margin-top:12px">{{ editing.issues.map(issue=>issue.message).join('；') }}
        <div v-for="issue in editing.issues.filter(i=>i.suggestion)" :key="issue.code"><n-button size="small" :disabled="saving||!canEditPlate" @click="editPlate=issue.suggestion">使用建议值 {{ issue.suggestion }}</n-button></div>
      </n-alert>
      <n-tabs type="line" default-value="edit">
        <n-tab-pane name="edit" tab="修正信息">
          <n-form :show-feedback="false" label-placement="top">
            <n-form-item label="车牌号 / 无牌车编码"><PlateInput v-model="editPlate" v-model:code="editCode" v-model:mode="editMode" :disabled="saving||!canEditPlate" :suggestions="false" :keyboard-z-index="3000" /></n-form-item>
            <n-text v-if="!canEditPlate" depth="3" style="display:block;margin-bottom:12px">{{ vehicleLockHint }}</n-text>
            <n-form-item label="房间号（可留空）"><n-input v-model:value="editRoom" :disabled="saving" :maxlength="20" :input-props="{'aria-label':'修正房间号'}" /></n-form-item>
            <n-form-item label="修正原因（修改车牌必填）"><n-input v-model:value="reason" :disabled="saving" :maxlength="200" placeholder="例如：历史导入时车牌混入多余文字" :input-props="{'aria-label':'修正原因'}" /></n-form-item>
          </n-form>
          <n-text depth="3">原值 {{ editing.plate }} → {{ editedVehicle }}；操作人：{{ staffName||'请先选择登记人' }}。这里只修改台账，不会再次扣券。</n-text>
          <n-flex justify="end" style="margin-top:16px"><n-button @click="editing=null" :disabled="saving">关闭</n-button><n-button type="primary" :loading="saving" :disabled="!staffName||saving" @click="saveEdit">保存修正</n-button></n-flex>
        </n-tab-pane>
        <n-tab-pane v-if="editing.outcome==='UNKNOWN'" name="verify" tab="核实抵扣结果">
          <n-alert type="warning">{{ editing.verificationNote }} 请先在停车平台核对该车该次抵扣记录，再记录查证结果。</n-alert>
          <n-radio-group v-model:value="verification" style="margin:16px 0"><n-space><n-radio value="SUCCESS">确认已抵扣</n-radio><n-radio value="FAILED">确认未抵扣</n-radio></n-space></n-radio-group>
          <n-input v-model:value="verificationReason" type="textarea" :maxlength="300" placeholder="必填：查证时间、平台记录或其他核实依据" />
          <n-button type="primary" style="margin-top:16px" :loading="saving" :disabled="!staffName||!verification" @click="verify">保存查证结果（不扣券）</n-button>
        </n-tab-pane>
        <n-tab-pane name="audit" tab="修改历史">
          <n-spin :show="auditLoading"><n-empty v-if="!audits.length" description="暂无修改历史；升级前记录不补造历史" /><n-timeline v-else><n-timeline-item v-for="entry in audits" :key="entry.id" :title="entry.action+' · '+entry.actor" :time="new Date(entry.at).toLocaleString('zh-CN')"><n-text>{{ entry.reason }}</n-text><div v-if="entry.before">车牌 {{ entry.before.plate }} → {{ entry.after?.plate }}；房间 {{ entry.before.roomNo||'空' }} → {{ entry.after?.roomNo||'空' }}；抵扣 {{ entry.before.status }} → {{ entry.after?.status }}</div></n-timeline-item></n-timeline></n-spin>
        </n-tab-pane>
      </n-tabs>
    </template>
    </n-drawer-content>
  </n-drawer>
  <OperationsModal v-model:show="operations" :initial-tab="operationsTab" :staff-name="staffName" @changed="load();emit('changed')" @inspect="row=>{operations=false;openDetail(row)}" />
</template>

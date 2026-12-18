<script setup>
import { ref,computed,watch,onBeforeUnmount,inject } from 'vue'
import { api,postJson } from '../api'
import { formatRecordTime } from '../time'
const props=defineProps({show:Boolean,initialTab:{type:String,default:'summary'},staffName:{type:String,default:null}})
const emit=defineEmits(['update:show','changed','inspect'])
const showBanner=inject('showBanner')
const tab=ref('summary'),sync=ref({pending:[],unresolved:[]}),health=ref(null),summary=ref(null),loading=ref(false),retrying=ref(false),backingUp=ref(false)
const summaryKey=ref('')
const day=new Date().toLocaleDateString('sv-SE')
const from=ref(day+' 00:00'),to=ref(day+' 23:59'),staff=ref('')
let timer,seq=0
const queueColumns=[{title:'车牌 / 编码',key:'plate',width:130},{title:'状态',key:'state',width:90,render:row=>({PENDING:'待补写',SYNCING:'正在补写',FAILED:'等待重试'}[row.state]||row.state)},{title:'重试次数',key:'attempts',width:85},{title:'最近错误',key:'error',width:230,ellipsis:{tooltip:true}},{title:'下次重试',key:'nextRetryAt',width:170,render:row=>row.nextRetryAt?new Date(row.nextRetryAt).toLocaleString('zh-CN'):'即将重试'}]
const staffColumns=[{title:'登记人',key:'staff'},{title:'登记',key:'total'},{title:'成功',key:'success'},{title:'待补写',key:'pending'},{title:'待核实',key:'unknown'}]
function summaryParams(){const q=new URLSearchParams({scope:'all'});if(from.value)q.set('from',from.value);if(to.value)q.set('to',to.value);if(staff.value)q.set('staff',staff.value);return q}
const exportLink=computed(()=>'/api/records/export?'+summaryParams())
const summaryStale=computed(()=>summaryKey.value!==summaryParams().toString())
async function load(){
  const id=++seq,query=summaryParams().toString();loading.value=true
  try{
    const [state,check,report]=await Promise.all([api('/api/sync/status'),api('/api/health'),api('/api/summary?'+query)])
    if(id!==seq)return
    sync.value=state;health.value=check;summary.value=report.summary;summaryKey.value=query
  }catch(error){if(id===seq)showBanner('err','读取运行状态失败：'+error.message)}finally{if(id===seq)loading.value=false}
}
async function loadSummary(){
  if(from.value&&to.value&&from.value>to.value){showBanner('err','开始时间不能晚于结束时间');return}
  await load()
}
async function retry(){retrying.value=true;try{const r=await postJson('/api/sync',{});showBanner(r.feishuSync?.error?'err':'ok',r.feishuSync?.error||`本次补写成功 ${r.synced||0} 条，失败 ${r.failed||0} 条，剩余 ${r.pending||0} 条`);await load();emit('changed')}catch(error){showBanner('err',error.message)}finally{retrying.value=false}}
async function backup(){backingUp.value=true;try{const r=await postJson('/api/backup',{});showBanner(r.ok?'ok':'err',r.ok?'备份已保存到 data/backups/'+r.file:'备份失败')}catch(error){showBanner('err',error.message)}finally{backingUp.value=false}}
function exportSummary(){
  if(!summary.value || summaryStale.value)return
  const s=summary.value
  const lines=['停车优惠交班摘要',`时间范围：${from.value||'不限'} 至 ${to.value||'不限'}`,`登记人：${staff.value||'全部'}`,`导出人：${props.staffName||'未选择'}`,`登记 ${s.total} 条，成功 ${s.success}，失败 ${s.failed}，待核实 ${s.unknown}`,`待补写 ${s.pending}，异常 ${s.anomalies}`,`已记录用券 ${s.coupons} 张；另有 ${s.unknownCouponRecords} 条成功记录缺少张数，未计入券合计`,'',...s.byStaff.map(r=>`${r.staff}：登记 ${r.total}，成功 ${r.success}，待补写 ${r.pending}，待核实 ${r.unknown}`),`生成时间：${new Date().toLocaleString('zh-CN')}`]
  const url=URL.createObjectURL(new Blob(['\ufeff'+lines.join('\r\n')],{type:'text/plain;charset=utf-8'})),anchor=document.createElement('a');anchor.href=url;anchor.download='停车优惠交班摘要.txt';anchor.click();setTimeout(()=>URL.revokeObjectURL(url),1000)
}
watch(()=>props.show,show=>{clearInterval(timer);if(show){tab.value=props.initialTab;load();timer=setInterval(()=>{if(tab.value==='sync')load()},10000)}else seq++})
onBeforeUnmount(()=>{clearInterval(timer);seq++})
</script>

<template>
  <n-modal :show="show" preset="card" title="交班与补写工作台" class="operations-modal" @update:show="emit('update:show',$event)">
    <n-tabs v-model:value="tab" type="line">
      <n-tab-pane name="summary" tab="交班摘要">
        <n-flex vertical :size="16">
          <n-flex>
            <n-date-picker v-model:formatted-value="from" type="datetime" value-format="yyyy-MM-dd HH:mm" clearable placeholder="班次开始时间" />
            <n-date-picker v-model:formatted-value="to" type="datetime" value-format="yyyy-MM-dd HH:mm" clearable placeholder="班次结束时间" />
            <n-input v-model:value="staff" clearable placeholder="登记人（留空统计全部）" style="max-width:220px" />
            <n-button :loading="loading" @click="loadSummary">生成摘要</n-button>
          </n-flex>
          <template v-if="summary">
            <n-alert v-if="summaryStale" type="warning">统计条件已改变，请点击“生成摘要”更新后再导出。</n-alert>
            <n-grid :cols="3" :x-gap="12" :y-gap="12"><n-grid-item><n-statistic label="登记总数" :value="summary.total" /></n-grid-item><n-grid-item><n-statistic label="成功" :value="summary.success" /></n-grid-item><n-grid-item><n-statistic label="已记录用券张数" :value="summary.coupons" /></n-grid-item><n-grid-item><n-statistic label="待补写" :value="summary.pending" /></n-grid-item><n-grid-item><n-statistic label="待核实" :value="summary.unknown" /></n-grid-item><n-grid-item><n-statistic label="异常记录" :value="summary.anomalies" /></n-grid-item></n-grid>
            <n-alert v-if="summary.unknownCouponRecords" type="info">{{ summary.unknownCouponRecords }} 条历史成功记录没有保存张数，未计入用券合计。</n-alert>
            <n-data-table :columns="staffColumns" :data="summary.byStaff" size="small" :scroll-x="420" :max-height="260" />
            <n-flex><n-button type="primary" :disabled="summaryStale||loading" @click="exportSummary">导出交班摘要</n-button><n-button tag="a" :href="exportLink" :disabled="summaryStale||loading">导出对应台账 CSV</n-button></n-flex>
          </template>
        </n-flex>
      </n-tab-pane>
      <n-tab-pane name="sync" :tab="`补写与核实（${sync.pending.length+sync.unresolved.length}）`">
        <n-flex vertical :size="16">
          <n-alert :type="sync.pending.length?'warning':'success'">{{ sync.running?'正在补写…':`待补写 ${sync.pending.length} 条，已同步台账 ${sync.completed||0} 条。` }} 自动重试采用递增间隔，最长一小时。这里只补写台账，不会再次扣券。</n-alert>
          <n-alert v-if="sync.enabled" :type="sync.feishuSync?.error?'warning':'info'">
            自动分表已启用 · 当前：{{ sync.feishuSync?.activeTable||'原始台账' }} · 共 {{ sync.feishuSync?.tableCount||1 }} 张表。
            {{ sync.feishuSync?.message||'记录数达到飞书上限后，自动建立新表继续补写；旧表与本地历史保留。' }}
            <template v-if="sync.feishuSync?.blocked">自动补写将在 {{ new Date(sync.feishuSync.retryAt).toLocaleTimeString('zh-CN') }} 后重试，也可处理后立即重试。</template>
          </n-alert>
          <n-flex><n-button type="primary" :loading="retrying||sync.running" :disabled="!sync.enabled||!sync.pending.length" @click="retry">立即重试补写</n-button><n-button :loading="loading" @click="load">刷新状态</n-button></n-flex>
          <n-alert v-if="!sync.enabled" type="info">飞书尚未配置完整，补写队列会保留；完成设置后可重试。</n-alert>
          <n-data-table :columns="queueColumns" :data="sync.pending" size="small" :scroll-x="710" :max-height="260"><template #empty><n-empty description="没有待补写记录" /></template></n-data-table>
          <n-divider title-placement="left">抵扣结果待核实</n-divider>
          <n-empty v-if="!sync.unresolved.length" description="没有待核实的抵扣结果" />
          <n-list v-else bordered><n-list-item v-for="row in sync.unresolved" :key="row.localId"><n-thing :title="row.plate+' · '+formatRecordTime(row.time)" :description="row.verificationNote||'需要核对停车平台记录'"><template #action><n-button size="small" type="warning" @click="emit('inspect',row)">查看并核实</n-button></template></n-thing></n-list-item></n-list>
        </n-flex>
      </n-tab-pane>
      <n-tab-pane name="health" tab="运行与备份">
        <n-descriptions v-if="health" :column="1" bordered label-placement="left"><n-descriptions-item label="本地存储">{{ health.storage }} · {{ health.ok?'完整性检查正常':'需要检查' }}</n-descriptions-item><n-descriptions-item label="主台账记录">{{ health.records }} 条</n-descriptions-item><n-descriptions-item label="科拓凭证">{{ health.keytopConfigured?'已配置（不代表登录已验证）':'未配置' }}</n-descriptions-item><n-descriptions-item label="飞书凭证">{{ health.feishuConfigured?'已配置（不代表连接已验证）':'未配置' }}</n-descriptions-item></n-descriptions>
        <n-alert type="info" style="margin:16px 0">主数据在 data/ledger.sqlite；原 CSV 保留为升级前档案，新数据请从台账导出。备份保存在 data/backups，运行时每小时检查并创建当日备份。</n-alert>
        <n-button :loading="backingUp" @click="backup">立即备份数据库</n-button>
      </n-tab-pane>
    </n-tabs>
  </n-modal>
</template>

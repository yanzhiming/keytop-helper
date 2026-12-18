<script setup>
import { ref, reactive, watch } from 'vue'
import { CloseOutline } from '@vicons/ionicons5'
import { api, postJson, CODES } from '../api'
import SettingsBackup from './SettingsBackup.vue'
import SettingsConfigShare from './SettingsConfigShare.vue'
import SettingsAbout from './SettingsAbout.vue'
import AppUpdatePanel from './AppUpdatePanel.vue'
import { androidApp } from '../android'
const props = defineProps({ show: Boolean, initialTab: String, scanRequest: Number })
const emit = defineEmits(['update:show', 'saved'])
const staffList=ref([]),staffNew=ref(''),username=ref(''),password=ref(''),title=ref('科拓酒店停车台账助手')
const pwdPlaceholder=ref('密码'),secretPlaceholder=ref('App Secret'),link=ref(''),tab=ref('general')
const handledScan=ref(0)
const backupBusy=ref(false),shareBusy=ref(false),configured=ref(false)
const saving=ref(false),testing=ref(false),msg=ref(''),msgKind=ref('info'),fsState=ref('')
const keytop=reactive({baseUrl:'https://kos.keytop.cn',couponId:null,stcLotId:'',couponName:'停车抵扣券',timeoutSec:20,inventoryWarnBelow:10})
const fs=reactive({enabled:true,appId:'',appSecret:'',appToken:'',tableId:''})
const fieldLabels={roomNo:'房间号',plate:'车牌号',date:'登记日期',staff:'登记人',coupon:'抵扣券',money:'抵扣金额',duration:'抵扣时长',status:'状态',remark:'备注'}
const fieldMap=reactive({...fieldLabels})
function setMsg(kind,text){msgKind.value=kind;msg.value=text}
async function openSettings(){
  setMsg('info','');password.value='';link.value='';fs.appSecret=''
  try{
    const r=await api('/api/settings');if(!r.ok)throw Error('读取设置失败')
    configured.value=!!r.configured;staffList.value=[...(r.staff||[])];username.value=r.username||'';title.value=r.title||'科拓酒店停车台账助手'
    pwdPlaceholder.value=r.hasPassword?'已保存，留空则不修改':'密码'
    Object.assign(keytop,r.keytop||{});keytop.couponId=Number(keytop.couponId)||null;keytop.stcLotId=String(keytop.stcLotId??'')
    const f=r.feishu||{};Object.assign(fs,{enabled:f.enabledFlag??true,appId:f.appId||'',appSecret:'',appToken:f.appToken||'',tableId:f.tableId||''})
    secretPlaceholder.value=f.hasSecret?'已保存，留空则不修改':'App Secret'
    Object.assign(fieldMap,fieldLabels,f.fieldMap||{})
    fsState.value=f.enabled?'已连接，后台每分钟更新台账':'填写连接信息后可测试连接'
  }catch(e){setMsg('error',e.message||'读取设置失败')}
}
watch(()=>props.show,show=>{if(show){tab.value=props.initialTab||'general';openSettings()}})
watch(()=>props.scanRequest,()=>{if(props.show)tab.value='share'})
function addStaff(){const name=staffNew.value.trim();if(!name)return;if(staffList.value.includes(name)){setMsg('error','该登记人已存在');return};staffList.value.push(name);staffNew.value='';setMsg('info','')}
function onLink(){const b=link.value.match(/\/base\/([A-Za-z0-9]+)/),t=link.value.match(/[?&]table=(tbl[A-Za-z0-9]+)/);if(b)fs.appToken=b[1];if(t)fs.tableId=t[1]}
function feishuInput(){return {...fs,appId:fs.appId.trim(),appToken:fs.appToken.trim(),tableId:fs.tableId.trim(),fieldMap:{...fieldMap}}}
async function testFeishu(){testing.value=true;fsState.value='测试中…';try{const r=await postJson('/api/feishu/test',feishuInput());fsState.value=r.ok?(r.missing?.length?'连接成功，表中缺少字段：'+r.missing.join('、'):'连接成功，字段齐全'):'连接失败：'+(r.message||'请填写完整的连接信息')}catch{fsState.value='测试失败，请检查本地服务'}finally{testing.value=false}}
async function save(){
  if(!staffList.value.length){tab.value='general';setMsg('error','请至少保留一位登记人');return}
  if(!keytop.couponId||!keytop.stcLotId.trim()){tab.value='parking';setMsg('error','请填写停车场编号和抵扣券编号');return}
  if(Object.values(fieldMap).some(value=>!value.trim())){tab.value='feishu';setMsg('error','字段名称不能为空');return}
  saving.value=true;setMsg('info','')
  try{
    const r=await postJson('/api/settings',{staff:staffList.value,title:title.value.trim(),username:username.value.trim(),password:password.value,keytop:{...keytop},feishu:feishuInput()})
    if(!r.ok)throw Error(r.message||CODES[r.code]||r.code)
    emit('update:show',false);emit('saved')
  }catch(e){setMsg('error',e.message||'保存失败')}finally{saving.value=false}
}
</script>

<template>
  <n-modal :show="show" preset="card" style="width:620px;max-width:94vw;max-height:90dvh"
    :auto-focus="false"
    :content-style="{maxHeight:'75dvh',overflowY:'auto',padding:'12px 20px 20px'}" :bordered="false"
    :mask-closable="!saving&&!backupBusy&&!shareBusy" :closable="false" :close-on-esc="!saving&&!backupBusy&&!shareBusy" @update:show="value=>emit('update:show',value)">
    <n-tabs v-model:value="tab" type="line" animated center-active-tab class="settings-tabs">
      <template #suffix>
        <n-button quaternary circle size="small" aria-label="关闭设置" :disabled="saving||backupBusy||shareBusy" @click="emit('update:show', false)">
          <template #icon><n-icon><CloseOutline /></n-icon></template>
        </n-button>
      </template>
      <n-tab-pane name="general" tab="基本设置">
        <n-form label-placement="top" :show-feedback="false" class="settings-form">
          <n-form-item label="页面标题"><n-input v-model:value="title" :maxlength="40" :input-props="{'aria-label':'页面标题'}" /></n-form-item>
          <n-form-item label="登记人">
            <n-space vertical style="width:100%">
              <n-space><n-tag v-for="(name,i) in staffList" :key="name" closable round type="info" @close="staffList.splice(i,1)">{{ name }}</n-tag></n-space>
              <n-input-group class="staff-add"><n-input v-model:value="staffNew" placeholder="输入姓名后添加" :maxlength="12" @keydown.enter.prevent="addStaff" /><n-button type="primary" ghost @click="addStaff">添加</n-button></n-input-group>
            </n-space>
          </n-form-item>
          <n-button v-if="androidApp" @click="androidApp.showMenu()" style="margin-top:16px">应用信息与更新</n-button>
        </n-form>
      </n-tab-pane>
      <n-tab-pane name="parking" tab="停车平台">
        <n-form label-placement="top" :show-feedback="false" class="settings-form">
          <n-form-item label="平台接口地址"><n-input v-model:value="keytop.baseUrl" placeholder="https://kos.keytop.cn" :input-props="{'aria-label':'平台接口地址'}" /></n-form-item>
          <div class="settings-grid">
            <n-form-item label="科拓账号"><n-input v-model:value="username" placeholder="手机号或账号" :input-props="{autocomplete:'off','aria-label':'科拓账号'}" /></n-form-item>
            <n-form-item label="科拓密码"><n-input v-model:value="password" type="password" show-password-on="click" :placeholder="pwdPlaceholder" :input-props="{autocomplete:'new-password','aria-label':'科拓密码'}" /></n-form-item>
            <n-form-item label="停车场编号"><n-input v-model:value="keytop.stcLotId" placeholder="stcLotId" :input-props="{'aria-label':'停车场编号'}" /></n-form-item>
            <n-form-item label="抵扣券编号"><n-input-number v-model:value="keytop.couponId" :min="1" :precision="0" :show-button="false" placeholder="couponId" :input-props="{'aria-label':'抵扣券编号'}" /></n-form-item>
            <n-form-item label="抵扣券名称"><n-input v-model:value="keytop.couponName" :maxlength="80" :input-props="{'aria-label':'抵扣券名称'}" /></n-form-item>
            <n-form-item label="低库存提醒（张）"><n-input-number v-model:value="keytop.inventoryWarnBelow" :min="0" :precision="0" :input-props="{'aria-label':'低库存提醒'}" /></n-form-item>
            <n-form-item label="请求超时（秒）"><n-input-number v-model:value="keytop.timeoutSec" :min="1" :max="120" :precision="0" :input-props="{'aria-label':'请求超时'}" /></n-form-item>
          </div>
          <n-text depth="3">密码留空则保持原值。券时长和库存由停车平台实时读取。</n-text>
        </n-form>
      </n-tab-pane>
      <n-tab-pane name="feishu" tab="飞书台账">
        <n-alert type="info" style="margin-bottom:16px">容量满时自动创建分表并继续同步，原表保留。飞书应用需具备创建数据表及字段的权限；建表失败时先保存在本地，并在顶部通知中提示。</n-alert>
        <n-space vertical :size="16">
          <n-switch v-model:value="fs.enabled"><template #checked>启用飞书同步</template><template #unchecked>停用飞书同步</template></n-switch>
          <n-form label-placement="top" :show-feedback="false" class="settings-form">
            <div class="settings-grid">
              <n-form-item label="App ID"><n-input v-model:value="fs.appId" placeholder="cli_ 开头" /></n-form-item>
              <n-form-item label="App Secret"><n-input v-model:value="fs.appSecret" type="password" show-password-on="click" :placeholder="secretPlaceholder" :input-props="{autocomplete:'new-password'}" /></n-form-item>
            </div>
            <n-form-item label="多维表格链接（可自动识别）"><n-input v-model:value="link" placeholder="粘贴飞书多维表格链接" @input="onLink" /></n-form-item>
            <div class="settings-grid">
              <n-form-item label="appToken"><n-input v-model:value="fs.appToken" placeholder="多维表格 appToken" /></n-form-item>
              <n-form-item label="tableId"><n-input v-model:value="fs.tableId" placeholder="数据表 tableId" /></n-form-item>
            </div>
          </n-form>
          <n-space align="center"><n-button :loading="testing" @click="testFeishu">测试连接</n-button><n-text depth="3">{{ fsState }}</n-text></n-space>
          <n-collapse><n-collapse-item title="表格字段对应" name="fields"><div class="settings-grid"><n-form-item v-for="(label,key) in fieldLabels" :key="key" :label="label"><n-input v-model:value="fieldMap[key]" :placeholder="label" /></n-form-item></div></n-collapse-item></n-collapse>
          <n-text depth="3">按登记日期倒序显示；启动时和后台每分钟更新，刷新按钮也会读取飞书最新数据。历史记录不设保留期限。</n-text>
        </n-space>
      </n-tab-pane>
      <n-tab-pane name="share" :tab="androidApp?'扫码配置':'配置分享'"><SettingsConfigShare :active="show&&tab==='share'" :configured="configured" :scan-request="scanRequest>handledScan?scanRequest:0" @scan-started="handledScan=scanRequest" @busy="shareBusy=$event" @imported="openSettings();emit('saved')" /></n-tab-pane>
      <n-tab-pane name="backup" tab="备份恢复"><SettingsBackup @busy="backupBusy=$event" @restored="openSettings();emit('saved')" /></n-tab-pane>
      <n-tab-pane name="about" tab="关于应用"><SettingsAbout :active="show&&tab==='about'" /><AppUpdatePanel /></n-tab-pane>
    </n-tabs>
    <n-alert v-if="msg" :type="msgKind" style="margin-top:12px">{{ msg }}</n-alert>
    <template #footer><n-flex justify="end"><n-button :disabled="saving||backupBusy||shareBusy" @click="emit('update:show',false)">取消</n-button><n-button v-if="tab!=='share'&&tab!=='about'" type="primary" :loading="saving" :disabled="backupBusy||shareBusy" @click="save">保存</n-button></n-flex></template>
  </n-modal>
</template>

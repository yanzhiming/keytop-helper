<script setup>
import { ref, reactive, computed, provide, watch, onMounted, onBeforeUnmount } from 'vue'
import { useNotification } from 'naive-ui'
import AppHeader from './components/AppHeader.vue'
import RegisterForm from './components/RegisterForm.vue'
import RecordsPanel from './components/RecordsPanel.vue'
import SettingsModal from './components/SettingsModal.vue'
import AppDownloadModal from './components/AppDownloadModal.vue'
import AppUpdateNotice from './components/AppUpdateNotice.vue'
import { useAppUpdates } from './composables/useAppUpdates'
import { api } from './api'
import { androidApp } from './android'

const config = reactive({ title: '科拓酒店停车台账助手', staff: [], labels: {}, configured: false })
const status = reactive({ pending: 0, unresolved: 0, syncing: false, feishuEnabled: false, feishuSync: null })
const appUpdates=useAppUpdates()
provide('appUpdates',appUpdates)
watch(()=>status.version,value=>{if(value)appUpdates.state.currentVersion=value})
const settingsVisible = ref(false)
const downloadVisible = ref(false)
const settingsTab = ref('general')
const scanRequest = ref(0)
function openConfigScanner(){settingsTab.value='share';settingsVisible.value=true;scanRequest.value++}
const configLoaded=ref(false)
const canUseApp=computed(()=>configLoaded.value&&config.configured)
const requiresSetup=computed(()=>configLoaded.value&&!config.configured&&!settingsVisible.value)
const recordsRef = ref(null)
const mobileQuery = window.matchMedia('(max-width: 1000px)')
const mobile = ref(mobileQuery.matches)
const ledgerVisible = ref(false)
function onBreakpoint(event) { mobile.value = event.matches; ledgerVisible.value = false }
const staffName = ref(null)
let statusTimer
const notifications = useNotification()
let notice
function clearBanner() { notice?.destroy(); notice = null }
function showBanner(kind, text) {
  clearBanner()
  notice = notifications.create({
    type: { ok: 'success', err: 'error', warn: 'warning' }[kind] || 'info',
    content: text,
    duration: kind === 'err' ? 8000 : 6000,
    keepAliveOnHover: true,
    meta: new Date().toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })
  })
}
provide('showBanner', showBanner)
provide('clearBanner', clearBanner)
const networkDown = ref(!navigator.onLine)
const networkMsg = ref(navigator.onLine ? '' : '设备网络已断开，科拓与飞书接口暂不可用')
function netFail(text) { networkDown.value = true; networkMsg.value = text }
function netOk() { if (navigator.onLine) { networkDown.value = false; networkMsg.value = '' } }
function onOffline() { netFail('设备网络已断开，科拓与飞书接口暂不可用') }
function onOnline() { netOk(); refreshStatus() }
function onNetError() { netFail('网络或接口异常，科拓与飞书接口暂不可用，请稍后重试') }
watch(() => config.staff, list => {
  const last = localStorage.getItem('lastStaff')
  if (last && list.includes(last)) staffName.value = last
  else if (!list.includes(staffName.value)) staffName.value = list[0] || null
})
async function loadStatus() { Object.assign(status, await api('/api/status')); netOk() }
function refreshStatus() { loadStatus().catch(() => {}) }
async function loadConfig() {
  const c = await api('/api/config')
  if (c.ok) { Object.assign(config, c);document.title=c.title||'科拓酒店停车台账助手';configLoaded.value=true;if(!c.configured)ledgerVisible.value=false }
  await loadStatus()
}
function onDone() {
  recordsRef.value?.reload()
  loadStatus().catch(() => {})
}
async function onSettingsSaved() {
  try { await loadConfig(); onDone(); showBanner('ok', '设置已保存') }
  catch { showBanner('err', '读取设置失败，请刷新页面') }
}
onMounted(() => { mobileQuery.addEventListener('change', onBreakpoint);window.addEventListener('online',onOnline);window.addEventListener('offline',onOffline);window.addEventListener('app-network-error',onNetError);loadConfig().catch(() => { netFail('无法连接本地服务，请检查网络后刷新页面'); showBanner('err', '连接本地服务失败，请刷新页面') }); statusTimer=setInterval(()=>loadStatus().catch(()=>{}),10000) })
onBeforeUnmount(() => { mobileQuery.removeEventListener('change', onBreakpoint);window.removeEventListener('online',onOnline);window.removeEventListener('offline',onOffline);window.removeEventListener('app-network-error',onNetError);clearBanner();clearInterval(statusTimer) })
</script>

<template>
  <div class="app">
    <AppHeader
      :title="config.title" :staff="config.staff" v-model:staff-name="staffName"
      :mobile="mobile" :ready="canUseApp" :ledger-open="ledgerVisible" @open-ledger="ledgerVisible = true"
      :pending="status.pending" :unresolved="status.unresolved" :syncing="status.syncing" :feishu-sync="status.feishuSync||{}"
      @download-app="downloadVisible=true" @scan-config="openConfigScanner" @open-settings="settingsTab='general';settingsVisible = true" @refresh-status="refreshStatus"
      @open-tasks="recordsRef?.openOperations('sync')"
    />
    <AppUpdateNotice />
    <div class="status-area" v-if="networkDown">
      <n-alert type="warning" :closable="false" title="网络连接异常">{{ networkMsg }}</n-alert>
    </div>
    <n-modal :show="requiresSetup" preset="dialog" type="warning" title="请先完成首次配置"
      content="请先配置科拓账号、停车场、抵扣券及登记人。完成配置前，台账和登记功能暂不可用。"
      positive-text="立即配置" :closable="false" :mask-closable="false" :close-on-esc="false"
      :negative-text="androidApp ? '扫码配置' : undefined" @negative-click="openConfigScanner"
      @positive-click="settingsTab='general';settingsVisible=true" />
    <main :class="{'setup-locked':!canUseApp}" :inert="canUseApp?undefined:''" :aria-disabled="!canUseApp">
      <RecordsPanel ref="recordsRef" :mobile="mobile" v-model:show="ledgerVisible" :staff-name="staffName" @changed="onDone" :label-success="config.labels.success || '成功'" />
      <RegisterForm :staff-name="staffName" @done="onDone" />
    </main>
    <AppDownloadModal v-if="!androidApp" v-model:show="downloadVisible" />
    <SettingsModal v-model:show="settingsVisible" :initial-tab="settingsTab" :scan-request="scanRequest" @saved="onSettingsSaved" />
  </div>
</template>

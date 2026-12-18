<script setup>
import { computed, ref, watch } from 'vue'
import { SettingsOutline, PersonOutline, NotificationsOutline, ListOutline, ScanOutline, DownloadOutline } from '@vicons/ionicons5'
import { androidApp } from '../android'

const props = defineProps({
  title: { type: String, default: '科拓酒店停车台账助手' },
  staff: { type: Array, default: () => [] },
  staffName: { type: String, default: null },
  pending: { type: Number, default: 0 },
  unresolved: { type: Number, default: 0 },
  syncing: { type: Boolean, default: false },
  feishuSync: {type:Object,default:()=>({})},
  ready: {type:Boolean,default:true},
  mobile: Boolean,
  ledgerOpen: Boolean
})
const emit = defineEmits(['open-settings', 'update:staffName', 'open-tasks', 'refresh-status', 'open-ledger', 'scan-config', 'download-app'])
const notificationsOpen = ref(false)
const notificationCount = computed(() => props.pending + props.unresolved + (props.feishuSync?.error ? 1 : 0))
const popoverStyle = computed(() => props.mobile
  ? 'width: min(330px, calc(100vw - 72px)); max-height: 65dvh; overflow-y: auto'
  : 'width: min(330px, calc(100vw - 32px)); max-height: 65dvh; overflow-y: auto')
watch(notificationsOpen, (open) => { if (open) emit('refresh-status') })
function openTasks() {
  notificationsOpen.value = false
  emit('open-tasks')
}

const staffOptions = computed(() => props.staff.map((n) => ({ label: n, value: n })))

function onStaffChange(v) {
  emit('update:staffName', v)
  if (v) localStorage.setItem('lastStaff', v)
}
</script>

<template>
  <header :class="{'android-header':androidApp}">
    <div class="app-brand">
      <button v-if="mobile" type="button" class="app-logo-button" aria-label="打开设置" @click="emit('open-settings')">
        <img class="app-logo" src="/app-icon.png" alt="" width="28" height="28" />
      </button>
      <img v-else class="app-logo" src="/app-icon.png" alt="" width="28" height="28" />
      <h1 v-if="!androidApp && !mobile">{{ title }}</h1>
    </div>
    <div class="head-right">
      <n-button v-if="!androidApp" size="small" type="primary" secondary :circle="mobile" aria-label="下载 App" @click="emit('download-app')">
        <template #icon><n-icon><DownloadOutline /></n-icon></template><template v-if="!mobile">下载 App</template>
      </n-button>
      <n-button v-if="androidApp" size="small" type="primary" secondary aria-label="扫码配置" @click="emit('scan-config')">
        <template #icon><n-icon><ScanOutline /></n-icon></template>扫码配置
      </n-button>
      <n-icon class="staff-icon"><PersonOutline /></n-icon>
      <n-select
        class="staff-select"
        size="small"
        :disabled="!ready"
        :value="staffName"
        :options="staffOptions"
        placeholder="请选择登记人"
        @update:value="onStaffChange"
      />
      <n-button v-if="mobile" :disabled="!ready" size="small" quaternary circle aria-label="打开停车台账" :aria-expanded="ledgerOpen" @click="emit('open-ledger')">
        <template #icon><n-icon><ListOutline /></n-icon></template>
      </n-button>
      <n-popover :disabled="!ready" v-model:show="notificationsOpen" trigger="click" placement="bottom-end" :show-arrow="false" :style="popoverStyle">
        <template #trigger>
          <n-badge :value="notificationCount" :max="99" :show-zero="false" :type="unresolved || feishuSync?.error ? 'error' : 'warning'">
            <n-button :disabled="!ready" size="small" quaternary circle :aria-label="`通知，待补写 ${pending} 条，待核实 ${unresolved} 条${feishuSync?.error ? '，飞书分表需要处理' : ''}`" :aria-expanded="notificationsOpen" aria-haspopup="dialog">
              <template #icon><n-icon><NotificationsOutline /></n-icon></template>
            </n-button>
          </n-badge>
        </template>
        <div class="notification-menu" role="dialog" aria-label="待处理通知">
          <n-flex justify="space-between" align="center">
            <n-text strong>通知</n-text>
            <n-text depth="3" style="font-size:12px">{{ notificationCount ? `${notificationCount} 项待处理` : '全部处理完成' }}</n-text>
          </n-flex>
          <n-empty v-if="!notificationCount&&!feishuSync?.message" description="暂无待处理通知" size="small" style="padding:20px 0 8px" />
          <n-list v-else>
            <n-list-item v-if="feishuSync?.message">
              <n-thing :title="feishuSync.error ? '飞书分表需要处理' : '台账已自动分表'" :description="feishuSync.message">
                <template #action><n-button size="small" @click="openTasks">查看同步状态</n-button></template>
              </n-thing>
            </n-list-item>
            <n-list-item v-if="pending">
              <n-thing title="待补写台账" :description="feishuSync?.blocked ? '云端补写暂缓，本地可继续录入车辆。' : syncing ? '正在后台补写，可继续录入车辆。' : '后台会自动补写，不影响车辆抵扣。'">
                <template #header-extra><n-tag size="small" type="warning" :bordered="false">{{ pending }} 条</n-tag></template>
                <template #action><n-button size="small" @click="openTasks">查看补写</n-button></template>
              </n-thing>
            </n-list-item>
            <n-list-item v-if="unresolved">
              <n-thing title="待核实抵扣" description="请核对停车平台结果，确认前避免再次抵扣。">
                <template #header-extra><n-tag size="small" type="error" :bordered="false">{{ unresolved }} 条</n-tag></template>
                <template #action><n-button size="small" type="warning" secondary @click="openTasks">查看待核实</n-button></template>
              </n-thing>
            </n-list-item>
          </n-list>
        </div>
      </n-popover>
      <n-tooltip v-if="!mobile" trigger="hover">
        <template #trigger>
          <n-button size="small" quaternary circle aria-label="打开设置" @click="emit('open-settings')">
            <template #icon>
              <n-icon><SettingsOutline /></n-icon>
            </template>
          </n-button>
        </template>
        设置
      </n-tooltip>
    </div>
  </header>
</template>

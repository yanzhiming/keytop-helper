<script setup>
import { inject, computed } from 'vue'
const updates=inject('appUpdates')
const platformName=computed(()=>({windows:'Windows',darwin:'macOS',linux:'Linux',android:'Android'}[updates.state.platform]||''))
</script>
<template>
 <n-flex vertical :size="12" style="margin-top:20px">
  <n-text strong>版本与更新</n-text>
  <n-text>当前版本：{{ updates.state.currentVersion||'读取中…' }}<template v-if="platformName"> · {{ platformName }} {{ updates.state.arch==='arm64'?'ARM64':'x86_64' }}</template></n-text>
  <n-flex align="center" :size="8">
   <n-button :loading="updates.checking.value" @click="updates.check(true)">检查更新</n-button>
   <n-tag v-if="updates.state.available" type="warning" :bordered="false">发现新版本 v{{ updates.state.latestVersion }}</n-tag>
   <n-text v-else-if="updates.state.latestVersion&&!updates.error.value" depth="3">{{ updates.state.supported?'已是最新正式版本':'最新发布暂无当前平台安装包' }}</n-text>
  </n-flex>
  <n-flex v-if="updates.state.available" :size="8">
   <n-button v-if="updates.canNativeUpdate" type="primary" @click="updates.openAndroidUpdate">下载更新</n-button>
   <n-button v-else type="primary" tag="a" :href="updates.state.downloadUrl" target="_blank" rel="noopener noreferrer">下载当前平台新版</n-button>
   <n-button tag="a" :href="updates.state.releaseUrl" target="_blank" rel="noopener noreferrer">更新说明</n-button>
  </n-flex>
  <n-alert v-if="updates.error.value" type="warning">{{ updates.error.value }}</n-alert>
  <n-text depth="3">启动后自动检查，每 6 小时再次检查；仅提醒，不会自动安装。<template v-if="updates.state.platform==='windows'">Windows 安装版的自动更新设置仍由控制窗口管理。</template></n-text>
 </n-flex>
</template>

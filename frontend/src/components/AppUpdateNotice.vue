<script setup>
import { inject, computed, ref } from 'vue'
const updates=inject('appUpdates')
const dismissed=ref(sessionStorage.getItem('keytop-update-dismissed')||'')
const visible=computed(()=>updates.state.available&&updates.state.latestVersion!==dismissed.value)
function dismiss(){dismissed.value=updates.state.latestVersion;sessionStorage.setItem('keytop-update-dismissed',dismissed.value)}
const platformName=computed(()=>({windows:'Windows',darwin:'macOS',linux:'Linux',android:'Android'}[updates.state.platform]||'当前平台'))
</script>
<template>
 <div v-if="visible" class="app-update-notice">
  <n-alert type="info" :title="`发现新版本 v${updates.state.latestVersion}`" closable @close="dismiss">
   <n-flex align="center" justify="space-between" :size="8">
    <n-text>当前 v{{ updates.state.currentVersion }} · {{ platformName }} {{ updates.state.arch==='arm64'?'ARM64':'x86_64' }}</n-text>
    <n-space :size="8">
     <n-button v-if="updates.canNativeUpdate" size="small" type="primary" @click="updates.openAndroidUpdate">下载更新</n-button>
     <n-button v-else size="small" type="primary" tag="a" :href="updates.state.downloadUrl" target="_blank" rel="noopener noreferrer">下载新版</n-button>
     <n-button size="small" tag="a" :href="updates.state.releaseUrl" target="_blank" rel="noopener noreferrer">更新说明</n-button>
    </n-space>
   </n-flex>
  </n-alert>
 </div>
</template>
<style scoped>
.app-update-notice{flex-shrink:0;padding:8px 16px 0;max-height:30dvh;overflow-y:auto}
@media(max-width:520px){.app-update-notice{padding:8px 12px 0}}
</style>

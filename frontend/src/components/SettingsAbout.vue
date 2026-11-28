<script setup>
import { ref, watch } from 'vue'
import { api } from '../api'
const props = defineProps({ active: Boolean })
const status = ref(null), error = ref('')
watch(() => props.active, async active => {
  if (!active || status.value) return
  try {
    const r = await api('/api/status')
    if (r.ok) status.value = r
    else error.value = '读取状态失败'
  } catch (e) { error.value = e.message || '读取状态失败' }
}, { immediate: true })
</script>
<template>
 <n-flex vertical :size="16">
  <n-descriptions label-placement="left" size="small" :column="1" bordered>
   <n-descriptions-item label="应用名称">科拓酒店停车台账助手</n-descriptions-item>
   <n-descriptions-item label="当前版本">{{ status?.version || '读取中…' }}</n-descriptions-item>
   <n-descriptions-item label="运行环境">{{ status ? (status.backend === 'go' ? 'Go 本地服务' : status.backend) + ' · ' + (status.storage || '') + ' 存储' : '读取中…' }}</n-descriptions-item>
   <n-descriptions-item label="作者"><a href="mailto:yan@zhiming.xyz">Siem</a>（yan@zhiming.xyz）</n-descriptions-item>
   <n-descriptions-item label="项目地址"><a href="https://cnb.cool/yanzhiming/keytop-helper" target="_blank" rel="noreferrer">cnb.cool/yanzhiming/keytop-helper</a></n-descriptions-item>
  </n-descriptions>
  <n-text depth="3">面向酒店前台的停车抵扣登记台账：登记住客车牌后通过科拓平台发放停车券并记入台账。数据保存在本机 data/ledger.sqlite，不上传第三方；支持飞书多维表格同步、备份恢复、配置分享与桌面隐私模式。</n-text>
  <n-alert v-if="error" type="error">{{ error }}</n-alert>
 </n-flex>
</template>

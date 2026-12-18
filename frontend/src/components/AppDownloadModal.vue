<script setup>
const props=defineProps({show:Boolean})
const emit=defineEmits(['update:show'])
const downloadUrl='https://kthelper.atour.life/'
</script>
<template>
 <n-modal :show="props.show" preset="card" title="下载 App" style="width:420px;max-width:94vw;max-height:90dvh" :content-style="{maxHeight:'70dvh',overflowY:'auto'}" :bordered="false" :auto-focus="false" @update:show="value=>emit('update:show',value)">
  <n-flex vertical align="center" :size="16">
   <n-text>使用手机扫描二维码，打开客户端下载页面。</n-text>
   <div class="app-download-qr" role="img" aria-label="客户端下载二维码"><n-qr-code type="svg" :value="downloadUrl" :size="200" :padding="0" error-correction-level="M" color="#000000" background-color="#ffffff" /></div>
   <n-a :href="downloadUrl" target="_blank" rel="noopener noreferrer" class="selectable">{{ downloadUrl }}</n-a>
   <n-alert type="info">安装安卓 App 后，点击顶部“扫码配置”，即可导入电脑端分享的停车平台与飞书台账信息。</n-alert>
   <n-button tag="a" :href="downloadUrl" target="_blank" rel="noopener noreferrer" type="primary" block>打开下载页面</n-button>
  </n-flex>
 </n-modal>
</template>
<style scoped>
.app-download-qr{background:#fff;padding:20px;border-radius:8px;flex-shrink:0}
</style>

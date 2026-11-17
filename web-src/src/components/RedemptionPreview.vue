<script setup>
import { computed } from 'vue'
const props = defineProps({ preview: { type: Object, required: true } })
const entry = computed(() => props.preview.entryTime
  ? new Date(props.preview.entryTime).toLocaleString('zh-CN', { hour12: false })
  : props.preview.comeTime || '未返回')
</script>

<template>
  <n-card embedded size="small" class="redemption-preview" :content-style="{ padding: '12px' }">
    <n-flex justify="space-between" align="center" :size="8" class="preview-heading">
      <n-flex align="baseline" :size="6">
        <n-text depth="3">预计</n-text>
        <n-text strong class="preview-amount">{{ preview.amount }}<span> 张</span></n-text>
        <n-text>共 {{ preview.totalHours }} 小时</n-text>
      </n-flex>
      <n-tag size="small" :bordered="false" :type="preview.lowStock ? 'warning' : 'default'">
        {{ preview.inventory == null ? '库存未返回' : `库存 ${preview.inventory} 张` }}
      </n-tag>
    </n-flex>
    <n-descriptions :column="2" size="small" label-placement="left" :label-style="{ whiteSpace: 'nowrap', fontSize: '12px' }" :content-style="{ fontSize: '13px', overflowWrap: 'anywhere' }">
      <n-descriptions-item label="已停">{{ preview.hours == null ? '时长未识别' : `${preview.hours} 小时` }}</n-descriptions-item>
      <n-descriptions-item label="应付">{{ preview.payable === '' || preview.payable == null ? '未返回' : `¥${preview.payable}` }}</n-descriptions-item>
      <n-descriptions-item label="抵扣券" :span="2">{{ preview.couponName }} · 每张 {{ preview.hoursPerCoupon }} 小时</n-descriptions-item>
      <n-descriptions-item label="入场" :span="2">{{ entry }}</n-descriptions-item>
    </n-descriptions>
    <n-flex justify="space-between" align="center" :size="8" class="preview-footnote">
      <n-text :depth="preview.auto ? 3 : undefined" :type="preview.auto ? undefined : 'warning'">{{ preview.auto ? '提交前再次核验' : '时长未识别，暂按 1 张；请核对' }}</n-text>
      <n-popover trigger="click" placement="bottom-end" style="max-width: min(320px, calc(100vw - 40px))">
        <template #trigger><n-button text size="tiny" type="primary">查看计算依据</n-button></template>
        {{ preview.auto ? `停车约 ${preview.hours} 小时 ÷ 每张 ${preview.hoursPerCoupon} 小时，向上取整需 ${preview.need} 张。` : '未取得可靠停车时长，按 1 张预览；请确认实际情况。' }}
      </n-popover>
    </n-flex>
  </n-card>
</template>

<script setup>
import { computed } from 'vue'
import { NText } from 'naive-ui'
import { getPlateType } from '../plates'
const props = defineProps({ plate: { type: String, default: '' } })
const type = computed(() => getPlateType(props.plate))
</script>

<template>
  <span v-if="type" class="plate-badge" :class="'plate-' + type.theme" :title="type.label" :aria-label="type.label + ' ' + plate">
    <span v-for="(char, index) in plate" :key="index" :class="{ 'plate-red': type.id === 'police' && char === '警', 'plate-region': type.theme === 'yellow-green' && index < 2, 'plate-han': index >= 2 && '学挂警港澳领使'.includes(char) }">{{ char }}</span>
  </span>
  <n-text v-else>{{ plate || '—' }}</n-text>
</template>

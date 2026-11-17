<script setup>
import { zhCN, dateZhCN, lightTheme } from 'naive-ui'
import AppContent from './AppContent.vue'
const themeOverrides = {
  common: { borderRadius: '8px', fontSize: '14px' },
  Tabs: { tabFontWeightActive: lightTheme.common.fontWeightStrong, tabTextColorActiveSegment: lightTheme.common.primaryColor },
  Input: { heightMedium: '42px', heightLarge: '46px', fontSizeMedium: '15px' }
}
</script>

<template>
  <n-config-provider :locale="zhCN" :date-locale="dateZhCN" :theme-overrides="themeOverrides">
    <n-dialog-provider>
      <n-notification-provider placement="top-right">
        <AppContent />
      </n-notification-provider>
    </n-dialog-provider>
  </n-config-provider>
</template>

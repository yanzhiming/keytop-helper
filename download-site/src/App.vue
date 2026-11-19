<script setup>
import { computed, ref } from 'vue'
import {
  NAlert, NButton, NCard, NConfigProvider, NDivider, NEl, NEmpty,
  NGlobalStyle, NH1, NH2, NIcon, NLayout, NLayoutContent, NLayoutHeader,
  NModal, NPopover, NQrCode, NSpace, NSpin, NTag, NText
} from 'naive-ui'
import {
  CheckmarkCircleOutline, DocumentOutline, DownloadOutline, GitBranchOutline,
  LogoAndroid, LogoApple, LogoWindows, OpenOutline, QrCodeOutline,
  RefreshOutline, TerminalOutline
} from '@vicons/ionicons5'
import { useReleases } from './composables/useReleases'
import logoUrl from './assets/logo.png'

const REPO_URL = 'https://cnb.cool/yanzhiming/keytop-helper'
const SITE_URL = 'https://kthelper.atour.life'
const { status, errorMessage, version, platforms, totalDownloads, releaseUrl,
  checksumUrl, usingSnapshot, detected, load } = useReleases()
const platformIcons = { windows: LogoWindows, macos: LogoApple, linux: TerminalOutline, android: LogoAndroid }
const platformDescriptions = {
  windows: '安装程序与便携版', macos: 'Apple 芯片与 Intel 芯片',
  linux: 'x86_64 与 ARM64', android: '手机与 Waydroid'
}
const platformGuides = {
  windows: '在“设置 → 系统 → 系统信息”中查看系统类型。大部分电脑选择 x86_64；ARM 处理器设备选择 ARM64。安装程序适合日常使用，便携版解压后即可运行。',
  macos: '点击 Apple 菜单 → 关于本机。显示“芯片”的机型选择 Apple Silicon；显示“Intel 处理器”的机型选择 Intel。',
  linux: '在终端运行 uname -m：x86_64 选择 64 位版本，aarch64 选择 ARM64。下载后解压，运行 parking-ledger。',
  android: '大部分 Android 8.0 及以上手机选择 ARM64；x86_64 适用于 Waydroid 等环境。更新时使用相同签名的 APK，可保留原有配置。'
}
const selectedKey = ref('')
const showDownload = ref(false)
const selectedPlatform = computed(() => platforms.value.find(p => p.key === selectedKey.value))
const isAndroidDevice = computed(() => detected.value === 'android')
const showPhoneQr = computed(() => selectedKey.value === 'android' && !isAndroidDevice.value)
function openDownload(platform) {
  selectedKey.value = platform.key
  showDownload.value = true
}
</script>

<template>
  <n-config-provider>
    <n-global-style />
    <n-el class="site-shell">
      <n-layout class="site-layout">
        <n-layout-header bordered class="site-header">
          <div class="site-header-inner">
            <a class="brand" href="#top" aria-label="返回下载页顶部">
              <img class="brand-logo" :src="logoUrl" alt="" />
              <div class="brand-copy">
                <n-text strong class="brand-name">科拓酒店停车台账助手</n-text>
                <n-text depth="3" class="brand-subtitle">Keytop Helper</n-text>
              </div>
            </a>
            <n-space align="center" :size="4" :wrap="false">
              <n-button tag="a" href="#downloads" quaternary type="primary">下载</n-button>
              <n-button tag="a" :href="REPO_URL" target="_blank" rel="noopener noreferrer" quaternary aria-label="项目仓库">
                <template #icon><n-icon :component="GitBranchOutline" /></template>
                <span class="repo-label">项目仓库</span>
              </n-button>
            </n-space>
          </div>
        </n-layout-header>

        <n-layout-content class="site-content">
          <main id="top" class="page">
            <section class="hero" aria-labelledby="hero-title">
              <n-tag type="primary" :bordered="false" round>本地运行 · 多端使用</n-tag>
              <n-h1 id="hero-title" class="hero-title">下载科拓酒店停车台账助手</n-h1>
              <n-text depth="2" tag="p" class="hero-desc">车牌登记、停车抵扣与飞书台账同步，让前台操作更顺手。</n-text>
              <n-text depth="3" tag="p" class="hero-platforms">支持 Windows、macOS、Linux 和 Android</n-text>
              <n-space v-if="version" justify="center" align="center" :size="12" class="hero-version">
                <n-text strong>最新版本 v{{ version }}</n-text>
                <n-tag :type="usingSnapshot ? 'warning' : 'success'" size="small" :bordered="false" round>
                  <template v-if="!usingSnapshot" #icon><n-icon :component="CheckmarkCircleOutline" /></template>
                  {{ usingSnapshot ? '版本快照' : '实时数据' }}
                </n-tag>
              </n-space>
            </section>

            <section id="downloads" class="downloads" aria-label="选择操作系统下载安装包">
              <n-card v-if="status === 'loading'" :bordered="false">
                <div class="state-box"><n-spin size="large" /><n-text depth="3">正在获取最新版本…</n-text></div>
              </n-card>
              <n-alert v-else-if="status === 'error'" type="error" title="获取版本信息失败">
                {{ errorMessage }}
                <template #action><n-button @click="load">重新加载</n-button></template>
              </n-alert>
              <n-card v-else-if="status === 'empty'"><n-empty description="该版本暂未提供可识别的安装包"><template #extra><n-button @click="load">重新加载</n-button></template></n-empty></n-card>
              <div v-else class="platform-grid">
                <n-card v-for="platform in platforms" :key="platform.key" class="platform-card" :class="{ recommended: platform.recommended }">
                  <div class="platform-topline">
                    <n-tag v-if="platform.recommended" type="primary" size="small" :bordered="false" round>当前系统</n-tag>
                    <n-popover v-else-if="platform.key === 'android' && !isAndroidDevice" trigger="hover" placement="top">
                      <template #trigger>
                        <n-button quaternary circle aria-label="显示安卓下载页二维码" @click="openDownload(platform)"><template #icon><n-icon :component="QrCodeOutline" /></template></n-button>
                      </template>
                      <div class="qr-content"><n-qr-code :value="SITE_URL" :size="176" /><n-text depth="3">手机扫码打开下载页</n-text></div>
                    </n-popover>
                  </div>
                  <n-button text class="platform-icon-button" :aria-label="`选择 ${platform.label} 下载版本`" @click="openDownload(platform)">
                    <n-icon :size="64" :component="platformIcons[platform.key]" />
                  </n-button>
                  <n-h2 class="platform-title">{{ platform.label }}</n-h2>
                  <n-text depth="3" tag="p" class="platform-description">{{ platformDescriptions[platform.key] }}</n-text>
                  <n-button block :type="platform.recommended ? 'primary' : 'default'" :secondary="platform.recommended" @click="openDownload(platform)">
                    <template #icon><n-icon :component="platform.key === 'android' && !isAndroidDevice ? QrCodeOutline : DownloadOutline" /></template>
                    {{ !platform.available ? '查看资源' : platform.key === 'android' && !isAndroidDevice ? '扫码下载' : '下载安装' }}
                  </n-button>
                </n-card>
              </div>
            </section>

            <div class="release-tools">
              <n-text depth="3">{{ totalDownloads }} 个安装包 · 按设备选择对应架构</n-text>
              <n-space justify="center" :size="4">
                <n-button tag="a" :href="releaseUrl" target="_blank" rel="noopener noreferrer" text><template #icon><n-icon :component="OpenOutline" /></template>更新说明</n-button>
                <n-divider vertical />
                <n-button tag="a" :href="checksumUrl" target="_blank" rel="noopener noreferrer" text><template #icon><n-icon :component="DocumentOutline" /></template>校验文件</n-button>
                <n-divider vertical />
                <n-button text :loading="status === 'loading'" @click="load"><template #icon><n-icon :component="RefreshOutline" /></template>刷新版本</n-button>
              </n-space>
              <n-alert v-if="usingSnapshot" type="warning" :bordered="false" class="snapshot-notice">实时版本暂时不可用，当前显示上次构建的版本快照，可点击“刷新版本”重试。</n-alert>
            </div>

            <section class="install-notes" aria-labelledby="notes-title">
              <n-divider />
              <n-h2 id="notes-title" class="notes-title">开始使用前</n-h2>
              <div class="notes-grid">
                <div><n-text strong>选择适合设备的版本</n-text><n-text depth="3" tag="p">点击对应系统，按芯片架构选择。Windows 可安装使用，也可下载便携版；安卓可扫码打开此页。</n-text></div>
                <div><n-text strong>升级时保留原有数据</n-text><n-text depth="3" tag="p">先备份并退出旧程序。桌面端保留自己的 settings.json 与 data/；安卓使用同签名 APK 覆盖更新。</n-text></div>
              </div>
            </section>
            <footer class="footer"><n-text depth="3">科拓酒店停车台账助手 · 账号、台账与日志不包含在下载包中。</n-text><n-text depth="3" tag="p">桌面发行包未做代码签名或公证，安装与运行说明请查看项目仓库。</n-text></footer>
          </main>
        </n-layout-content>
      </n-layout>

      <n-modal v-model:show="showDownload" preset="card" class="download-modal" :title="`${selectedPlatform?.label || ''} 版本下载`" :bordered="false" :segmented="{ content: true }">
        <n-el v-if="selectedPlatform">
          <n-text depth="3" tag="p" class="modal-version">科拓酒店停车台账助手 v{{ version }}</n-text>
          <n-alert :show-icon="false" :bordered="false" class="platform-guide">{{ platformGuides[selectedKey] }}</n-alert>
          <div v-if="showPhoneQr" class="phone-qr">
            <n-qr-code :value="SITE_URL" :size="176" />
            <div><n-text strong>用手机扫码下载</n-text><n-text depth="3" tag="p">打开下载页后，选择适合手机的 APK。</n-text></div>
          </div>
          <template v-if="selectedPlatform.available">
            <div v-for="group in selectedPlatform.groups" :key="group.arch" class="arch-block">
              <n-space align="center"><n-text strong>{{ group.label }}</n-text><n-tag size="small" :bordered="false">{{ group.arch }}</n-tag></n-space>
              <n-space v-if="group.items.length" class="download-actions">
                <n-button v-for="item in group.items" :key="item.name" tag="a" :href="item.url" target="_blank" rel="noopener noreferrer" :type="item.primary ? 'primary' : 'default'">
                  <template #icon><n-icon :component="DownloadOutline" /></template>
                  {{ item.kindLabel }}<span v-if="item.sizeLabel" class="file-size"> · {{ item.sizeLabel }}</span>
                </n-button>
              </n-space>
              <n-text v-else depth="3" tag="p">该架构暂无可用资源</n-text>
            </div>
          </template>
          <n-empty v-else :description="selectedPlatform.emptyHint" class="state-box" />
        </n-el>
        <template #footer><n-button tag="a" :href="releaseUrl" target="_blank" rel="noopener noreferrer" text>查看本版本说明</n-button></template>
      </n-modal>
    </n-el>
  </n-config-provider>
</template>

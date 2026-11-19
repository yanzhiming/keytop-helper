<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import {
  NAlert,
  NButton,
  NCard,
  NCol,
  NConfigProvider,
  NEmpty,
  NGlobalStyle,
  NH1,
  NH2,
  NIcon,
  NLayout,
  NLayoutContent,
  NLayoutHeader,
  NPopover,
  NRow,
  NSpace,
  NSpin,
  NTag,
  NText
} from 'naive-ui'
import {
  CheckmarkCircleOutline,
  DesktopOutline,
  DocumentOutline,
  DownloadOutline,
  GitBranchOutline,
  OpenOutline,
  PhonePortraitOutline,
  QrCodeOutline,
  RefreshOutline,
  TerminalOutline
} from '@vicons/ionicons5'
import { useReleases } from './composables/useReleases'
import logoUrl from './assets/logo.png'
import QRCode from 'qrcode'

const REPO_URL = 'https://cnb.cool/yanzhiming/keytop-helper'
const SITE_URL = 'https://kthelper.atour.life'
const qrDataUrl = ref('')

const {
  status,
  errorMessage,
  version,
  platforms,
  totalDownloads,
  releaseUrl,
  checksumUrl,
  usingSnapshot,
  detected,
  load
} = useReleases()

const themeOverrides = {
  common: {
    primaryColor: '#16864c',
    primaryColorHover: '#1c9a58',
    primaryColorPressed: '#0f6b3c',
    primaryColorSuppl: '#1c9a58',
    borderRadius: '8px',
    fontSize: '14px'
  },
  Card: {
    borderColor: '#e8eaed',
    borderRadius: '10px'
  }
}

const platformIcons = {
  windows: DesktopOutline,
  macos: DesktopOutline,
  linux: TerminalOutline,
  android: PhonePortraitOutline
}

const viewportWidth = ref(typeof window === 'undefined' ? 1200 : window.innerWidth)
function handleResize() {
  viewportWidth.value = window.innerWidth
}
const isNarrow = computed(() => viewportWidth.value < 768)
const platformSpan = computed(() => (isNarrow.value ? 24 : 12))
const hasVersion = computed(() => Boolean(version.value))
const isAndroidDevice = computed(() => detected.value === 'android')

onMounted(() => {
  window.addEventListener('resize', handleResize)
  QRCode.toDataURL(SITE_URL, {
    width: 200,
    margin: 1,
    color: { dark: '#1f2329', light: '#ffffff' }
  })
    .then((url) => {
      qrDataUrl.value = url
    })
    .catch(() => {
      qrDataUrl.value = ''
    })
})
onUnmounted(() => window.removeEventListener('resize', handleResize))
</script>

<template>
  <n-config-provider :theme-overrides="themeOverrides">
    <n-global-style />
    <n-layout>
      <n-layout-header class="site-header">
        <div class="site-header-inner">
          <div class="brand">
            <img class="brand-logo" :src="logoUrl" alt="科拓酒店停车台账助手图标" />
            <div>
              <div class="brand-name">科拓酒店停车台账助手</div>
              <div class="brand-subtitle">Keytop Helper · 本地部署的停车台账工具</div>
            </div>
          </div>
          <n-button
            tag="a"
            :href="REPO_URL"
            target="_blank"
            rel="noopener noreferrer"
            quaternary
            size="small"
          >
            <template #icon><n-icon><GitBranchOutline /></n-icon></template>
            项目仓库
          </n-button>
        </div>
      </n-layout-header>

      <n-layout-content>
        <div class="page">
          <section class="hero">
            <n-h1 class="hero-title">科拓酒店停车台账助手</n-h1>
            <n-text class="hero-desc" tag="p">
              一个帮助酒店管理停车台账的本地工具。自动同步科拓停车场的停车记录到飞书台账，
              完成抵扣券核验与车牌登记，数据都保存在你自己的电脑上。
            </n-text>

            <n-card v-if="hasVersion" class="version-card" size="small">
              <div class="version-line">
                <n-text class="version-number">最新版本 v{{ version }}</n-text>
                <n-tag v-if="usingSnapshot" type="warning" size="small" :bordered="false">
                  本地快照
                </n-tag>
                <n-tag v-else type="success" size="small" :bordered="false">
                  <template #icon><n-icon><CheckmarkCircleOutline /></n-icon></template>
                  实时数据
                </n-tag>
              </div>
              <n-text class="version-note" tag="p">
                版本与资源清单读取自项目 Releases 的 latest 更新清单，当前共 {{ totalDownloads }} 个可用安装包，
                所有下载按钮均指向该版本在 Releases 中实际存在的资源。<template v-if="usingSnapshot">当前展示的是构建时同步的快照，点击刷新可重试实时获取。</template>
              </n-text>
              <n-space size="small" style="margin-top: 14px">
                <n-button
                  tag="a"
                  :href="releaseUrl"
                  target="_blank"
                  rel="noopener noreferrer"
                  size="small"
                  secondary
                >
                  <template #icon><n-icon><OpenOutline /></n-icon></template>
                  查看 Release 说明
                </n-button>
                <n-button
                  tag="a"
                  :href="checksumUrl"
                  target="_blank"
                  rel="noopener noreferrer"
                  size="small"
                  quaternary
                >
                  <template #icon><n-icon><DocumentOutline /></n-icon></template>
                  SHA256SUMS
                </n-button>
                <n-button size="small" quaternary @click="load">
                  <template #icon><n-icon><RefreshOutline /></n-icon></template>
                  刷新
                </n-button>
              </n-space>
            </n-card>
          </section>

          <section class="section">
            <n-h2 class="section-title">下载安装包</n-h2>
            <n-text class="section-desc" tag="p">
              按操作系统选择对应架构的安装包。资源列表随最新 Releases 自动更新，未收录的平台会明确提示。
            </n-text>

            <n-card v-if="status === 'loading'" size="small">
              <div class="state-box">
                <n-spin size="large" />
                <n-text class="state-text">正在获取最新版本与下载资源…</n-text>
              </div>
            </n-card>

            <n-alert v-else-if="status === 'error'" type="error" title="获取版本信息失败">
              <template #default>
                <n-text>{{ errorMessage }}</n-text>
                <div style="margin-top: 12px">
                  <n-button size="small" @click="load">
                    <template #icon><n-icon><RefreshOutline /></n-icon></template>
                    重新加载
                  </n-button>
                </div>
              </template>
            </n-alert>

            <n-card v-else-if="status === 'empty'" size="small">
              <n-empty description="最新版本未提供任何可识别的安装包资源">
                <template #extra>
                  <n-button size="small" @click="load">重新加载</n-button>
                </template>
              </n-empty>
            </n-card>

            <template v-else>
              <n-row :gutter="[16, 16]">
                <n-col v-for="platform in platforms" :key="platform.key" :span="platformSpan">
                  <n-card class="platform-card" size="small">
                    <template #header>
                      <div class="platform-head">
                        <div class="platform-name">
                          <n-icon :size="18" color="#16864c">
                            <component :is="platformIcons[platform.key]" />
                          </n-icon>
                          {{ platform.label }}
                        </div>
                        <n-tag v-if="platform.recommended" type="success" size="small" :bordered="false">
                          当前系统
                        </n-tag>
                      </div>
                    </template>

                    <template v-if="platform.available">
                      <div v-for="group in platform.groups" :key="group.arch" class="arch-block">
                        <div class="arch-head">
                          <n-tag size="small" :bordered="false" round>{{ group.label }}</n-tag>
                          <n-text depth="3" class="arch-label">{{ group.arch }}</n-text>
                        </div>
                        <div v-if="group.items.length" class="download-actions">
                          <template v-for="item in group.items" :key="item.name">
                            <!-- 安卓下载项：非安卓设备悬浮显示站点二维码，安卓设备直接点击下载 -->
                            <n-popover
                              v-if="platform.key === 'android' && !isAndroidDevice"
                              trigger="hover"
                              placement="top"
                              :show-arrow="true"
                            >
                              <template #trigger>
                                <n-button
                                  tag="a"
                                  :href="item.url"
                                  target="_blank"
                                  rel="noopener noreferrer"
                                  :type="item.primary ? 'primary' : 'default'"
                                  :secondary="!item.primary"
                                  size="small"
                                  class="download-btn"
                                >
                                  <template #icon><n-icon><QrCodeOutline /></n-icon></template>
                                  {{ item.kindLabel }}（扫码下载）
                                  <span v-if="item.sizeLabel" class="file-size">· {{ item.sizeLabel }}</span>
                                </n-button>
                              </template>
                              <div class="qr-popover">
                                <img v-if="qrDataUrl" :src="qrDataUrl" alt="下载页二维码" class="qr-image" />
                                <n-spin v-else size="small" />
                                <n-text depth="3" class="qr-caption">用手机扫码打开下载页</n-text>
                              </div>
                            </n-popover>
                            <n-button
                              v-else
                              tag="a"
                              :href="item.url"
                              target="_blank"
                              rel="noopener noreferrer"
                              :type="item.primary ? 'primary' : 'default'"
                              :secondary="!item.primary"
                              size="small"
                              class="download-btn"
                            >
                              <template #icon><n-icon><DownloadOutline /></n-icon></template>
                              {{ item.kindLabel }}
                              <span v-if="item.sizeLabel" class="file-size">· {{ item.sizeLabel }}</span>
                            </n-button>
                          </template>
                        </div>
                        <n-text v-else depth="3" class="empty-hint">该架构暂无可用资源</n-text>
                      </div>
                    </template>

                    <n-empty v-else :description="platform.emptyHint" size="small" />
                  </n-card>
                </n-col>
              </n-row>
            </template>
          </section>

          <footer class="footer">
            升级前请备份数据并停止正在运行的旧程序。账号、台账与日志不包含在交付包中，更新时保留自己的 settings.json 与 data/。<br />
            桌面发行包未做代码签名或公证；Windows / macOS 安装包建议以项目 Releases 页面说明为准。
          </footer>
        </div>
      </n-layout-content>
    </n-layout>
  </n-config-provider>
</template>

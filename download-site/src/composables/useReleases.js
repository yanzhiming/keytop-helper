import { computed, onMounted, ref } from 'vue'
import snapshot from '../data/releases-snapshot.json'

const REPO_BASE = 'https://cnb.cool/yanzhiming/keytop-helper'
const API_URL = '/api/releases'

const PLATFORM_DEFS = [
  {
    key: 'windows',
    label: 'Windows',
    osValues: ['windows'],
    archOrder: ['amd64', 'arm64'],
    kindOrder: ['installer', 'portable'],
    emptyHint: '该版本暂未提供 Windows 安装包，请前往 Releases 页面查看。'
  },
  {
    key: 'macos',
    label: 'macOS',
    osValues: ['darwin'],
    archOrder: ['arm64', 'amd64'],
    kindOrder: ['portable'],
    emptyHint: '该版本暂未提供 macOS 安装包，请前往 Releases 页面查看。'
  },
  {
    key: 'linux',
    label: 'Linux',
    osValues: ['linux'],
    archOrder: ['amd64', 'arm64'],
    kindOrder: ['portable'],
    emptyHint: '该版本暂未提供 Linux 安装包，请前往 Releases 页面查看。'
  },
  {
    key: 'android',
    label: 'Android',
    osValues: ['android'],
    archOrder: ['arm64', 'amd64'],
    kindOrder: ['apk'],
    emptyHint: '该版本暂未提供 Android 安装包，请前往 Releases 页面查看。'
  }
]

const ARCH_LABELS = {
  windows: { amd64: '64 位 (x86_64)', arm64: 'ARM64' },
  macos: { arm64: 'Apple Silicon', amd64: 'Intel' },
  linux: { amd64: '64 位 (x86_64)', arm64: 'ARM64' },
  android: { arm64: 'ARM64 手机', amd64: 'x86_64 / Waydroid' }
}

const KIND_LABELS = {
  installer: '安装程序',
  portable: '便携版',
  apk: 'APK'
}

export function formatSize(bytes) {
  if (!Number.isFinite(bytes) || bytes <= 0) return ''
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

function isValidAsset(asset) {
  return Boolean(
    asset &&
      typeof asset.name === 'string' &&
      asset.name.length > 0 &&
      typeof asset.os === 'string' &&
      typeof asset.arch === 'string' &&
      typeof asset.kind === 'string'
  )
}

function normalize(data) {
  const rawVersion = typeof data?.version === 'string' ? data.version.trim() : ''
  const version = rawVersion.replace(/^v/, '')
  if (!version) throw new Error('更新清单中缺少版本号')
  const files = Array.isArray(data.files) ? data.files.filter(isValidAsset) : []
  return { version, files }
}

function detectPlatform() {
  if (typeof navigator === 'undefined') return ''
  const ua = navigator.userAgent.toLowerCase()
  if (/android/.test(ua)) return 'android'
  if (/iphone|ipad|ipod/.test(ua)) return 'ios'
  if (/macintosh|mac os x/.test(ua)) return 'macos'
  if (/windows|win32|win64/.test(ua)) return 'windows'
  if (/linux|x11/.test(ua)) return 'linux'
  return ''
}

export function useReleases() {
  const status = ref('loading')
  const errorMessage = ref('')
  const version = ref('')
  const assets = ref([])
  const updatedAt = ref(null)
  const detected = ref(detectPlatform())
  const usingSnapshot = ref(false)

  const releaseUrl = computed(
    () => `${REPO_BASE}/-/releases${version.value ? `/tag/v${version.value}` : ''}`
  )

  const checksumUrl = computed(() =>
    version.value
      ? `${REPO_BASE}/-/releases/download/v${version.value}/SHA256SUMS`
      : `${REPO_BASE}/-/releases`
  )

  function buildDownloadUrl(name) {
    if (!version.value || !name) return ''
    return `${REPO_BASE}/-/releases/download/v${version.value}/${name}`
  }

  const platforms = computed(() =>
    PLATFORM_DEFS.map((def) => {
      const matched = assets.value.filter((asset) => def.osValues.includes(asset.os))
      const groups = def.archOrder.map((arch) => {
        const items = matched
          .filter((asset) => asset.arch === arch)
          .sort((a, b) => def.kindOrder.indexOf(a.kind) - def.kindOrder.indexOf(b.kind))
          .map((asset) => ({
            ...asset,
            url: buildDownloadUrl(asset.name),
            kindLabel: KIND_LABELS[asset.kind] || asset.kind,
            label: (ARCH_LABELS[def.key] && ARCH_LABELS[def.key][arch]) || arch,
            sizeLabel: formatSize(asset.size),
            primary: asset.kind === def.kindOrder[0]
          }))
        return {
          arch,
          label: (ARCH_LABELS[def.key] && ARCH_LABELS[def.key][arch]) || arch,
          items
        }
      })
      return {
        ...def,
        groups,
        available: matched.length > 0,
        recommended: detected.value === def.key
      }
    })
  )

  const totalDownloads = computed(() =>
    platforms.value.reduce(
      (sum, platform) => sum + platform.groups.reduce((n, group) => n + group.items.length, 0),
      0
    )
  )

  function applyData(data, fromSnapshot) {
    const result = normalize(data)
    version.value = result.version
    assets.value = result.files
    updatedAt.value = new Date()
    usingSnapshot.value = fromSnapshot
    status.value = result.files.length > 0 ? 'ready' : 'empty'
  }

  async function load() {
    status.value = 'loading'
    errorMessage.value = ''

    const controller = new AbortController()
    const timer = setTimeout(() => controller.abort(), 15000)

    try {
      const response = await fetch(`${API_URL}?t=${Date.now()}`, {
        cache: 'no-store',
        signal: controller.signal
      })
      if (!response.ok) throw new Error(`HTTP ${response.status}`)
      const data = await response.json()
      applyData(data, false)
    } catch (error) {
      // 服务端接口不可用时退回构建时生成的本地快照
      try {
        applyData(snapshot, true)
      } catch {
        errorMessage.value =
          error?.name === 'AbortError'
            ? '请求超时，且无可用本地数据。'
            : error?.message || '无法获取版本信息，请稍后重试。'
        status.value = 'error'
      }
    } finally {
      clearTimeout(timer)
    }
  }

  onMounted(load)

  return {
    status,
    errorMessage,
    version,
    assets,
    updatedAt,
    detected,
    usingSnapshot,
    platforms,
    totalDownloads,
    releaseUrl,
    checksumUrl,
    load,
    buildDownloadUrl
  }
}

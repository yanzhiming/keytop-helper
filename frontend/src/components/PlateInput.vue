<script setup>
import { ref, watch, inject, nextTick, onMounted, onBeforeUnmount } from 'vue'
import { canInputPlateChar, extractPlateCandidates, plateSlotsFromValue, contiguousPlateValue } from '../plate-input'
import { androidApp } from '../android'

const props = defineProps({
  modelValue: { type: String, default: '' },
  code: { type: String, default: '' },
  mode: { type: String, default: 'plate' },
  disabled: Boolean,
  suggestions: {type:Boolean,default:true},
  keyboardZIndex: {type:Number,default:50}
})
const emit = defineEmits(['update:modelValue', 'update:code', 'update:mode', 'enter'])
const clearBanner = inject('clearBanner', () => {})
const showBanner = inject('showBanner', () => {})

const LEN = 8
const SPECIAL_KEYS = ['军', '警', '港', '澳']
const PROV_ROWS = [
  ['京', '津', '晋', '冀', '蒙', '辽', '吉', '黑', '沪', ''],
  ['苏', '浙', '皖', '闽', '赣', '鲁', '豫', '鄂', '湘', ''],
  ['', '粤', '桂', '琼', '渝', '川', '贵', '云', '藏', ''],
  ['', '', '陕', '甘', '青', '宁', '新', '使', '', 'DEL']
]
const KEY_ROWS = [
  ['1', '2', '3', '4', '5', '6', '7', '8', '9', '0'],
  ['Q', 'W', 'E', 'R', 'T', 'Y', 'U', 'O', 'P', '军'],
  ['A', 'S', 'D', 'F', 'G', 'H', 'J', 'K', 'L', '警'],
  ['Z', 'X', 'C', 'V', 'B', 'N', 'M', '港', '澳', 'DEL']
]

const chars = ref(Array.from({ length: LEN }, () => ''))
const activeIdx = ref(0)
const kpShow = ref(false)
const mobileQuery = window.matchMedia('(max-width: 1000px), (pointer: coarse)')
const mobileKeyboard = ref(mobileQuery.matches)
function onInputDeviceChange(event) {
  mobileKeyboard.value = event.matches
  nextTick(positionKeypad)
}
const view = ref('prov')
const suggests = ref([])
const pasteCandidates = ref([])
const kpStyle = ref({ left: '0px', top: '0px' })

const boxWrap = ref(null)
const kpEl = ref(null)
const codeEl = ref(null)
const boxEls = ref([])
let suggestTimer = null
let suggestSeq = 0

function setBox(el, i) { if (el) boxEls.value[i] = el }
function plateValue() { return contiguousPlateValue(chars.value) }
let lastEmit = null

function commit() {
  const v = plateValue()
  lastEmit = v
  emit('update:modelValue', v)
}

function allowTyped(i, ch) {
  return canInputPlateChar(chars.value, i, ch)
}

watch(()=>props.disabled,value=>{if(value){kpShow.value=false;pasteCandidates.value=[];hideSuggest()}})

watch(() => props.modelValue, (v) => {
  if (v === lastEmit) return
  const next = plateSlotsFromValue(v)
  if (next) chars.value = next
}, { immediate: true })

function setPlate(v, quiet) {
  const next = plateSlotsFromValue(v)
  if (!next) return
  chars.value = next
  commit()
  if (quiet) { hideSuggest(); return }
  if (plateValue().length >= 2) scheduleSuggest(); else hideSuggest()
}

function firstEmptyIndex() {
  const index = chars.value.findIndex(ch => !ch)
  return index === -1 ? LEN : index
}

function resolveBoxIndex(i) {
  const index = Math.max(0, Math.min(LEN - 1, i))
  const empty = firstEmptyIndex()
  return index > empty ? empty : index
}

function focusBox(i, open) {
  if(props.disabled)return
  activeIdx.value = resolveBoxIndex(i)
  nextTick(() => {
    const el = boxEls.value[activeIdx.value]
    if (el) {
      el.focus({ preventScroll: true })
      if (el.value && !mobileKeyboard.value) el.select()
    }
  })
  if (open) {
    kpShow.value = true
    view.value = activeIdx.value === 0 ? 'prov' : 'keys'
    nextTick(positionKeypad)
  }
}

function onBoxInput(i, e) {
  if (e.isComposing) return
  const target = resolveBoxIndex(i)
  if (target !== i) {
    e.target.value = chars.value[i]
    focusBox(target, true)
    return
  }
  const ch = String(e.target.value || '').normalize('NFKC').toUpperCase()
  if (ch && !allowTyped(i, ch)) {
    e.target.value = chars.value[i]
    return
  }
  chars.value[i] = ch
  e.target.value = ch
  commit()
  if (ch && i < LEN - 1) focusBox(i + 1, true)
  scheduleSuggest()
}

function onBeforeInput(i, e) {
  if (!e.isComposing && e.data && !allowTyped(i, e.data)) e.preventDefault()
}

function press(ch) {
  if (!ch) return
  if (ch === 'DEL') { pressDelete(); return }
  activeIdx.value = resolveBoxIndex(activeIdx.value)
  if (!allowTyped(activeIdx.value, ch)) return
  if (activeIdx.value === 0) {
    chars.value[0] = ch
    activeIdx.value = 1
  } else {
    chars.value[activeIdx.value] = ch
    if (activeIdx.value < LEN - 1) activeIdx.value += 1
  }
  commit()
  clearBanner()
  const el = boxEls.value[activeIdx.value]
  if (el) el.focus({ preventScroll: true })
  view.value = 'keys'
  nextTick(positionKeypad)
  scheduleSuggest()
}

function clearPlate() {
  chars.value = Array.from({ length: LEN }, () => '')
  activeIdx.value = 0
  hideSuggest()
  clearBanner()
  commit()
  view.value = 'prov'
  focusBox(0, true)
}

function pressDelete() {
  let i = resolveBoxIndex(activeIdx.value)
  activeIdx.value = i
  if (!chars.value[i] && i > 0) { i -= 1; activeIdx.value = i }
  chars.value[i] = ''
  commit()
  const el = boxEls.value[activeIdx.value]
  if (el) el.focus({ preventScroll: true })
  view.value = activeIdx.value === 0 && !chars.value[0] ? 'prov' : 'keys'
  nextTick(positionKeypad)
  scheduleSuggest()
}

function keyClass(ch) {
  if (!ch) return 'empty'
  if (ch === 'DEL') return 'del'
  if (SPECIAL_KEYS.includes(ch)) return 'sp'
  return ''
}

function isDisabled(ch) {
  if (!ch) return true
  return ch !== 'DEL' && !allowTyped(activeIdx.value, ch)
}

function positionKeypad() {
  if (!kpShow.value || !boxWrap.value) return
  if (mobileKeyboard.value) {
    // The mobile keyboard docks to the bottom; CSS accounts for safe areas.
    kpStyle.value = {}
    nextTick(() => {
      if (!kpShow.value || !mobileKeyboard.value || !kpEl.value) return
      const content = boxWrap.value?.closest('.n-drawer-body, .n-scrollbar-container, .n-card-content')
      if (!content) return
      const box = boxWrap.value.getBoundingClientRect()
      const visibleTop = content.getBoundingClientRect().top + 12
      const covered = box.bottom - kpEl.value.getBoundingClientRect().top + 12
      if (box.top < visibleTop) content.scrollTop -= visibleTop - box.top
      else if (covered > 0) content.scrollTop += covered
    })
    return
  }
  const r = boxWrap.value.getBoundingClientRect()
  const w = (kpEl.value && kpEl.value.offsetWidth) || 488
  const h = (kpEl.value && kpEl.value.offsetHeight) || 260
  const gap = 10
  let left = Math.max(8, Math.min(r.left, window.innerWidth - w - 8))
  let top = r.bottom + gap
  if (top + h > window.innerHeight - 8) top = Math.max(8, r.top - h - gap)
  kpStyle.value = { left: left + 'px', top: top + 'px' }
}

function hideSuggest() {
  suggestSeq++
  if (suggestTimer) { clearTimeout(suggestTimer); suggestTimer = null }
  suggests.value = []
}

function scheduleSuggest() {
  if(props.disabled||!props.suggestions){hideSuggest();return}
  const seq = ++suggestSeq
  if (suggestTimer) clearTimeout(suggestTimer)
  const prefix = plateValue()
  if (prefix.length < 3) { hideSuggest(); return }
  suggestTimer = setTimeout(() => {
    fetch('/api/suggest?plate=' + encodeURIComponent(prefix))
      .then((r) => r.json())
      .then((d) => {
        if (seq !== suggestSeq || plateValue() !== prefix || props.mode !== 'plate') return
        suggests.value = (d && d.items) || []
      })
      .catch(() => { if (seq === suggestSeq) hideSuggest() })
  }, 260)
}

function pick(plate) {
  setPlate(plate, true)
  kpShow.value = false
}

function onPaste(e) {
  e.preventDefault()
  fillFromText(e.clipboardData?.getData('text/plain') || e.dataTransfer?.getData('text/plain') || '')
}

function fillFromText(text) {
  const raw = String(text || '').trim()
  if (!raw) return
  if (props.mode === 'noplate') {
    emit('update:code', raw.toUpperCase().slice(0, 20))
    return
  }
  const candidates = extractPlateCandidates(raw)
  if (!candidates.length) {
    showBanner('warn', '未识别到完整有效的车牌，请检查省份简称和号码；支持自动去除空格、间隔点等分隔符')
    return
  }
  if (candidates.length > 1) {
    clearBanner()
    hideSuggest()
    kpShow.value = false
    pasteCandidates.value = candidates
    return
  }
  applyPastedPlate(candidates[0])
}

function applyPastedPlate(plate) {
  pasteCandidates.value = []
  clearBanner()
  setPlate(plate, true)
  kpShow.value = false
  focusBox(Math.min(plateValue().length, LEN - 1), false)
}

function onPasteBtn() {
  if (androidApp?.getClipboardText) {
    fillFromText(androidApp.getClipboardText())
    return
  }
  const fallback = () => {
    if (props.mode === 'noplate') return
    focusBox(0, true)
    showBanner('warn', '无法读取剪贴板，请允许浏览器读取剪贴板，或使用键盘逐位输入')
  }
  if (navigator.clipboard && navigator.clipboard.readText) {
    navigator.clipboard.readText().then(fillFromText).catch(fallback)
  } else {
    fallback()
  }
}

function onKeydown(e) {
  if (e.ctrlKey || e.metaKey || e.altKey || e.isComposing) return
  if (e.key === 'Escape') { kpShow.value = false; hideSuggest(); return }
  if (e.key === 'Enter') {
    e.preventDefault()
    kpShow.value = false
    clearBanner()
    emit('enter')
    return
  }
  if (e.key === 'Backspace') {
    e.preventDefault()
    pressDelete()
    return
  }
  const k = String(e.key || '').toUpperCase()
  if (/^[A-Z0-9]$/.test(k)) {
    e.preventDefault()
    if (allowTyped(activeIdx.value, k)) press(k)
  }
}

function setMode(m) {
  if (props.mode === m) return
  emit('update:mode', m)
  clearBanner()
  if (m === 'noplate') {
    kpShow.value = false
    hideSuggest()
  } else {
    focusBox(0, true)
  }
}

function onDocMouseDown(e) {
  const inBox = boxWrap.value && boxWrap.value.contains(e.target)
  if (!inBox && !(kpEl.value && kpEl.value.contains(e.target))) hideSuggest()
  if (!kpShow.value) return
  if (inBox || (kpEl.value && kpEl.value.contains(e.target))) return
  kpShow.value = false
}

function onViewportChange() {
  if (kpShow.value) positionKeypad()
}

onMounted(() => {
  mobileQuery.addEventListener('change', onInputDeviceChange)
  document.addEventListener('pointerdown', onDocMouseDown)
  window.addEventListener('resize', onViewportChange)
  window.addEventListener('scroll', onViewportChange, true)
})

onBeforeUnmount(() => {
  mobileQuery.removeEventListener('change', onInputDeviceChange)
  document.removeEventListener('pointerdown', onDocMouseDown)
  window.removeEventListener('resize', onViewportChange)
  window.removeEventListener('scroll', onViewportChange, true)
  if (suggestTimer) clearTimeout(suggestTimer)
})

defineExpose({ focusPlate: () => focusBox(0, true), focusCode: () => { kpShow.value = false; codeEl.value?.focus() }, paste: onPasteBtn })
</script>

<template>
  <div :class="{ 'mobile-keyboard-open': mobileKeyboard && kpShow, 'plate-input-disabled':disabled }" :inert="disabled?'':undefined">
    <div class="modes">
      <button type="button" :disabled="disabled" class="mode" :class="{ on: mode === 'plate' }" @click="setMode('plate')">车牌</button>
      <button type="button" :disabled="disabled" class="mode" :class="{ on: mode === 'noplate' }" @click="setMode('noplate')">无牌车</button>
    </div>

    <div v-show="mode === 'plate'" class="plate-row">
    <div
      ref="boxWrap"
      class="plate-boxes"
      @paste="onPaste"
      @drop.prevent="onPaste"
      @dragover.prevent
      @keydown="onKeydown"
    >
      <span class="pbox-badge">新能源</span>
      <div v-if="suggests.length" class="suggest show">
        <div
          v-for="it in suggests"
          :key="it.plate"
          class="sitem"
          @mousedown.prevent="pick(it.plate)"
        >
          <span class="spl">{{ it.plate }}</span>
          <span class="spt">
            {{ it.elapsedTime ? '在场 ' + it.elapsedTime : (it.comeTime ? '入场 ' + it.comeTime : '') }}
          </span>
        </div>
      </div>
      <input
        v-for="(c, i) in chars"
        :key="i"
        :ref="(el) => setBox(el, i)"
        class="pbox"
        :class="{ 'pbox-xny': i === 7 }"
        maxlength="1"
        autocomplete="off"
        inputmode="none"
        :readonly="mobileKeyboard"
        :disabled="disabled"
        :aria-label="`车牌第${i + 1}位`"
        :value="c"
        @pointerdown="event => { if (mobileKeyboard) { event.preventDefault(); focusBox(i, true) } }"
        @click="focusBox(i, true)"
        @focus="focusBox(i, true)"
        @beforeinput="onBeforeInput(i, $event)"
        @input="onBoxInput(i, $event)"
        @compositionend="onBoxInput(i, $event)"
      />
    </div>
      <div class="plate-actions">
        <button
          type="button"
          class="plate-act"
          :disabled="disabled"
          title="从剪贴板识别车牌"
          @mousedown.prevent
          @click="onPasteBtn"
        >粘贴<span class="plate-act-extra">识别</span></button>
        <button
          type="button"
          class="plate-act plate-clear"
          :disabled="disabled||!chars.some(Boolean)"
          title="清空车牌"
          @mousedown.prevent
          @click="clearPlate"
        >清空<span class="plate-act-extra">车牌</span></button>
      </div>
    </div>

    <input
      v-show="mode === 'noplate'"
      ref="codeEl"
      class="np-input"
      :disabled="disabled"
      aria-label="无牌车编码"
      :value="code"
      placeholder="输入无牌车编码，如 WPC12345"
      maxlength="20"
      autocomplete="off"
      @input="$emit('update:code', $event.target.value.toUpperCase())"
      @keydown.enter.prevent="kpShow = false; clearBanner(); $emit('enter')"
    />

    <n-modal :show="pasteCandidates.length > 0" preset="card" title="选择要录入的车牌" class="room-modal" @update:show="value => { if (!value) pasteCandidates = [] }">
      <n-text depth="3">识别到多个车牌，请选择本次要录入的车辆。</n-text>
      <n-space vertical style="margin-top:16px">
        <n-button v-for="plate in pasteCandidates" :key="plate" block secondary type="primary" :aria-label="`使用车牌 ${plate}`" @click="applyPastedPlate(plate)">{{ plate }}</n-button>
      </n-space>
    </n-modal>
    <Teleport to="body">
      <div v-if="kpShow" ref="kpEl" class="keypad" :class="{ 'keypad-mobile': mobileKeyboard }" :style="[mobileKeyboard ? {} : kpStyle, {zIndex:keyboardZIndex}]" role="group" aria-label="车牌虚拟键盘" @pointerdown.prevent>
        <div v-if="mobileKeyboard" class="keypad-toolbar">
          <span>{{ view === 'prov' ? '选择省份' : `输入车牌第 ${activeIdx + 1} 位` }}</span>
          <button type="button" aria-label="收起车牌键盘" @click="kpShow = false; hideSuggest()">收起</button>
        </div>
        <div v-show="view === 'prov'" class="kp-grid">
          <div v-for="(row, ri) in PROV_ROWS" :key="'p' + ri" class="kp-row">
            <button
              v-for="(ch, ci) in row"
              :key="'p' + ri + '-' + ci"
              type="button"
              :class="[keyClass(ch), { disabled: isDisabled(ch) }]"
              :disabled="isDisabled(ch)"
              @click="press(ch)"
            >{{ ch === 'DEL' ? '⌫' : ch }}</button>
          </div>
        </div>
        <div v-show="view === 'keys'" class="kp-grid">
          <div v-for="(row, ri) in KEY_ROWS" :key="'k' + ri" class="kp-row">
            <button
              v-for="(ch, ci) in row"
              :key="'k' + ri + '-' + ci"
              type="button"
              :class="[keyClass(ch), { disabled: isDisabled(ch) }]"
              :disabled="isDisabled(ch)"
              @click="press(ch)"
            >{{ ch === 'DEL' ? '⌫' : ch }}</button>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

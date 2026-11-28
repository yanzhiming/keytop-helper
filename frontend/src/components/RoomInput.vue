<script setup>
import { ref, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import { HomeOutline } from '@vicons/ionicons5'
const props = defineProps({
  modelValue: { type: String, default: '' },
  disabled: Boolean,
  maxlength: { type: Number, default: 5 },
  placeholder: { type: String, default: '如 8302' }
})
const emit = defineEmits(['update:modelValue', 'enter'])
const NUM_ROWS = [['1', '2', '3'], ['4', '5', '6'], ['7', '8', '9'], ['清空', '0', 'DEL']]
const kpShow = ref(false)
const inputEl = ref(null), kpEl = ref(null), wrapEl = ref(null)
const kpStyle = ref({ left: '0px', top: '0px' })
const mobileQuery = window.matchMedia('(max-width: 1000px), (pointer: coarse)')
const mobileKeyboard = ref(mobileQuery.matches)
function onInputDeviceChange(event) { mobileKeyboard.value = event.matches; nextTick(positionKeypad) }
function setValue(v) { emit('update:modelValue', v) }
function press(ch) {
  if (props.disabled) return
  if (ch === 'DEL') { setValue(props.modelValue.slice(0, -1)); return }
  if (ch === '清空') { setValue(''); return }
  if (props.modelValue.length >= props.maxlength) return
  setValue(props.modelValue + ch)
  nextTick(() => inputEl.value?.focus({ preventScroll: true }))
}
function openKeypad() {
  if (props.disabled) return
  kpShow.value = true
  nextTick(positionKeypad)
}
function closeKeypad() { kpShow.value = false }
function positionKeypad() {
  if (!kpShow.value || !wrapEl.value) return
  if (mobileKeyboard.value) { kpStyle.value = {}; return }
  const r = wrapEl.value.getBoundingClientRect()
  const w = (kpEl.value && kpEl.value.offsetWidth) || 196
  const h = (kpEl.value && kpEl.value.offsetHeight) || 224
  let left = Math.max(8, Math.min(r.left, window.innerWidth - w - 8))
  let top = r.bottom + 8
  if (top + h > window.innerHeight - 8) top = Math.max(8, r.top - h - 8)
  kpStyle.value = { left: left + 'px', top: top + 'px' }
}
function onDocMouseDown(e) {
  if (!kpShow.value) return
  if (wrapEl.value?.contains(e.target) || kpEl.value?.contains(e.target)) return
  closeKeypad()
}
function onKeydown(e) {
  if (e.key === 'Escape') { closeKeypad(); return }
  if (e.key === 'Enter') { e.preventDefault(); closeKeypad(); emit('enter') }
}
watch(() => props.disabled, value => { if (value) closeKeypad() })
onMounted(() => {
  mobileQuery.addEventListener('change', onInputDeviceChange)
  document.addEventListener('pointerdown', onDocMouseDown)
  window.addEventListener('resize', positionKeypad)
  window.addEventListener('scroll', positionKeypad, true)
})
onBeforeUnmount(() => {
  mobileQuery.removeEventListener('change', onInputDeviceChange)
  document.removeEventListener('pointerdown', onDocMouseDown)
  window.removeEventListener('resize', positionKeypad)
  window.removeEventListener('scroll', positionKeypad, true)
})
</script>

<template>
  <div ref="wrapEl" :class="{ 'mobile-keyboard-open': mobileKeyboard && kpShow }">
    <n-input
      ref="inputEl"
      class="room-input"
      :value="modelValue"
      :placeholder="placeholder"
      :maxlength="maxlength"
      :readonly="mobileKeyboard"
      :disabled="disabled"
      :input-props="{ autocomplete: 'off', 'aria-label': '房间号', inputmode: 'none' }"
      @update:value="setValue"
      @focus="openKeypad"
      @click="openKeypad"
      @keydown="onKeydown"
    >
      <template #prefix><n-icon><HomeOutline /></n-icon></template>
    </n-input>
    <Teleport to="body">
      <div v-if="kpShow" ref="kpEl" class="keypad keypad-num" :class="{ 'keypad-mobile': mobileKeyboard }" :style="mobileKeyboard ? {} : kpStyle" role="group" aria-label="房间号数字键盘" @pointerdown.prevent>
        <div v-if="mobileKeyboard" class="keypad-toolbar">
          <span>输入房间号</span>
          <button type="button" aria-label="收起数字键盘" @click="closeKeypad">收起</button>
        </div>
        <div class="kp-grid kp-num">
          <div v-for="(row, ri) in NUM_ROWS" :key="ri" class="kp-row">
            <button
              v-for="ch in row"
              :key="ch"
              type="button"
              :class="{ del: ch === 'DEL', sp: ch === '清空' }"
              :aria-label="ch === 'DEL' ? '退格' : ch === '清空' ? '清空房间号' : ch"
              @click="press(ch)"
            >{{ ch === 'DEL' ? '⌫' : ch }}</button>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

import definitions from '../../shared/plate-types.json'
import { isValidPlate, normalizePlate } from './plates'

const letters = 'ABCDEFGHJKLMNPQRSTUVWXYZ'
const digits = '0123456789'
const tokens = { P: definitions.provinces, L: letters, A: letters + digits, N: digits, E: 'ABCDEFGHJK' }
const formats = definitions.types.flatMap(type => type.inputFormats.map(format =>
  Array.from(format, token => tokens[token] || token)
))

// Empty slots stay in place. Never drop characters and shift the rest to the left.
export function compatiblePlateSlots(slots) {
  return formats.some(format => slots.every((ch, i) => !ch || (format[i] && format[i].includes(ch))))
}

export function canInputPlateChar(slots, index, value) {
  const ch = String(value || '').normalize('NFKC').toUpperCase()
  if (Array.from(ch).length !== 1) return false
  const next = [...slots]
  next[index] = ch
  return compatiblePlateSlots(next)
}

const separator = /[\s\p{P}\p{S}\u200B-\u200D\u2060\uFEFF]/u
const extractionPatterns = formats.map(format => new RegExp(
  format.map(chars => `[${chars}]`).join(separator.source + '*'), 'gu'
))

export function extractPlateCandidates(value) {
  // Preserve surrounding words and boundaries while tolerating separators inside a plate.
  const text = String(value || '').normalize('NFKC').toUpperCase()
    .replace(/[OI]/g, ch => ch === 'O' ? '0' : '1')
  const matches = []
  for (const pattern of extractionPatterns) {
    for (const match of text.matchAll(pattern)) {
      const plate = normalizePlate(match[0])
      const before = text.slice(0, match.index)
        .replace(new RegExp(separator.source + '*$', 'u'), '').slice(-1)
      const after = text.slice(match.index + match[0].length)
        .replace(new RegExp('^' + separator.source + '*', 'u'), '')
      // Do not salvage the last six digits of a longer code, or truncate an overlong plate.
      if (/^[0-9]/.test(plate) && /[A-Z0-9]/.test(before)) continue
      if (/^[A-Z0-9使领学警港澳挂]/.test(after)) continue
      if (isValidPlate(plate) && compatiblePlateSlots(Array.from(plate))) matches.push({ plate, index: match.index })
    }
  }
  matches.sort((a, b) => a.index - b.index || b.plate.length - a.plate.length)
  return [...new Set(matches.map(match => match.plate))]
}

export function recognizePlate(value) {
  const candidates = extractPlateCandidates(value)
  return candidates.length === 1 ? candidates[0] : null
}

export function plateSlotsFromValue(value, length = 8) {
  const plate = normalizePlate(value)
  if (plate.length > length || !compatiblePlateSlots(Array.from(plate))) return null
  return Array.from({ length }, (_, i) => plate[i] || '')
}

export function contiguousPlateValue(slots) {
  const end = slots.findLastIndex(Boolean)
  const used = slots.slice(0, end + 1)
  return used.every(Boolean) ? used.join('') : ''
}

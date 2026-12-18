export function formatRecordTime(value) {
  const text = String(value || '').trim()
  const match = text.match(/^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})[ T](\d{1,2}):(\d{2})/)
  if (!match) return text
  const pad = (part) => String(part).padStart(2, '0')
  return `${match[1].slice(-2)}/${pad(match[2])}/${pad(match[3])} ${pad(match[4])}:${match[5]}`
}

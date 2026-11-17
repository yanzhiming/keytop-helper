import definitions from '../../shared/plate-types.json'
export const plateTypes = definitions.types.map(type => ({
  ...type,
  regex: new RegExp(type.pattern.replaceAll('{P}', '[' + definitions.provinces + ']'))
}))
export function normalizePlate(value) {
  return String(value || '').normalize('NFKC').toUpperCase()
    .replace(/[\s\p{P}\p{S}\u200B-\u200D\u2060\uFEFF]/gu, '')
}
export function getPlateType(value) {
  const plate = normalizePlate(value)
  return plateTypes.find(type => type.regex.test(plate)) || null
}
export function isValidPlate(value) { return !!getPlateType(value) }

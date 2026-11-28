import { test, before, after } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import { createSSRApp, h } from 'vue'
import { renderToString } from '@vue/server-renderer'
let vite, PlateBadge, plates, input
before(async () => {
  vite = await createServer({ server: { middlewareMode: true }, optimizeDeps: { noDiscovery: true, include: [] }, appType: 'custom' })
  PlateBadge = (await vite.ssrLoadModule('/src/components/PlateBadge.vue')).default
  plates = await vite.ssrLoadModule('/src/plates.js')
  input = await vite.ssrLoadModule('/src/plate-input.js')
})
after(async () => { await vite?.close() })

test('each supported plate renders its classified color in the ledger badge', async () => {
  for (const type of plates.plateTypes) {
    const html = await renderToString(createSSRApp({ render: () => h(PlateBadge, { plate: type.example }) }))
    assert(html.includes('plate-' + type.theme), type.id)
    assert(html.includes(type.label), type.id)
  }
})
test('police marker is red and diplomatic marker uses the black and white style', async () => {
  const police = await renderToString(createSSRApp({ render: () => h(PlateBadge, { plate: '浙A1234警' }) }))
  assert.match(police, /class="plate-red[^"]*">警/)
  const embassy = await renderToString(createSSRApp({ render: () => h(PlateBadge, { plate: '123456使' }) }))
  assert(embassy.includes('plate-black'))
  assert(!embassy.includes('class="plate-red'))
})
test('plate normalization tolerates separators without changing type', () => {
  assert.equal(plates.getPlateType('浙·A 1234学').id, 'learner')
  assert.equal(plates.getPlateType('浙A12345D').id, 'energy-large')
  assert.equal(plates.getPlateType('浙AD12345').id, 'energy-small')
  assert.equal(plates.getPlateType('WPC12345'), null)
})

test('paste recognizes a full plate with separators, whitespace and full-width characters', () => {
  for (const text of ['浙·A1 23  4Z', ' 浙Ａ１２３４ｚ ', '浙\u200b·A-1_2.3/4Z', '浙（A）1，2、3。4·Z']) {
    assert.equal(input.recognizePlate(text), '浙A1234Z', text)
  }
  for (const type of plates.plateTypes) assert.equal(input.recognizePlate(type.example), type.example, type.id)
})

test('paste rejects missing province, invalid position and multiple plates without truncating', () => {
  for (const text of ['ABC123', 'A12345', '浙112345', '浙I12345', '浙O12345', '浙A1234', '浙A1234567', '浙A12错34Z', '浙A1234Z/沪B12345', '浙 A 1 2 3 4 5 6 7', '1 2 3 4 5 6 7使']) {
    assert.equal(input.recognizePlate(text), null, text)
  }
  assert.equal(input.plateSlotsFromValue('ABC123'), null)
})

test('paste extracts the complete plate from everyday Chinese sentences', () => {
  assert.equal(input.recognizePlate('帮我输一下车牌号码苏U906jz。'), '苏U906JZ')
  assert.equal(input.recognizePlate('浙aa12345车子要出去。'), '浙AA12345')
  assert.equal(input.recognizePlate('给我录一下车牌，京b1234警现在就要出去。'), '京B1234警')
  assert.equal(input.recognizePlate('客人的车牌是浙·a o1 i0 z，麻烦登记一下。'), '浙A0110Z')
  assert.equal(input.recognizePlate('浙A1234Z已'), '浙A1234Z')
  assert.equal(input.recognizePlate('没有车牌，房间12345，电话13800138000'), null)
  for (const type of plates.plateTypes) assert.equal(input.recognizePlate(`请登记车牌${type.example}，谢谢。`), type.example, type.id)
})

test('extraction deduplicates repetitions and keeps separate vehicles for explicit selection', () => {
  assert.deepEqual(input.extractPlateCandidates('苏U906jz已经登记了，苏U906JZ再核对一下。'), ['苏U906JZ'])
  assert.deepEqual(input.extractPlateCandidates('苏U906JZ和浙AA12345要出去，还有京B1234警。'), ['苏U906JZ', '浙AA12345', '京B1234警'])
  assert.deepEqual(input.extractPlateCandidates('苏U906JZ浙AA12345'), ['苏U906JZ', '浙AA12345'])
  assert.deepEqual(input.extractPlateCandidates('苏U906JZ / 浙AA12345'), ['苏U906JZ', '浙AA12345'])
  assert.equal(input.recognizePlate('浙AA12345'), '浙AA12345')
})

test('paste corrects O/0 and I/1 transcription while preserving real digits and validating issuing codes', () => {
  assert.equal(input.recognizePlate('浙·a o 1 i 0 z'), '浙A0110Z')
  assert.equal(input.recognizePlate('浙A１２ｏ４ｉ'), '浙A12041')
  assert.equal(input.recognizePlate('浙AI234学'), '浙A1234学')
  assert.equal(input.recognizePlate('使O123I6'), '使012316')
  assert.equal(input.recognizePlate('O234I6使'), '023416使')
  assert.equal(input.recognizePlate('浙A01234'), '浙A01234')
  assert.equal(input.recognizePlate('浙112345'), null)
  assert.equal(input.recognizePlate('浙O12345'), null)
})

test('slot restrictions keep province, issuing letter and special markers in compatible positions', () => {
  const blank = Array(8).fill('')
  assert.equal(input.canInputPlateChar(blank, 0, 'A'), false)
  assert.equal(input.canInputPlateChar(blank, 0, '浙'), true)
  // Digit-only issuing codes are valid for consulate plates; ordinary plates still require a letter.
  assert.equal(input.canInputPlateChar(['浙', ...blank.slice(1)], 1, '1'), true)
  assert.equal(input.canInputPlateChar(Array.from('浙A1234Z').concat(''), 1, '1'), false)
  assert.equal(input.canInputPlateChar(['浙', ...blank.slice(1)], 1, 'a'), true)
  assert.equal(input.canInputPlateChar(['浙', 'A', ...blank.slice(2)], 2, '学'), false)
  assert.equal(input.canInputPlateChar(Array.from('浙A1234'), 6, '学'), true)
  assert.equal(input.canInputPlateChar(Array.from('浙A1234'), 6, '港'), false)
  assert.equal(input.canInputPlateChar(Array.from('粤Z1234'), 6, '港'), true)
  assert.equal(input.canInputPlateChar(Array.from('使12345'), 6, 'A'), false)
  assert.equal(input.canInputPlateChar(Array.from('使12345'), 6, '6'), true)
  assert.equal(input.canInputPlateChar(blank, 0, '浙江'), false)
})

test('deleting a middle slot cannot turn an eight-character plate into a different valid plate', () => {
  const slots = Array.from('浙AD12345')
  slots[1] = ''
  assert.equal(input.contiguousPlateValue(slots), '')
  assert.equal(input.contiguousPlateValue(Array.from('浙A1234Z').concat('')), '浙A1234Z')
  assert.equal(input.contiguousPlateValue(Array(8).fill('')), '')
})

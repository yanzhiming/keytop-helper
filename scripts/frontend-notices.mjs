import fs from 'node:fs'
import path from 'node:path'

// Build-time only. The application and release builder do not require Node.js.
const root = path.resolve(import.meta.dirname, '..')
const lock = JSON.parse(fs.readFileSync(path.join(root, 'frontend/package-lock.json')))
const license = name => fs.readFileSync(path.join(root, 'licenses/frontend', name + '.txt'), 'utf8')
const mitTerms = license('css-render').slice(license('css-render').indexOf('Permission is hereby granted'))
const sections = []
for (const [name, metadata] of Object.entries(lock.packages).sort()) {
  if (!name || metadata.dev || metadata.optional) continue
  const folder = path.join(root, 'frontend', name)
  const pkg = JSON.parse(fs.readFileSync(path.join(folder, 'package.json')))
  const files = fs.readdirSync(folder).filter(file => /^(license|licence|copying|copyright)/i.test(file) && fs.statSync(path.join(folder, file)).isFile())
  let text = files.map(file => fs.readFileSync(path.join(folder, file), 'utf8')).join('\n')
  if (!text && (pkg.name === 'css-render' || pkg.name.startsWith('@css-render/'))) {
    text = 'Source: https://github.com/07akioni/css-render/blob/master/LICENSE\n' + license('css-render')
  }
  if (!text && ['vdirs', '@vicons/ionicons5'].includes(pkg.name)) {
    text = `Package metadata: author ${pkg.author}; license ${pkg.license}.\nThe npm package does not contain a standalone license file. MIT terms:\n${mitTerms}`
    if (pkg.name === '@vicons/ionicons5') text += '\nIcon source: https://github.com/ionic-team/ionicons/blob/v5.5.4/LICENSE\n' + license('ionicons')
  }
  if (!text) throw new Error('Missing license: ' + name)
  sections.push(`=== ${pkg.name} ${pkg.version} ===\n${text}`)
}
fs.writeFileSync(path.join(root, 'frontend-notices.txt'), sections.join('\n\n'))
console.log(`Collected ${sections.length} frontend dependency notices`)

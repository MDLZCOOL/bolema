// Run after npm ci and the web build, from the repository root.
const fs = require('node:fs')
const path = require('node:path')
const { execFileSync } = require('node:child_process')
const texts = new Map()
function collect(name, folder) {
  const files = fs
    .readdirSync(folder)
    .filter((f) => /^(licen[sc]e|notice)([.-]|$)/i.test(f))
    .sort()
  if (!files.length) throw new Error('Missing license for ' + name)
  for (const file of files) {
    const text = fs.readFileSync(path.join(folder, file), 'utf8').replace(/\r\n/g, '\n').trim()
    if (!texts.has(text)) texts.set(text, [])
    texts.get(text).push(name + ' / ' + file)
  }
}
const modules = execFileSync(
  'go',
  [
    'list',
    '-deps',
    '-f',
    '{{if .Module}}{{.Module.Path}} {{.Module.Version}} {{.Module.Dir}}{{end}}',
    './src/cmd/bolema',
  ],
  { encoding: 'utf8' },
)
for (const line of [...new Set(modules.split(/\r?\n/))].sort()) {
  const match = line.match(/^(\S+) (v\S+) (.+)$/)
  if (match) collect(match[1] + '@' + match[2], match[3])
}
collect('Go runtime', execFileSync('go', ['env', 'GOROOT'], { encoding: 'utf8' }).trim())
const packages = require('../src/web/package-lock.json').packages
for (const key of Object.keys(packages).sort()) {
  if (!key || (packages[key].dev && key !== 'node_modules/tailwindcss')) continue
  collect(key.split('node_modules/').pop() + '@' + packages[key].version, path.join('src/web', key))
}
let output =
  '# Third-party notices\n\nGenerated with scripts/notices.cjs. FFmpeg is supplied separately.\n'
for (const [text, names] of texts)
  output +=
    '\n## ' +
    names[0].split(' / ')[0] +
    '\n\n' +
    names.map((n) => '- ' + n).join('\n') +
    '\n\n~~~text\n' +
    text +
    '\n~~~\n'
fs.writeFileSync('THIRD_PARTY_NOTICES.md', output)

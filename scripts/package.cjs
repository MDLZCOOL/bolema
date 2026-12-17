// Build a versioned archive and test the executable unpacked from that archive.
const fs = require('node:fs')
const path = require('node:path')
const { execFileSync } = require('node:child_process')
const { version } = require('../src/web/package.json')
const { packages } = require('../src/web/package-lock.json')
process.chdir(path.resolve(__dirname, '..'))
const target = process.argv[2]
const native = {
  'win32-x64': 'windows-amd64',
  'linux-x64': 'linux-amd64',
  'linux-arm64': 'linux-arm64',
}[process.platform + '-' + process.arch]
if (!native || target !== native)
  throw new Error('Expected native target ' + native + ', got ' + target)
if (!/^\d+\.\d+\.\d+(?:-[a-zA-Z0-9.-]+)?$/.test(version) || packages[''].version !== version)
  throw new Error('Invalid or inconsistent package version')
const tag = process.env.GITHUB_REF
if (tag?.startsWith('refs/tags/') && tag !== 'refs/tags/v' + version)
  throw new Error('Expected tag v' + version)
const windows = target.startsWith('windows')
const exe = windows ? 'bo-le-ma.exe' : 'bo-le-ma'
const name = 'bo-le-ma-v' + version + '-' + target
const archive = path.resolve('bin', name + (windows ? '.zip' : '.tar.gz'))
fs.mkdirSync('bin', { recursive: true })
const tmp = fs.mkdtempSync(path.resolve('bin', 'package-'))
const stage = path.join(tmp, name)
const check = path.join(tmp, 'check')
const run = (cmd, args, opts = {}) => execFileSync(cmd, args, { stdio: 'inherit', ...opts })
try {
  fs.mkdirSync(stage)
  fs.mkdirSync(check)
  for (const item of [
    'README.md',
    'LICENSE',
    'NOTICE',
    'THIRD_PARTY_NOTICES.md',
    'SECURITY.md',
    'CONTRIBUTING.md',
    'CHANGELOG.md',
    'docs',
    ...(windows ? [] : ['deploy']),
  ]) {
    fs.cpSync(item, path.join(stage, item), { recursive: true })
  }
  run(
    'go',
    [
      'build',
      '-trimpath',
      '-buildvcs=false',
      '-ldflags=-s -w',
      '-o',
      path.join(stage, exe),
      './src/cmd/bolema',
    ],
    { env: { ...process.env, CGO_ENABLED: '0' } },
  )
  run('tar', [windows ? '-acf' : '-czf', archive, '-C', tmp, name])
  run('tar', ['-xf', archive, '-C', check])
  run(process.execPath, ['src/web/smoke.cjs'], {
    env: { ...process.env, BOLEMA_TEST_BINARY: path.join(check, name, exe) },
  })
  console.log('Verified', archive)
} finally {
  fs.rmSync(tmp, { recursive: true, force: true })
}

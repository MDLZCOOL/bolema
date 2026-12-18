// Build a versioned archive and test the executable unpacked from that archive.
const fs = require('node:fs')
const path = require('node:path')
const { execFileSync } = require('node:child_process')
process.chdir(path.resolve(__dirname, '..'))
const target = process.argv[2]
if (!/^(linux-(amd64|arm64|arm|riscv64|i386)|windows-(amd64|arm64|i386))$/.test(target))
  throw new Error('Unsupported target: ' + target)
const [os, arch] = target.split('-')
const goarch = arch === 'i386' ? '386' : arch
const ref = process.env.GITHUB_REF || ''
const tag = ref.startsWith('refs/tags/') ? ref.slice('refs/tags/'.length) : 'dev'
if (
  ref.startsWith('refs/tags/') &&
  !/^v\d+\.\d+\.\d+(?:-[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)*)?$/.test(tag)
)
  throw new Error('Expected a tag like v1.2.3 or v1.2.3-rc.1')
const windows = target.startsWith('windows')
const exe = windows ? 'bolema.exe' : 'bolema'
const name = 'bolema-' + tag + '-' + target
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
    'THIRD_PARTY_NOTICES.md',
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
      '-ldflags=-s -w -X bolema/src/web.Version=' + tag,
      '-o',
      path.join(stage, exe),
      './src/cmd/bolema',
    ],
    { env: { ...process.env, CGO_ENABLED: '0', GOOS: os, GOARCH: goarch, GOARM: '7' } },
  )
  run('tar', [windows ? '-acf' : '-czf', archive, '-C', tmp, name])
  run('tar', ['-xf', archive, '-C', check])
  const binary = path.join(check, name, exe)
  const info = execFileSync('go', ['version', '-m', binary], { encoding: 'utf8' })
  for (const setting of ['GOOS=' + os, 'GOARCH=' + goarch, 'CGO_ENABLED=0']) {
    if (!info.split(/\r?\n/).some((line) => line.endsWith('\t' + setting)))
      throw new Error('Unexpected binary metadata: ' + setting)
  }
  if (!fs.readFileSync(binary).equals(fs.readFileSync(path.join(stage, exe))))
    throw new Error('Archive changed the executable')
  if (target === 'windows-arm64' && process.arch !== 'arm64') {
    console.log('Verified Windows ARM64 archive and build metadata only')
  } else {
    const emulator = {
      'linux-arm': 'qemu-arm',
      'linux-riscv64': 'qemu-riscv64',
      'linux-i386': 'qemu-i386',
    }[target]
    const args = emulator ? [binary, '--version'] : ['--version']
    if (execFileSync(emulator || binary, args, { encoding: 'utf8' }).trim() !== tag)
      throw new Error('Binary version mismatch')
    if (!emulator) {
      run(process.execPath, ['src/web/smoke.cjs'], {
        env: { ...process.env, BOLEMA_TEST_BINARY: binary, BOLEMA_EXPECT_VERSION: tag },
      })
    }
  }
  console.log('Verified', archive)
} finally {
  fs.rmSync(tmp, { recursive: true, force: true })
}

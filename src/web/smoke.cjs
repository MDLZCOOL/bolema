const { chromium } = require('playwright')
const assert = require('node:assert/strict')
const fs = require('node:fs'),
  os = require('node:os'),
  path = require('node:path')
const { spawn, execFileSync } = require('node:child_process')
;(async () => {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'bolema-smoke-'))
  const exe =
    process.env.BOLEMA_TEST_BINARY ||
    path.join(temp, process.platform === 'win32' ? 'server.exe' : 'server')
  if (!process.env.BOLEMA_TEST_BINARY)
    execFileSync('go', ['build', '-o', exe, './src/cmd/bolema'], {
      cwd: path.resolve(__dirname, '../..'),
    })
  const port = 19000 + Math.floor(Math.random() * 5000)
  const server = spawn(exe, ['-port', String(port), '-data', temp, '-lan', 'off'], {
    windowsHide: true,
  })
  let browser
  try {
    browser = await chromium.launch({
      channel: process.env.TEST_BROWSER || (process.platform === 'win32' ? 'msedge' : undefined),
      headless: true,
    })
    const p = await browser.newPage({ locale: 'zh-CN', reducedMotion: 'reduce' })
    const preview = async (name) => {
      if (!process.env.BOLEMA_SCREENSHOTS) return
      await p.waitForTimeout(600)
      await p.screenshot({
        path: path.resolve(__dirname, '../../docs', name + '.png'),
        animations: 'disabled',
        fullPage: true,
      })
    }
    const errors = []
    p.on('pageerror', (e) => errors.push(e.message))
    const btn = (name) => p.getByRole('button', { name, exact: true }).first()
    await p.addInitScript(() => {
      if (!localStorage.getItem('migrated')) {
        localStorage.setItem('migrated', 'true')
        localStorage.setItem(
          'bolema.demo.v1',
          JSON.stringify({
            streamers: [{ id: 'demo-1', link: '', name: 'DEMO' }],
            clips: [{}],
            prefs: { displayName: '本机测试' },
          }),
        )
      }
    })
    for (let i = 0; i < 100; i++) {
      try {
        if ((await fetch('http://127.0.0.1:' + port + '/')).ok) break
      } catch {}
      await new Promise((r) => setTimeout(r, 100))
    }
    await p.goto('http://127.0.0.1:' + port + '/')
    assert.equal((await p.locator('.remember').innerText()).trim(), '记住我')
    assert.equal(await p.title(), '登录 · 播了吗')
    await preview('login')
    await p.locator('#username').fill('admin')
    await p.locator('#password').fill('password')
    await btn('登录').click()
    await p.getByText('正在连接服务').waitFor({ state: 'hidden' })
    assert.equal(await p.getByText('监控服务在线').count(), 0)
    await p.getByText('还没有关注的主播').waitFor()
    assert.equal(await p.locator('article').count(), 0)
    assert.equal(await p.evaluate(() => localStorage.getItem('bolema.demo.v1')), null)
    await btn('添加主播').click()
    await p.getByPlaceholder('粘贴 B 站直播间链接').fill('https://invalid.example/1')
    assert.ok(await btn('确认添加').isDisabled())
    await p.keyboard.press('Escape')
    assert.equal(await p.title(), '概览 · 播了吗')
    assert.equal(await p.locator('aside .fold').count(), 0)
    const routes = {
      概览: '/',
      主播管理: '/streamers',
      录像库: '/library',
      历史记录: '/history',
      数据统计: '/analytics',
      系统设置: '/settings',
    }
    for (const [name, path] of Object.entries(routes)) {
      await btn(name).click()
      await p.waitForFunction((name) => document.title === name + ' · 播了吗', name)
      assert.equal(new URL(p.url()).pathname, path)
      await p.reload()
      await p.waitForFunction((name) => document.title === name + ' · 播了吗', name)
    }
    await p.goBack()
    await p.waitForFunction(() => document.title === '数据统计 · 播了吗')
    await p.goForward()
    await p.waitForFunction(() => document.title === '系统设置 · 播了吗')
    await btn('数据统计').click()
    await p.waitForFunction(() => document.title === '数据统计 · 播了吗')
    await btn('系统设置').click()
    await p.waitForFunction(() => document.title === '系统设置 · 播了吗')
    assert.equal(await btn('常规').count(), 0)
    assert.equal(await p.locator('.settings h2').innerText(), '监控')
    await btn('录制与存储').click()
    await p.locator('.storage-box select').waitFor()
    assert.equal(await p.locator('.storage-box input').inputValue(), path.join(temp, 'recordings'))
    assert.equal(new URL(p.url()).search, '?tab=recording')
    await p.reload()
    await p.locator('.storage-box select').waitFor()
    const direct = await browser.newPage()
    try {
      await direct.goto(p.url())
      await direct.locator('#username').fill('admin')
      await direct.locator('#password').fill('password')
      await direct.getByRole('button', { name: '登录', exact: true }).click()
      await direct.locator('.storage-box select').waitFor()
      assert.equal(direct.url(), p.url())
    } finally {
      await direct.close()
    }
    if (process.env.BOLEMA_SCREENSHOTS) {
      // Keep machine paths and disk labels out of public documentation.
      await p.route('**/api/rooms', async (route) => {
        const response = await route.fetch()
        const json = await response.json()
        const folder = '/srv/bolema/recordings'
        Object.assign(json, {
          defaultPath: folder,
          storage: { path: folder, mount: '/' },
          volumes: [{ root: '/', name: '系统盘', free: 96, total: 128 }],
        })
        await route.fulfill({ response, json })
      })
      await p.reload()
      await btn('系统设置').click()
      await btn('录制与存储').click()
      await p
        .locator('.storage-box .desc')
        .first()
        .filter({ hasText: '/srv/bolema/recordings' })
        .waitFor()
      await preview('recording')
    }
    await btn('关于项目').click()
    await p
      .getByText('播了吗 ' + (process.env.BOLEMA_EXPECT_VERSION || 'dev'), { exact: true })
      .waitFor({ timeout: 5000 })
    assert.equal(
      await p.locator('.settings .hint').innerText(),
      '一款轻量级、自托管的直播监控与录制工具，支持B站开播提醒、自动录制、弹幕保存及录像管理。',
    )
    assert.equal(await p.getByText('实时监控 · Go / SQLite / FFmpeg').count(), 0)
    const prefixes = []
    await p.route('**/api/update', async (route) => {
      prefixes.push(route.request().postDataJSON().mirror)
      await route.fulfill({ json: { latest: 'v1.4.0', status: 'available' } })
    })
    await btn('检查更新').click()
    await p.getByText('发现新版本 · v1.4.0').waitFor({ timeout: 5000 })
    const mirrorToggle = p.getByRole('switch', { name: '使用 GitHub 镜像' })
    await mirrorToggle.click()
    await p.getByLabel('镜像地址').fill('https://mirror.example.com/')
    await btn('检查更新').click()
    await p.getByText('发现新版本 · v1.4.0').waitFor({ timeout: 5000 })
    assert.deepEqual(prefixes, ['', 'https://mirror.example.com/'])
    await mirrorToggle.click()
    await btn('登录与安全').click()
    assert.equal(
      await p.locator('.account-settings .desc').innerText(),
      '只修改用户名时，新密码留空即可。',
    )
    await btn('消息推送').click()
    const bt = p.locator('.integration').filter({ hasText: 'BotTalk 微信' })
    await bt.getByRole('button', { name: '配置' }).click()
    await p.locator('input[name=secret]').fill('ExampleKey')
    await btn('保存').click()
    await bt.getByText('已停用').waitFor({ timeout: 5000 })
    const rule = (name) => p.getByRole('switch', { name, exact: true })
    await p.getByLabel('开播消息模板').waitFor()
    await rule('下播提醒').click()
    assert.equal(await p.getByLabel('下播消息模板').count(), 0)
    await rule('下播提醒').click()
    await rule('开播提醒').click()
    assert.equal(await p.getByLabel('开播消息模板').count(), 0)
    await p.getByLabel('下播消息模板').fill('已结束 {下播时间}')
    await btn('保存规则').click()
    await btn('保存规则').evaluate((el) => el.blur())
    await p.waitForFunction(() => !document.querySelector('.integrations .end .primary')?.disabled)
    await p.reload()
    await p.getByLabel('下播消息模板').waitFor()
    assert.equal(await p.getByLabel('下播消息模板').inputValue(), '已结束 {下播时间}')
    assert.equal(await p.getByLabel('开播消息模板').count(), 0)
    assert.equal(await btn('预览消息').count(), 0)
    const message = p
      .locator('.notice-rule')
      .filter({ has: rule('下播提醒') })
      .locator('.notice-preview div')
    assert.equal(
      await message.innerText(),
      '「播了吗」\n===下播提醒===\n已结束 2026年12月18日22时30分00秒',
    )
    await p.getByLabel('下播消息模板').fill('主播 {主播}\n{录制状态}')
    const expected = '「播了吗」\n===下播提醒===\n主播 主播昵称\n已录制结束'
    await message.filter({ hasText: expected }).waitFor({ timeout: 5000 })
    assert.equal(await message.innerText(), expected)
    await rule('下播提醒').click()
    assert.equal(await message.count(), 0)
    assert.match(
      await p
        .locator('.notice-rule')
        .filter({ has: rule('录制结束提醒') })
        .locator('.notice-preview div')
        .innerText(),
      /文件大小 1.25 GB.*录制时间.*剩余内存/s,
    )
    await rule('录制结束提醒').click()
    assert.match(await p.getByLabel('录制开始消息模板').inputValue(), /画质：{画质信息}/)
    assert.equal(await p.getByLabel('录制结束消息模板').count(), 0)
    await rule('录制结束提醒').click()
    await rule('录制开始提醒').click()
    await p.getByLabel('录制结束消息模板').waitFor()
    for (const w of [360, 390, 768, 1024, 1440]) {
      await p.setViewportSize({ width: w, height: 850 })
      for (const n of ['概览', '主播管理', '录像库', '历史记录']) {
        await btn(n).click()
        await p.waitForFunction((name) => document.title === name + ' · 播了吗', n)
        assert.ok(await p.evaluate(() => document.body.scrollWidth <= innerWidth))
      }
    }
    assert.deepEqual(errors, [])
    console.log('PASS: empty server, migration, link validation, notification preview and layouts')
  } finally {
    if (browser) await browser.close()
    if (server.exitCode === null) {
      const stopped = new Promise((r) => server.once('exit', r))
      server.kill()
      await stopped
    }
    fs.rmSync(temp, { recursive: true, force: true })
  }
})()

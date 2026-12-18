import { qualities } from './model'
import { AccountSettings } from './auth'
import { useState } from 'react'
import { Integrations } from './integrations'
import { Check, ChevronRight, RefreshCw, ExternalLink } from 'lucide-react'
import { Toggle, Events } from './ui'
import { type Settings, type Data } from './model'
const sections = [
  '监控',
  '录制与存储',
  '消息推送',
  '平台账号',
  '外观',
  '登录与安全',
  '系统日志',
  '关于项目',
]
const build = document.querySelector<HTMLMetaElement>('meta[name="bolema-version"]')?.content
const version = build?.startsWith('v') ? build : 'dev'

export function Preferences({
  area,
  set,
  data,
  savePath,
  p,
  update,

  logs,
}: {
  area: number
  set: (tab: number) => void
  data: Data
  savePath: (path: string, mount: string) => Promise<void>
  p: Settings
  update: (patch: Partial<Settings>) => void

  logs: Data['logs']
}) {
  function field(label: string, k: keyof Settings, options?: string[]) {
    const v = p[k]
    const patch = (val: unknown) => update({ [k]: val })
    if (typeof v === 'boolean')
      return <Toggle label={label} checked={v} onChange={() => patch(!v)} />
    return (
      <label>
        {label}
        {options ? (
          <select value={v} onChange={(e) => patch(e.target.value)}>
            {options.map((o) => (
              <option key={o}>{o}</option>
            ))}
          </select>
        ) : typeof v === 'number' ? (
          <input
            type="number"
            min={k === 'interval' ? 5 : 0}
            defaultValue={v}
            onBlur={(e) => {
              const val = Math.min(
                k === 'interval' ? 86400 : 100000,
                Math.max(k === 'interval' ? 5 : 1, Math.floor(+e.target.value)),
              )
              e.target.value = String(val)
              patch(val)
            }}
          />
        ) : (
          <input maxLength={180} value={v} onChange={(e) => patch(e.target.value)} />
        )}
      </label>
    )
  }
  return (
    <div className="prefs">
      <div className="tabs">
        {sections.map((label, i) => (
          <button key={i} className={i === area ? 'selected' : ''} onClick={() => set(i)}>
            {label}
            <ChevronRight size={16} />
          </button>
        ))}
      </div>
      <section key={area} className="panel lower settings">
        <h2>{sections[area]}</h2>
        {area === 0 && (
          <>
            {field('检测间隔（秒，最短 5 秒）', 'interval')}
            <p className="desc">连续两次确认下播后结束本场。</p>
          </>
        )}
        {area === 1 && (
          <>
            {field('默认画质', 'quality', qualities)}
            {field('优先编码', 'codec', ['H.264', 'H.265'])}
            {field('优先使用 B 站登录账号取流', 'login')}
            {field('指定画质不可用时允许降级', 'fallback')}
            <p className="desc">
              最高可用会自动选择常规画质。杜比需单独选择。关闭降级后，指定档位不可用时将停止本次取流。
            </p>
            <StoragePanel key={data.storage?.path} data={data} save={savePath} />
            {field('预留空间（GB）', 'reserve')}
            <p className="desc">空间低于预留值会停止录制，不会自动删除旧文件。</p>
          </>
        )}
        {(area === 2 || area === 3) && (
          <Integrations accountMode={area === 3} p={p} update={update} />
        )}
        {area === 4 && (
          <>
            {field('显示模式', 'theme', ['浅色', '深色', '跟随系统'])}
            <label>主题色</label>
            <div className="row colors">
              {['#7454ba', '#456598', '#218570', '#b4597c', '#a55d3e'].map((c) => (
                <button
                  key={c}
                  aria-label={c}
                  onClick={() => update({ accent: c })}
                  style={{ background: c }}
                >
                  {p.accent === c && <Check />}
                </button>
              ))}
              <input
                type="color"
                aria-label="自定义颜色"
                value={p.accent}
                onChange={(e) => update({ accent: e.target.value })}
              />
            </div>
          </>
        )}
        {area === 5 && <AccountSettings />}
        {area === 6 && (
          <>
            <p className="desc">最近 20 条事件</p>
            <Events full items={logs.slice(0, 20)} />
          </>
        )}
        {area === 7 && (
          <div className="integrations">
            <h3>播了吗 {version}</h3>
            <p className="hint">
              一款轻量级、自托管的直播监控与录制工具，支持B站开播提醒、自动录制、弹幕保存及录像管理。
            </p>
            <UpdateCheck />
          </div>
        )}
      </section>
    </div>
  )
}

function StoragePanel({
  data,
  save,
}: {
  data: Data
  save: (path: string, mount: string) => Promise<void>
}) {
  const { storage, volumes = [], defaultPath = '', online } = data
  const [mount, choose] = useState(storage?.mount || '')
  const [path, input] = useState(storage?.path || '')
  const [busy, setBusy] = useState(false)
  const vol = volumes.find((v) => v.root === mount)
  const join = (root: string) =>
    root.endsWith('/') || root.endsWith('\\') ? root : root + (root.includes('\\') ? '\\' : '/')
  const home = volumes
    .filter((v) => defaultPath.startsWith(join(v.root)))
    .sort((a, b) => b.root.length - a.root.length)[0]
  if (!storage) return null
  return (
    <div className="storage-box">
      {(!online || path !== storage.path || mount !== storage.mount) && (
        <p className="desc">
          {online ? '当前目录' : '存储盘离线，已暂停写入'} · {storage.path}
        </p>
      )}
      <label>
        存储盘
        <select
          value={mount}
          onChange={(e) => {
            const root = e.target.value
            choose(root)
            input(
              root === storage.mount
                ? storage.path
                : root === home?.root
                  ? defaultPath
                  : join(root) + ['bolema', 'recordings'].join(root.includes('\\') ? '\\' : '/'),
            )
          }}
        >
          {!vol && <option value={mount}>未挂载 · {mount}</option>}
          {volumes.map((v) => (
            <option key={v.root} value={v.root}>
              {v.name}　{v.root}
            </option>
          ))}
        </select>
      </label>
      {vol && (
        <div className="space-bar">
          <progress value={vol.total - vol.free} max={vol.total} />
          <small>
            可用 {vol.free.toFixed(1)} GB / 共 {vol.total.toFixed(1)} GB
          </small>
        </div>
      )}
      <label>
        录像目录
        <input
          value={path}
          spellCheck={false}
          onChange={(e) => input(e.target.value)}
          placeholder="输入服务端绝对路径"
        />
      </label>
      <p className="desc">
        目录不存在时自动创建。切换仅影响新录制，旧录像保留在原位置。外接硬盘或 NAS
        挂载后会自动出现在列表中。
      </p>
      <div className="row">
        <button
          className="primary"
          disabled={busy || !vol || !path.trim()}
          onClick={async () => {
            setBusy(true)
            try {
              await save(path.trim(), mount)
            } finally {
              setBusy(false)
            }
          }}
        >
          {busy ? '正在验证…' : '验证并保存'}
        </button>
        <button
          className="more"
          disabled={!home || busy}
          onClick={() => {
            choose(home!.root)
            input(defaultPath)
          }}
        >
          填入默认目录
        </button>
      </div>
    </div>
  )
}

const releaseMessages = {
  available: '发现新版本',
  current: '已是最新正式版',
  ahead: '当前构建领先于最新正式版',
  unknown: '最新正式版',
}

function UpdateCheck() {
  const [mirror, setMirror] = useState(() => localStorage.getItem('bolema.updateMirror') || '')
  const [enabled, setEnabled] = useState(() => !!mirror)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [result, setResult] = useState<{ latest: string; status: keyof typeof releaseMessages }>()
  function reset() {
    setError('')
    setResult(undefined)
  }
  async function check() {
    reset()
    const prefix = enabled ? mirror.trim() : ''
    if (enabled && !prefix) {
      setError('请填写镜像地址，或关闭镜像使用直连。')
      return
    }
    setBusy(true)
    try {
      const response = await fetch('/api/update', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-Bolema': 'settings' },
        body: JSON.stringify({ mirror: prefix }),
      })
      if (!response.ok) {
        setError(
          response.status === 401
            ? '登录已过期，请刷新页面重新登录。'
            : (await response.text()).trim() || '检查更新失败。',
        )
        return
      }
      setResult(await response.json())
      if (prefix) localStorage.setItem('bolema.updateMirror', prefix)
    } catch {
      setError('检查更新失败，请检查网络后重试。')
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="storage-box">
      <Toggle
        label="使用 GitHub 镜像"
        checked={enabled}
        disabled={busy}
        onChange={() => {
          reset()
          if (enabled) localStorage.removeItem('bolema.updateMirror')
          setEnabled(!enabled)
        }}
      />
      {enabled && (
        <>
          <label>
            镜像地址
            <input
              type="url"
              value={mirror}
              disabled={busy}
              spellCheck={false}
              onChange={(e) => {
                reset()
                setMirror(e.target.value)
              }}
              placeholder="https://mirror.example.com/"
            />
          </label>
          <p className="desc">
            请填写支持转发 GitHub API 的 HTTPS 前缀。检查成功后在此浏览器记住地址。
          </p>
        </>
      )}
      <div className="row">
        <button className="primary" disabled={busy} onClick={check}>
          <RefreshCw size={16} />
          {busy ? '正在检查…' : '检查更新'}
        </button>
        <a
          className="more"
          href={
            'https://github.com/MDLZCOOL/bolema/releases' +
            (result ? '/tag/' + encodeURIComponent(result.latest) : '')
          }
          target="_blank"
          rel="noreferrer"
        >
          查看发布页 <ExternalLink size={14} />
        </a>
      </div>
      <div role="status" aria-live="polite" className={error ? 'danger' : 'desc'}>
        {error || (result && releaseMessages[result.status] + ' · ' + result.latest)}
      </div>
    </div>
  )
}

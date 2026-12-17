import { version } from '../package.json'
import { qualities } from './model'
import { AccountSettings } from './auth'
import { useState } from 'react'
import { Integrations } from './integrations'
import { Check, ChevronRight } from 'lucide-react'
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
export function Preferences({
  data,
  savePath,
  p,
  update,

  logs,
}: {
  data: Data
  savePath: (path: string, mount: string) => Promise<void>
  p: Settings
  update: (patch: Partial<Settings>) => void

  logs: Data['logs']
}) {
  const [area, set] = useState(0)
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
            <p className="desc">离开页面后服务会继续检测。连续两次确认下播后结束本场。</p>
          </>
        )}
        {area === 1 && (
          <>
            <p className="desc">
              按实际取得的直播流直接封装为
              MP4，画质修改从下次录制生效。开启主播的「录制弹幕」后，手动和自动录制都会同步保存 B
              站普通弹幕。录制结束后可在录像库中回放或下载 XML。
            </p>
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
          <>
            <strong>播了吗 · v{version}</strong>
            <p>个人直播监控与自动录制管理系统</p>
            <p className="desc">实时监控 · Go / SQLite / FFmpeg</p>
          </>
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
      <h3>录像存储</h3>
      <p className="desc">
        {online ? '当前目录' : '存储盘离线，已暂停写入'} · {storage.path}
      </p>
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
                  : join(root) + ['bo-le-ma', 'recordings'].join(root.includes('\\') ? '\\' : '/'),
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

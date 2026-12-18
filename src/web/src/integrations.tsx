import { useEffect, useState } from 'react'
import { BiliLogin } from './BiliLogin'
import { ScanLine, BellRing, KeyRound, ChevronRight, Send, CircleCheck, Wifi } from 'lucide-react'
import { toast } from 'sonner'
import { Modal, Toggle } from './ui'
import type { Settings } from './model'

const channels = [
  {
    id: 'serverchan',
    label: 'Server酱 Turbo',
    field: 'SendKey',
    help: '填写以 SCT 开头的 Turbo 密钥，接收微信通知。',
  },
  {
    id: 'bottalk',
    label: 'BotTalk 微信',
    field: 'SendKey',
    help: '填写 BotTalk 微信站点的 SendKey，使用默认通道。连续收消息后，请在微信里回复机器人以保持连接。',
  },
  { id: 'pushplus', label: 'PushPlus', field: 'Token', help: '使用一对一推送令牌，按纯文本发送。' },
  {
    id: 'bark',
    label: 'Bark',
    field: 'Device Key',
    help: '使用官方 api.day.app 服务，仅需设备密钥。',
  },
  {
    id: 'telegram',
    label: 'Telegram',
    field: 'Bot Token',
    help: '使用机器人令牌，接收方填写 Chat ID 或频道用户名。',
  },
  {
    id: 'webhook',
    label: 'Webhook',
    field: 'HTTPS 地址',
    help: '仅支持公网 HTTPS 443，POST JSON 包含 title 和 content。',
  },
]
const accounts = [
  {
    id: 'bili',
    label: '哔哩哔哩',
    field: '登录 Cookie',
    help: '优先以游客身份访问直播。需要登录或弹幕连接失败时可使用已保存的 B 站 Cookie。',
  },
]
type Entry = (typeof channels)[number]
const rules = [
  ['live', '开播提醒', 'template', '开播消息模板', '开播提醒'],
  ['offline', '下播提醒', 'offlineTemplate', '下播消息模板', '下播提醒'],
  ['recordNotice', '录制开始提醒', 'recordTemplate', '录制开始消息模板', '录制开始'],
  ['endNotice', '录制结束提醒', 'endTemplate', '录制结束消息模板', '录制结束'],
  ['warning', '录制异常、空间不足与登录失效', 'warningTemplate', '异常消息模板', '磁盘空间不足'],
] as const
type Policy = Pick<Settings, (typeof rules)[number][0 | 2]>
type Flag = { enabled: boolean; configured: boolean; expired: boolean }
type State = {
  channels: Record<string, Flag>
  accounts: Record<string, Flag>
  policy: Policy
  ok: boolean
  message: string
}
type Command = {
  op: string
  id?: string
  value?: string
  enabled?: boolean
  chat?: string
  policy?: Policy
}
const local = location.protocol === 'http:' || location.protocol === 'https:'
async function api(cmd: Command): Promise<State> {
  const res = await fetch('/api/integrations', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Bolema': 'settings' },
    body: JSON.stringify(cmd),
    redirect: 'error',
    cache: 'no-store',
  })
  if (res.status === 401) window.dispatchEvent(new Event('session-ended'))
  if (!res.ok) throw Error(res.status === 400 ? '格式有误，请核对后重试' : '设置服务不可用')
  const body = await res.json()
  if (!body.accounts || !body.channels || !body.policy) throw Error('未连接设置服务')
  return body
}

export function Integrations({
  accountMode,
  p,
  update,
}: {
  accountMode: boolean
  p: Settings
  update: (patch: Partial<Settings>) => void
}) {
  const [state, set] = useState<State>()
  const [scanning, scan] = useState(false)
  const [busy, wait] = useState(local)
  const [edit, open] = useState<Entry>()
  const [confirm, ask] = useState<{ item: Entry; remove: boolean }>()
  const [checks, results] = useState<Record<string, string>>({})
  const {
    live,
    offline,
    recordNotice,
    endNotice,
    warning,
    template,
    offlineTemplate,
    recordTemplate,
    endTemplate,
    warningTemplate,
  } = p
  const [policy, change] = useState<Policy>({
    live,
    offline,
    recordNotice,
    endNotice,
    warning,
    template,
    offlineTemplate,
    recordTemplate,
    endTemplate,
    warningTemplate,
  })
  useEffect(() => {
    if (!local) return
    let current = true
    api({ op: 'read' })
      .then((v) => {
        if (current) {
          set(v)
          change(v.policy)
          update(v.policy)
        }
      })
      .catch(() => {})
      .finally(() => {
        if (current) wait(false)
      })
    return () => {
      current = false
    }
  }, [])
  async function run(cmd: Command) {
    if (!state || busy) return
    wait(true)
    try {
      const v = await api(cmd)
      set(v)
      if (cmd.op === 'policy') update(v.policy)
      if (cmd.id)
        results((old) => ({
          ...old,
          [cmd.id!]: ['test', 'check'].includes(cmd.op) ? v.message : '',
        }))
      if (v.ok) toast.success(v.message)
      else toast.error(v.message)
      open(undefined)
    } catch (e) {
      toast.error(e instanceof Error ? e.message : '操作失败')
    } finally {
      wait(false)
      ask(undefined)
    }
  }
  function patch(v: Partial<Policy>) {
    change({ ...policy, ...v })
    if (!state) update(v)
  }
  function preview(text: string, event: string) {
    const sample: Record<string, string> = {
      主播: '主播昵称',
      平台: '哔哩哔哩',
      标题: '晚间歌回',
      链接: 'https://live.bilibili.com/123',
      时间: '2026-12-18 20:30:00',
      开播时间: '2026年12月18日20时30分00秒',
      下播时间: '2026年12月18日22时30分00秒',
      直播时长: '2小时00分钟',
      画质信息: '原画 · 1920×1080 · 30 fps · H.264',
      录制状态: event === '下播提醒' || event === '录制结束' ? '已录制结束' : '录制中',
      剩余内存: '96.5GB/128.0GB',
      事件: event,
      详情:
        event === '录制开始'
          ? '开始手动录制'
          : event === '录制结束'
            ? '已保存录像，文件大小 1.25 GB\n录制时间：2026年12月18日20时30分00秒 至 2026年12月18日21时30分00秒\n录制时长：1小时00分00秒'
            : '剩余空间不足，未开始录制',
    }
    if (event === '录制结束' && !text.includes('{剩余内存}'))
      sample.详情 += '\n剩余内存：' + sample.剩余内存
    if (!text.trim()) return '输入模板内容即可预览'
    return text
      .replace(/\{([^{}]+)\}/g, (raw, key) =>
        Object.prototype.hasOwnProperty.call(sample, key) ? sample[key] : raw,
      )
      .replaceAll(' · ', '，')
      .replaceAll('·', '，')
  }
  const flags = accountMode ? state?.accounts : state?.channels
  return (
    <div className="integrations">
      {accountMode ? (
        (!state?.accounts.bili?.configured || state.accounts.bili.expired) && (
          <p className="desc">需要登录时，可用哔哩哔哩 App 扫码授权。</p>
        )
      ) : (
        <>
          <h3>推送渠道</h3>
          <p className="hint">可启用多个渠道。</p>
        </>
      )}
      {(accountMode ? accounts : channels).map((item) => {
        const f = flags?.[item.id]
        const mode = accountMode
          ? f?.expired
            ? '登录失效 · 游客模式'
            : f?.configured
              ? '已登录'
              : '未登录，使用游客身份'
          : f?.enabled
            ? '已启用'
            : f?.configured
              ? '已停用'
              : '未配置'
        return (
          <div key={item.id} className="integration">
            <div className="connection">
              <span className="tile">
                {accountMode ? <KeyRound size={18} /> : <BellRing size={18} />}
              </span>
              <div>
                <strong>{item.label}</strong>
                <small className={f?.expired ? 'danger' : ''}>{mode}</small>
              </div>
              {!accountMode && f?.configured && (
                <Toggle
                  label={'启用' + item.label}
                  checked={f.enabled}
                  disabled={busy}
                  onChange={() => run({ op: 'enable', id: item.id, enabled: !f.enabled })}
                />
              )}
              {accountMode && state ? (
                <button className="primary bili-scan" disabled={busy} onClick={() => scan(true)}>
                  <ScanLine size={17} />
                  {f?.configured ? '重新扫码' : '扫码登录'}
                </button>
              ) : (
                <button className="more" disabled={busy} onClick={() => open(item)}>
                  {state ? (f?.configured ? '管理' : '配置') : '说明'}
                  <ChevronRight size={14} />
                </button>
              )}
            </div>
            {state && (accountMode || f?.configured) && (
              <div className="row channel-check">
                {accountMode ? (
                  <>
                    <button className="cookie-manual" disabled={busy} onClick={() => open(item)}>
                      <KeyRound size={14} />
                      {f?.configured ? '管理 Cookie' : '手动配置 Cookie'}
                    </button>
                    <button disabled={busy} onClick={() => run({ op: 'check', id: item.id })}>
                      <Wifi size={14} />
                      {f?.configured && !f.expired ? '检查登录状态' : '检查游客连接'}
                    </button>
                  </>
                ) : (
                  <button disabled={busy} onClick={() => ask({ item, remove: false })}>
                    <Send size={13} />
                    发送测试
                  </button>
                )}
                <small role="status">{checks[item.id]}</small>
              </div>
            )}
          </div>
        )
      })}
      {!accountMode && (
        <>
          <h3>通知事件</h3>
          <p className="hint">
            开播/下播提醒还需开启主播卡片上的提醒开关。修改后请保存规则。
          </p>
          {rules.map(([key, label, field, title, event]) => (
            <div key={key} className="notice-rule">
              <Toggle
                label={label}
                checked={policy[key]}
                onChange={() => patch({ [key]: !policy[key] })}
              />
              {policy[key] && (
                <>
                  <label>
                    {title}
                    <textarea
                      rows={key === 'live' ? 4 : key === 'offline' ? 8 : 5}
                      maxLength={1000}
                      value={policy[field]}
                      onChange={(e) => patch({ [field]: e.target.value })}
                    />
                  </label>
                  <p className="hint">
                    {key === 'live' || key === 'offline'
                      ? '{主播}、{平台}、{开播时间}、' +
                        (key === 'offline' ? '{下播时间}、{直播时长}、' : '') +
                        '{标题}、{链接}、{录制状态}、{剩余内存}（录像盘可用容量 / 总容量）'
                      : '{事件}、{平台}、{主播}、{标题}、{详情}、{时间}、{链接}' +
                        (key === 'warning' ? '' : '、{画质信息}')}
                  </p>
                  <div className="notice-preview">
                    <strong>消息预览</strong>
                    <div>{'「播了吗」\n===' + event + '===\n' + preview(policy[field], event)}</div>
                  </div>
                </>
              )}
            </div>
          ))}
          {state && (
            <div className="end">
              <button
                className="primary"
                disabled={busy || rules.some(([k, , f]) => policy[k] && !policy[f].trim())}
                onClick={() => run({ op: 'policy', policy })}
              >
                <CircleCheck size={16} />
                保存规则
              </button>
            </div>
          )}
        </>
      )}
      {scanning && (
        <BiliLogin
          close={() => scan(false)}
          done={() => {
            scan(false)
            results({})
            set(
              (old) =>
                old && {
                  ...old,
                  accounts: {
                    ...old.accounts,
                    bili: { configured: true, expired: false, enabled: false },
                  },
                },
            )
            toast.success('哔哩哔哩登录成功，凭证已保存')
          }}
        />
      )}
      {edit && (
        <Modal
          title={edit.label}
          close={() => {
            if (!busy) open(undefined)
          }}
        >
          <p className="desc">{edit.help}</p>
          {edit.id === 'bottalk' && (
            <a className="more" href="https://bot-talk.com/" target="_blank" rel="noreferrer">
              前往 BotTalk 获取 SendKey <ChevronRight size={15} />
            </a>
          )}
          {!state ? (
            <p className="desc">
              离线版不接收真实凭证。运行项目内的 Go 服务后，通过本机地址进入此设置页。
            </p>
          ) : (
            <form
              autoComplete="off"
              onSubmit={(e) => {
                e.preventDefault()
                const form = new FormData(e.currentTarget)
                run({
                  op: accountMode ? 'account' : 'channel',
                  id: edit.id,
                  value: String(form.get('secret')),
                  chat: String(form.get('chat') || ''),
                  enabled: flags?.[edit.id]?.enabled ?? false,
                })
              }}
            >
              <label>
                {edit.field}
                <input
                  name="secret"
                  type="password"
                  required
                  maxLength={accountMode ? 16384 : 2048}
                  autoComplete="new-password"
                  placeholder={
                    flags?.[edit.id]?.configured
                      ? '输入新值以替换已保存的凭证'
                      : '仅粘贴本平台的' + edit.field
                  }
                />
              </label>
              {edit.id === 'telegram' && (
                <label>
                  Chat ID
                  <input
                    name="chat"
                    autoComplete="off"
                    required
                    placeholder="数字 ID 或 @频道用户名"
                  />
                </label>
              )}
              <p className="hint">
                {accountMode
                  ? '登录信息仅发送到对应平台。清除后可继续使用游客模式。'
                  : '保存后可以单独发送测试。新渠道默认停用，请按需开启。'}
              </p>
              <div className="end">
                {flags?.[edit.id]?.configured && (
                  <button
                    type="button"
                    className="danger"
                    disabled={busy}
                    onClick={() => {
                      ask({ item: edit, remove: true })
                      open(undefined)
                    }}
                  >
                    清除配置
                  </button>
                )}
                <button
                  type="button"
                  className="secondary"
                  disabled={busy}
                  onClick={() => open(undefined)}
                >
                  取消
                </button>
                <button className="primary" disabled={busy}>
                  保存
                </button>
              </div>
            </form>
          )}
        </Modal>
      )}
      {confirm && (
        <Modal
          title={confirm.remove ? '清除已保存的配置？' : '确认发送真实测试消息？'}
          close={() => {
            if (!busy) ask(undefined)
          }}
        >
          <p className="desc">
            {confirm.item.label} ·{' '}
            {confirm.remove
              ? accountMode
                ? '将恢复为游客模式。'
                : '将停用此渠道并清除凭证。'
              : '将向已配置的接收方发送一条固定测试消息，即使该渠道已停用。'}
          </p>
          <div className="end">
            <button className="secondary" disabled={busy} onClick={() => ask(undefined)}>
              取消
            </button>
            <button
              className="primary"
              disabled={busy}
              onClick={() =>
                run({
                  op: confirm.remove ? (accountMode ? 'removeAccount' : 'removeChannel') : 'test',
                  id: confirm.item.id,
                })
              }
            >
              {busy ? '处理中…' : '确认'}
            </button>
          </div>
        </Modal>
      )}
    </div>
  )
}

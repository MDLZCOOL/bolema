import { useEffect, useState } from 'react'
import { BiliLogin } from './BiliLogin'
import {
  ScanLine,
  BellRing,
  KeyRound,
  ChevronRight,
  Send,
  CircleCheck,
  FlaskConical,
  Wifi,
} from 'lucide-react'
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
type Policy = Pick<Settings, 'offline' | 'recordNotice' | 'warning' | 'template'>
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
  const { offline, recordNotice, warning, template } = p
  const [policy, change] = useState<Policy>({ offline, recordNotice, warning, template })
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
  function preview() {
    toast('推送预览', {
      description: policy.template.replace(
        /\{(主播|平台|标题|链接|时间)\}/g,
        (_, key: string) =>
          (
            ({
              主播: '主播昵称',
              平台: '哔哩哔哩',
              标题: '晚间歌回',
              链接: '[直播间链接]',
              时间: new Date().toLocaleString('zh-CN'),
            }) as Record<string, string>
          )[key],
      ),
    })
  }
  const flags = accountMode ? state?.accounts : state?.channels
  return (
    <div className="integrations">
      {accountMode ? (
        (!state?.accounts.bili?.configured || state.accounts.bili.expired) && (
          <p className="desc">当前使用游客模式。需要登录时，可用哔哩哔哩 App 扫码授权。</p>
        )
      ) : (
        <>
          <h3>推送渠道</h3>
          <p className="hint">可启用多个渠道。每个渠道独立配置、测试并返回接收结果。</p>
        </>
      )}
      {(accountMode ? accounts : channels).map((item, i) => {
        const f = flags?.[item.id]
        const mode = accountMode
          ? f?.expired
            ? '登录失效 · 游客模式'
            : f?.configured
              ? '游客优先 · 已保存登录凭证'
              : '游客模式'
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
                {!accountMode && i === 0 && <span className="recommended">推荐</span>}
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
          <p className="hint">开播提醒跟随主播卡片的独立开关。</p>
          <Toggle
            label="下播提醒"
            checked={policy.offline}
            onChange={() => patch({ offline: !policy.offline })}
          />
          <Toggle
            label="录制开始与结束提醒"
            checked={policy.recordNotice}
            onChange={() => patch({ recordNotice: !policy.recordNotice })}
          />
          <Toggle
            label="录制异常、空间不足与登录失效"
            checked={policy.warning}
            onChange={() => patch({ warning: !policy.warning })}
          />
          <label>
            开播消息模板
            <textarea
              rows={4}
              maxLength={1000}
              value={policy.template}
              onChange={(e) => patch({ template: e.target.value })}
            />
          </label>
          <p className="hint">{'支持 {主播}、{平台}、{标题}、{时间} 和 {链接}。'}</p>
          <div className="end">
            <button className="secondary" onClick={preview}>
              <FlaskConical size={16} />
              {state ? '预览消息' : '测试推送'}
            </button>
            {state && (
              <button
                className="primary"
                disabled={busy || !policy.template.trim()}
                onClick={() => run({ op: 'policy', policy })}
              >
                <CircleCheck size={16} />
                保存规则
              </button>
            )}
          </div>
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

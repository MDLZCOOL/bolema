export type StorageInfo = {
  volumes: { root: string; name: string; free: number; total: number }[]
  storage: { path: string; mount: string }
  defaultPath: string
  online: boolean
}
export const qualities = ['最高可用', '杜比', '4K', '2K', '原画', '蓝光', '超清', '高清', '流畅']
export type VideoPrefs = Pick<Settings, 'quality' | 'codec' | 'login' | 'fallback'>
export const platforms = ['哔哩哔哩'] as const
export type Platform = (typeof platforms)[number]
export type Streamer = {
  id: string
  name: string
  title: string
  art: string
  avatar: string
  checked: number
  misses?: number
  observed?: boolean
  reason: string
  platform: Platform
  link: string
  note: string
  monitor: boolean
  notify: boolean
  auto: boolean
  danmu: boolean
  since: number
  rec: number
  preferred?: string
  recMedia?: string
  recBytes?: number
  recSeconds?: number
  reconnecting?: number
  stopping?: boolean
  stopped: boolean
  error: boolean
}
export type Clip = Pick<Streamer, 'name' | 'title' | 'art' | 'platform'> & {
  id: string
  start: number
  seconds: number
  size: number
  media?: string
  quality: string
  danmu?: boolean
  comments?: number
}
export const kinds = ['直播', '录制', '推送', '异常', '管理'] as const
export type EventKind = (typeof kinds)[number]
export type LogEntry = { kind: EventKind; at: number; name: string; text: string }
export const defaults = {
  theme: '浅色',
  accent: '#7454ba',
  interval: 10,
  quality: '最高可用',
  codec: 'H.264',
  login: true,
  fallback: true,
  folder: 'data/recordings',
  segment: 60,
  reserve: 5,
  limit: 0,
  retention: 0,
  offline: true,
  recordNotice: true,
  warning: true,

  live: true,
  endNotice: true,
  template: '主播：{主播}\n平台：{平台}\n开播时间：{开播时间}\n标题：{标题}\n链接：{链接}',
  offlineTemplate:
    '主播：{主播}\n平台：{平台}\n开播时间：{开播时间}\n下播时间：{下播时间}\n共播了：{直播时长}\n标题：{标题}\n链接：{链接}',
  recordTemplate:
    '主播：{主播}\n平台：{平台}\n画质：{画质信息}\n详情：{详情}\n标题：{标题}\n链接：{链接}',
  endTemplate:
    '主播：{主播}\n平台：{平台}\n画质：{画质信息}\n详情：{详情}\n标题：{标题}\n链接：{链接}',
  warningTemplate: '{事件}\n主播：{主播}\n平台：{平台}\n标题：{标题}\n链接：{链接}\n{详情}',
}
export type Settings = typeof defaults
export type Data = Partial<StorageInfo> & {
  streamers: Streamer[]
  clips: Clip[]
  logs: LogEntry[]
  prefs: Settings
  read: number
  total: number
  free: number
}
export const key = 'bolema.preferences.v2'
export const pad = (n: number) => String(n).padStart(2, '0')
export function fileSize(bytes = 0) {
  const unit = bytes >= 1e9 ? 3 : bytes >= 1e6 ? 2 : bytes >= 1e3 ? 1 : 0
  return (bytes / 1000 ** unit).toFixed(unit ? 1 : 0) + ' ' + ['B', 'KB', 'MB', 'GB'][unit]
}
export function duration(s: number) {
  const v = Math.max(0, Math.floor(s))
  return [Math.floor(v / 3600), Math.floor(v / 60) % 60, v % 60].map(pad).join(':')
}
export const day = (t: number) => {
  const d = new Date(t)
  return [d.getFullYear(), pad(d.getMonth() + 1), pad(d.getDate())].join('-')
}
export const time = (t: number) => new Date(t).toTimeString().slice(0, 5)
export const room = (input: string) => {
  const link = input.trim().match(/https?:\/\/[^\s，。]+/i)?.[0] || 'https://' + input.trim()
  try {
    const url = new URL(link)
    const code = url.pathname.split('/').filter(Boolean)[0]
    if (!code || url.username || url.password || url.port) return
    const bili = url.hostname === 'live.bilibili.com' && /^\d+$/.test(code)
    if (!bili) return
    return { link: 'https://live.bilibili.com/' + code, platform: platforms[0], code }
  } catch {
    return
  }
}

export type Action = 'notify' | 'monitor' | 'auto' | 'danmu' | 'record' | 'remove' | 'retry'
export function restore(): Data {
  let prefs = { ...defaults },
    read = 0
  try {
    const raw = JSON.parse(
      localStorage.getItem(key) || localStorage.getItem('bolema.demo.v1') || '{}',
    )
    prefs = { ...prefs, ...raw.prefs }
    read = raw.read || 0
  } catch {}
  return { streamers: [], clips: [], logs: [], read, prefs, total: 0, free: 0 }
}
export type Command = {
  rec?: number
  since?: number
  op: string
  path?: string
  mount?: string
  id?: string
  link?: string
  note?: string
  monitor?: boolean
  auto?: boolean
  danmu?: boolean
  notify?: boolean
  preferred?: string
  video?: VideoPrefs
  interval?: number
  reserve?: number
}
export async function rooms(cmd: Command): Promise<
  Pick<Data, 'streamers' | 'clips' | 'logs' | 'free' | 'total'> &
    VideoPrefs & {
      interval: number
      reserve: number
      clockOffset: number
    }
> {
  const res = await fetch('/api/rooms', {
    signal: cmd.op === 'retry' || cmd.op === 'read' ? AbortSignal.timeout(15000) : undefined,
    method: 'POST',
    headers: { 'X-Bolema': 'settings', 'Content-Type': 'application/json' },
    body: JSON.stringify(cmd),
    cache: 'no-store',
  })
  if (res.status === 401) window.dispatchEvent(new Event('session-ended'))
  if (!res.ok)
    throw Error(res.status === 400 ? (await res.text()).trim() : '服务连接失败，请刷新页面')
  // Checked timestamps come from the Pi. Keep them intact for result comparisons.
  const serverTime = Date.parse(res.headers.get('Date') ?? '')
  const clockOffset = Number.isFinite(serverTime) ? serverTime + 500 - Date.now() : 0
  return { ...(await res.json()), clockOffset }
}

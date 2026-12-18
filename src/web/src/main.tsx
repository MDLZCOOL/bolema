import { qualities } from './model'
import { Replay } from './Replay'
import { Account, AccountGate } from './auth'
import { useContext, useEffect, useState, useRef, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { motion, MotionConfig } from 'motion/react'
import { Toaster, toast } from 'sonner'
import {
  LayoutDashboard,
  Users,
  Clapperboard,
  History,
  ChartNoAxesCombined,
  Settings,
  Moon,
  Sun,
  Bell,
  Plus,
  Radio,
  Video,
  HardDrive,
  CalendarDays,
  Search,
  Square,
  ArrowUpRight,
  Trash2,
  Pencil,
  Play,
  Ellipsis,
  RotateCw,
  Download,
  AudioLines,
  CircleDot,
  MoonStar,
  CloudSun,
} from 'lucide-react'
import {
  Art,
  useCardPreviews,
  Empty,
  Events,
  Item,
  Landscape,
  Logo,
  Modal,
  More,
  PlatformIcon,
  Pop,
  Timer,
  Toggle,
} from './ui'
import {
  day,
  time,
  room,
  duration,
  fileSize,
  kinds,
  key,
  restore,
  rooms,
  type Command,
  type Action,
  type Data,
  type Streamer,
  type Clip,
  type Settings as Prefs,
} from './model'
import { Analytics } from './Analytics'
import { Preferences } from './pages'

import './style.css'

const pagePaths = ['/', '/streamers', '/library', '/history', '/analytics', '/settings']
const settingsTabs = [
  'monitor',
  'recording',
  'notifications',
  'accounts',
  'appearance',
  'security',
  'logs',
  'about',
]
function currentRoute() {
  const page = Math.max(0, pagePaths.indexOf(location.pathname))
  const tab = new URLSearchParams(location.search).get('tab')
  return { page, area: page === 5 && tab ? Math.max(0, settingsTabs.indexOf(tab)) : 0 }
}

const nav = ['概览', '主播管理', '录像库', '历史记录', '数据统计', '系统设置']
const icons = [LayoutDashboard, Users, Clapperboard, History, ChartNoAxesCombined, Settings]
const filters = ['全部状态', '直播中', '录制中', '未开播', '检测异常', '已暂停']
const status = (s: Streamer) =>
  !s.monitor ? '已暂停' : s.error ? '检测异常' : s.since ? '直播中' : '未开播'
type Dialog =
  | { type: 'editor'; s?: Streamer }
  | { type: 'clip'; clip: Clip }
  | { type: 'inbox' }
  | { type: 'confirm'; title: string; detail: string; run: () => void }
function LastCheck({ checked, offset }: { checked: number; offset: number }) {
  const [now, tick] = useState(Date.now)
  useEffect(() => {
    const timer = window.setInterval(() => tick(Date.now()), 1000)
    return () => clearInterval(timer)
  }, [])
  if (!checked) return <small>等待检测</small>
  const age = Math.max(0, Math.floor((now + offset - checked) / 1000))
  const relative =
    age < 1
      ? '刚刚'
      : age < 60
        ? age + ' 秒前'
        : age < 3600
          ? Math.floor(age / 60) + ' 分钟前'
          : Math.floor(age / 3600) + ' 小时前'
  return <small title={new Date(checked).toLocaleString('zh-CN')}>{relative}检测</small>
}
function App() {
  const { username } = useContext(Account)
  const [data, set] = useState<Data>(restore)
  const { streamers, clips, prefs: p, logs } = data
  useCardPreviews(streamers)
  const [connected, connect] = useState(false)
  const [offset, setOffset] = useState(0)
  const [busy, wait] = useState(false)
  const [checks, setChecks] = useState<Record<string, number>>({})
  const checking = Object.keys(checks).length > 0
  const checkTimers = useRef(new Map<string, number>())
  function clearCheck(id: string) {
    window.clearTimeout(checkTimers.current.get(id))
    checkTimers.current.delete(id)
    setChecks((previous) => {
      const next = { ...previous }
      delete next[id]
      return next
    })
  }
  async function checkNow(s: Streamer) {
    if (busy || s.id in checks) return
    const id = 'check-' + s.id
    toast.loading(s.name + ' · 检测中…', { id, description: null })
    setChecks((previous) => ({ ...previous, [s.id]: Infinity }))
    if (await sync({ op: 'retry', id: s.id })) {
      // The retry response only queues the check. Wait for a newer platform result.
      setChecks((previous) => ({ ...previous, [s.id]: s.checked }))
      checkTimers.current.set(
        s.id,
        window.setTimeout(() => {
          toast.error(s.name + ' · 暂未收到检测结果，请稍后重试', { id })
          clearCheck(s.id)
        }, 45000),
      )
    } else {
      toast.dismiss(id)
      clearCheck(s.id)
    }
  }
  useEffect(() => {
    for (const [key, before] of Object.entries(checks)) {
      if (!Number.isFinite(before)) continue
      const s = streamers.find((item) => item.id === key)
      const id = 'check-' + key
      if (!s?.monitor) toast.dismiss(id)
      else if (s.checked <= before) continue
      else if (s.error)
        toast.error(s.name + ' · 检测失败', { id, description: s.reason || '无法获取直播状态' })
      else if (s.misses) toast.info(s.name + ' · 可能已下播，等待再次确认', { id })
      else toast.success(s.name + ' · 检测完成，' + (s.since ? '正在直播' : '当前未开播'), { id })
      clearCheck(key)
    }
  }, [checks, streamers])
  const generation = useRef(0)
  const finalizing = streamers.some((s) => s.stopping)
  const recording = streamers.some((s) => s.rec)
  async function sync(cmd: Command = { op: 'read' }) {
    const seq = ++generation.current
    if (cmd.op !== 'read') wait(true)
    try {
      const { interval, reserve, quality, codec, login, fallback, clockOffset, ...value } =
        await rooms(cmd)
      if (seq === generation.current) {
        setOffset(clockOffset)
        set((d) => ({
          ...d,
          ...value,
          prefs: { ...d.prefs, interval, reserve, quality, codec, login, fallback },
        }))
        connect(true)
      }
      return true
    } catch (e) {
      if (cmd.op === 'read') {
        if (seq === generation.current) connect(false)
      } else toast.error(e instanceof Error ? e.message : '请求失败')
      return false
    } finally {
      if (cmd.op !== 'read') wait(false)
    }
  }
  useEffect(() => {
    let active = true
    async function init() {
      if (!(await sync())) return
      try {
        const legacy = JSON.parse(localStorage.getItem('bolema.demo.v1') || 'null')
        if (legacy) {
          const pending = legacy.streamers.filter(
            (s: Streamer) => s.link && !s.id.startsWith('demo-'),
          )
          const todo = []
          for (const s of pending) {
            try {
              await rooms({
                op: 'add',
                link: s.link,
                note: s.note,
                monitor: s.monitor,
                notify: s.notify,
                auto: false,
              })
            } catch (e) {
              if (!(e instanceof Error && e.message.includes('已在列表'))) todo.push(s)
            }
          }
          if (todo.length) {
            localStorage.setItem('bolema.demo.v1', JSON.stringify({ streamers: todo }))
            toast.error('部分旧链接暂时无法解析，已保留，下次打开重试')
          } else localStorage.removeItem('bolema.demo.v1')
          if (active && pending.length) await sync()
        }
      } catch {}
    }
    init()
    return () => {
      active = false
    }
  }, [])
  useEffect(() => {
    if (busy) return
    let active = true
    let timer: number
    const later = () => {
      timer = window.setTimeout(
        async () => {
          if (document.visibilityState === 'visible') await sync()
          if (active) later()
        },
        finalizing ? 250 : checking ? 600 : recording ? 1000 : 5000,
      )
    }
    later()
    return () => {
      active = false
      clearTimeout(timer)
    }
  }, [busy, finalizing, recording, checking])
  const [{ page, area }, setRoute] = useState(currentRoute)
  useEffect(() => {
    document.title = nav[page] + ' · 播了吗'
  }, [page])
  const [dialog, open] = useState<Dialog | null>(null)
  const close = () => open(null)
  const [query, search] = useState(''),
    [filter, refine] = useState('全部状态'),
    [order, sort] = useState('默认排序'),
    [date, pick] = useState('')
  const [now, tick] = useState(Date.now)
  const [systemDark, system] = useState(matchMedia('(prefers-color-scheme:dark)').matches)
  const dark = p.theme === '深色' || (p.theme === '跟随系统' && systemDark)
  useEffect(() => {
    const timer = setInterval(() => tick(Date.now()), 30000)
    const pref = matchMedia('(prefers-color-scheme:dark)')
    const update = () => system(pref.matches)
    pref.addEventListener('change', update)
    return () => {
      clearInterval(timer)
      pref.removeEventListener('change', update)
    }
  }, [])
  useEffect(() => {
    try {
      localStorage.setItem(key, JSON.stringify({ prefs: data.prefs, read: data.read }))
    } catch {
      toast.error('浏览器未允许本地保存')
    }
  }, [data])
  useEffect(() => {
    document.documentElement.dataset.theme = dark ? 'dark' : 'light'
    document.documentElement.style.setProperty('--base', p.accent)
  }, [dark, p.accent])
  function resetFilters() {
    search('')
    refine('全部状态')
    sort('默认排序')
    pick('')
  }
  useEffect(() => {
    const restoreRoute = () => {
      close()
      resetFilters()
      setRoute(currentRoute())
    }
    window.addEventListener('popstate', restoreRoute)
    return () => window.removeEventListener('popstate', restoreRoute)
  }, [])
  function go(i: number, scope?: string, tab = 0) {
    close()
    const path = pagePaths[i] + (i === 5 && tab ? '?tab=' + settingsTabs[tab] : '')
    if (location.pathname + location.search !== path) window.history.pushState(null, '', path)
    setRoute({ page: i, area: tab })
    resetFilters()
    if (scope) refine(scope)
    window.scrollTo(0, 0)
  }
  function prefs(v: Partial<Prefs>) {
    if (['quality', 'codec', 'login', 'fallback'].some((k) => k in v)) {
      const { quality, codec, login, fallback } = { ...p, ...v }
      void sync({ op: 'video', video: { quality, codec, login, fallback } })
      return
    }
    if (v.interval !== undefined || v.reserve !== undefined) {
      sync({ op: 'options', interval: v.interval ?? p.interval, reserve: v.reserve ?? p.reserve })
      return
    }
    set((d) => ({ ...d, prefs: { ...d.prefs, ...v } }))
  }
  function confirm(title: string, detail: string, run: () => void) {
    open({ type: 'confirm', title, detail, run })
  }
  function act(s: Streamer, a: Action) {
    if (a === 'retry') return void checkNow(s)
    const run = () => {
      if (a === 'record') {
        if (s.stopping) return
        if (s.rec)
          set((d) => ({
            ...d,
            streamers: d.streamers.map((x) =>
              x.id === s.id && x.rec === s.rec ? { ...x, stopping: true } : x,
            ),
          }))
        sync({ op: s.rec ? 'stop' : 'start', id: s.id, rec: s.rec, since: s.since }).then((ok) => {
          if (!ok) sync()
        })
        return
      }
      if (!busy) sync({ op: a, id: s.id })
    }
    if (a === 'remove')
      return confirm(
        '移除「' + s.name + '」？',
        '停止监控和录制，已保存的录像与历史记录会保留。',
        run,
      )
    if (s.rec && a === 'monitor')
      return confirm(
        '暂停监控并停止录制？',
        '已录制的片段会保存到录像库。本场不会自动重录，你可以手动继续。',
        run,
      )
    run()
  }
  async function save(s: Streamer, editing: boolean) {
    if (busy) return
    if (
      !(await sync({
        op: editing ? 'edit' : 'add',
        id: s.id,
        link: s.link,
        note: s.note,
        preferred: s.preferred,
        monitor: s.monitor,
        auto: s.auto,
        danmu: s.danmu,
        notify: s.notify,
      }))
    )
      return
    if (!editing) go(1)
    close()
    toast.success(editing ? '已保存主播资料' : '已获取主播资料并添加')
  }
  const active = streamers.filter((s) => s.monitor)
  const live = active.filter((s) => s.since)
  const rec = live.filter((s) => s.rec)
  const remaining = data.free
  const match = (s: Streamer | Clip) =>
    [s.name, s.title, 'note' in s ? s.note : '']
      .join(' ')
      .toLowerCase()
      .includes(query.trim().toLowerCase())
  const list = streamers.filter(
    (s) =>
      match(s) && (filter === filters[0] || (filter === '录制中' ? !!s.rec : filter === status(s))),
  )
  if (order === '昵称排序') list.sort((a, b) => a.name.localeCompare(b.name, 'zh'))
  if (order === '直播优先')
    list.sort((a, b) => Number(!!b.since && b.monitor) - Number(!!a.since && a.monitor))
  const library = clips.filter((c) => match(c) && (!date || day(c.start) === date))
  if (order === '时长最长') library.sort((a, b) => b.seconds - a.seconds)
  if (order === '文件最大') library.sort((a, b) => b.size - a.size)
  const history = logs.filter(
    (e) =>
      (filter === filters[0] || e.kind === filter) &&
      (!date || day(e.at) === date) &&
      (e.name + e.text).includes(query.trim()),
  )
  const hour = new Date(now).getHours()
  const greeting =
    hour < 5
      ? '夜深了'
      : hour < 11
        ? '早上好'
        : hour < 14
          ? '中午好'
          : hour < 18
            ? '下午好'
            : '晚上好'
  const DayIcon = hour < 5 || hour >= 18 ? MoonStar : CloudSun
  function navItem(i: number, surface = 'sidebar') {
    const Icon = icons[i]
    return (
      <button
        key={i}
        onClick={() => go(i)}
        className={'nav-item ' + (page === i ? 'active' : '')}
        aria-label={nav[i]}
        title={nav[i]}
        aria-current={page === i ? 'page' : undefined}
      >
        {page === i && (
          <motion.span
            className="pill"
            layoutId={surface}
            transition={{ type: 'spring', stiffness: 420, damping: 35 }}
          />
        )}
        <Icon size={20} />
        <span>{nav[i]}</span>
      </button>
    )
  }
  function card(s: Streamer, manage = false) {
    const pending = s.id in checks
    const playing = s.monitor && !!s.since
    return (
      <article className="panel stream" key={s.id}>
        <button
          className={'cover ' + (!playing ? 'inactive' : '')}
          aria-label={'查看 ' + s.name}
          onClick={() => open({ type: 'editor', s })}
        >
          <Art n={s.art || s.avatar} />
          <span className={'badge ' + (playing ? 'live' : '')}>
            <i />
            {status(s)}
          </span>
          {playing && (
            <span className="clock">
              {s.observed ? '已观测 ' : ''}
              <Timer since={s.since} />
            </span>
          )}
        </button>
        <div className="identity">
          <Art n={s.avatar} avatar />
          <div className="meta">
            <div className="name">
              <strong>{s.name}</strong>
              <PlatformIcon platform={s.platform} />
            </div>
            <p title={s.title}>{s.error ? s.reason : s.note || s.title || '暂无直播标题'}</p>
          </div>
          <Pop>
            <Item onSelect={() => open({ type: 'editor', s })}>
              <Pencil />
              编辑资料
            </Item>
            <Item asChild>
              <a target="_blank" rel="noreferrer" href={s.link}>
                <ArrowUpRight />
                进入直播间
              </a>
            </Item>
            {s.monitor && (
              <Item disabled={busy || pending} onSelect={() => act(s, 'retry')}>
                <RotateCw />
                {pending ? '检测中…' : '立即检测'}
              </Item>
            )}
            <Item className="danger" onSelect={() => act(s, 'remove')}>
              <Trash2 />
              移除主播
            </Item>
          </Pop>
        </div>
        {manage && (
          <div className="switches">
            {(['monitor', 'notify', 'auto', 'danmu'] as const).map((k, i) => (
              <Toggle
                key={k}
                checked={s[k]}
                disabled={(i > 0 && !s.monitor) || (k === 'danmu' && !!s.rec)}
                label={['监控', '开播/下播提醒', '自动录制', '录制弹幕'][i]}
                onChange={() => act(s, k)}
              />
            ))}
          </div>
        )}
        {s.rec && s.recMedia ? <div className="video-info">{s.recMedia}</div> : null}
        <div className="foot">
          <div className="check-info">
            {s.rec ? (
              <div className="rec-details">
                <span
                  className={s.reconnecting && !s.stopping ? 'recording reconnecting' : 'recording'}
                >
                  <AudioLines size={17} />
                  {s.stopping
                    ? '正在保存'
                    : s.reconnecting
                      ? '正在重连 · 第 ' + s.reconnecting + ' 次'
                      : '录制中'}
                </span>
                <span className="rec-metrics" title="本次录制时长 · 当前文件大小">
                  <span>{duration(s.recSeconds ?? 0)}</span>
                  <span>{fileSize(s.recBytes)}</span>
                </span>
              </div>
            ) : pending ? null : s.error && s.monitor ? (
              <button className="more" disabled={busy} onClick={() => act(s, 'retry')}>
                <RotateCw size={15} />
                重试检测
              </button>
            ) : (
              <span className="muted">
                <Radio size={16} />
                {s.monitor ? '监控中' : '监控暂停'}
              </span>
            )}
            {pending ? (
              <span className="check-running" role="status">
                <RotateCw size={15} />
                检测中…
              </span>
            ) : (
              manage && s.monitor && <LastCheck checked={s.checked} offset={offset} />
            )}
          </div>
          <div className="row">
            {!manage && (
              <button
                className={'icon ' + (s.notify ? 'on' : '')}
                title={s.notify ? '关闭开播/下播提醒' : '开启开播/下播提醒'}
                aria-pressed={s.notify}
                onClick={() => act(s, 'notify')}
              >
                <Bell size={17} fill={s.notify ? 'currentColor' : 'none'} />
              </button>
            )}
            {s.link && (
              <a className="icon" title="进入直播间" href={s.link} target="_blank" rel="noreferrer">
                <ArrowUpRight size={18} />
              </a>
            )}
            <button
              disabled={s.stopping || (!s.rec && !playing)}
              className={'smallbtn ' + (s.rec ? 'stop' : '')}
              onClick={() => act(s, 'record')}
            >
              {s.rec ? <Square size={12} fill="currentColor" /> : <CircleDot size={15} />}
              {s.stopping ? '正在停止…' : s.rec ? '停止录制' : '开始录制'}
            </button>
          </div>
        </div>
      </article>
    )
  }
  function clip(c: Clip, compact = false) {
    return (
      <button
        key={c.id}
        onClick={() => open({ type: 'clip', clip: c })}
        className={compact ? 'clip-mini' : 'panel clip'}
      >
        <span className="thumb">
          <Art n={c.art} />
          <span className="clock">{duration(c.seconds)}</span>
          <span className="play">
            <Play fill="white" size={18} />
          </span>
        </span>
        <span className="meta">
          <strong>{c.title}</strong>
          <small>
            {c.name} · {day(c.start) === day(now) ? '今天' : day(c.start).slice(5)} {time(c.start)}
          </small>
          {!compact && (
            <small>
              {c.quality}
              {c.media && ' · ' + c.media} · {c.size.toFixed(2)} GB{' '}
              {c.danmu && ' · ' + c.comments + ' 条弹幕'}
            </small>
          )}
        </span>
      </button>
    )
  }
  const toolbar = (
    <div className="toolbar">
      <label className="search">
        <Search size={17} />
        <input
          type="search"
          placeholder={
            page === 3 ? '搜索历史事件' : page === 2 ? '搜索主播或录像' : '搜索主播、标题或备注'
          }
          value={query}
          onChange={(e) => search(e.target.value)}
        />
      </label>
      {page !== 2 && (
        <select aria-label="状态或事件" value={filter} onChange={(e) => refine(e.target.value)}>
          {(page === 1 ? filters : [filters[0], ...kinds]).map((f) => (
            <option key={f} value={f}>
              {page === 3 && f === filters[0] ? '全部事件' : f}
            </option>
          ))}
        </select>
      )}
      {page !== 1 && (
        <input type="date" aria-label="日期" value={date} onChange={(e) => pick(e.target.value)} />
      )}
      {page !== 3 && (
        <select aria-label="排序" value={order} onChange={(e) => sort(e.target.value)}>
          {(page === 1
            ? ['默认排序', '直播优先', '昵称排序']
            : ['默认排序', '时长最长', '文件最大']
          ).map((f) => (
            <option key={f}>{f}</option>
          ))}
        </select>
      )}
      {(date || query || order !== '默认排序' || filter !== filters[0]) && (
        <button className="more" onClick={resetFilters}>
          重置
        </button>
      )}
    </div>
  )
  function panel(title: string, target: number, content: ReactNode) {
    return (
      <section className="panel lower">
        <div className="between">
          <h2>{title}</h2>
          <More go={() => go(target)} />
        </div>
        {content}
      </section>
    )
  }
  const dashboard = (
    <>
      <div className="panel stats">
        {[Users, Radio, Video, HardDrive].map((Icon, i) => (
          <button
            key={i}
            onClick={() => (i === 3 ? go(4) : go(1, [filters[0], '直播中', '录制中'][i]))}
          >
            <span className="tile" data-kind={['管理', '直播', '录制', '推送'][i]}>
              <Icon size={23} />
            </span>
            <span>
              <small>{['监控主播', '正在直播', '正在录制', '剩余空间'][i]}</small>
              <b>
                {[active.length, live.length, rec.length, Math.floor(remaining)][i]}
                {i === 3 && <em> GB</em>}
              </b>
            </span>
          </button>
        ))}
      </div>
      <section>
        <div className="between section-head">
          <h2>
            正在直播 <span className="count">{live.length}</span>
          </h2>
          <More go={() => go(1)} text="全部主播" />
        </div>
        {live.length ? (
          <div className="grid-cards">{live.map((s) => card(s))}</div>
        ) : (
          <Empty
            text={
              !connected
                ? '正在连接监控服务'
                : streamers.length
                  ? '现在没有主播在直播'
                  : '还没有关注的主播'
            }
          >
            <button
              className="secondary"
              onClick={() => (streamers.length ? go(1) : open({ type: 'editor' }))}
            >
              {streamers.length ? '查看主播' : '添加第一个直播间'}
            </button>
          </Empty>
        )}
      </section>
      <div className="bottom">
        {panel('最近动态', 3, <Events items={logs.slice(0, 5)} />)}
        {panel(
          '最近录像',
          2,
          clips.length ? clips.slice(0, 3).map((c) => clip(c, true)) : <Empty text="暂无录像" />,
        )}
      </div>
    </>
  )
  const current = dialog?.type === 'clip' ? dialog.clip : null
  return (
    <MotionConfig reducedMotion="user">
      <div className="app">
        <aside>
          <button className="brand" onClick={() => go(0)}>
            <Logo />
            <b>播了吗</b>
          </button>
          <nav>{nav.map((_, i) => navItem(i))}</nav>
          <div className="side-end">
            <Landscape />
          </div>
        </aside>
        <main>
          <header>
            <div>
              <h1>
                {page === 0 ? (
                  <>
                    {greeting}，{username}
                    <DayIcon className="greet" />
                  </>
                ) : (
                  nav[page]
                )}
              </h1>
              <div className="subtitle">
                {page === 0 ? (
                  <>
                    <CalendarDays size={15} />
                    {new Date(now).toLocaleDateString('zh-CN', {
                      month: 'long',
                      day: 'numeric',
                      weekday: 'long',
                    })}
                    {!connected && (
                      <>
                        <i />
                        正在连接服务
                      </>
                    )}
                  </>
                ) : (
                  [
                    '',
                    streamers.length + ' 位主播 · ' + live.length + ' 位正在直播',
                    clips.length +
                      ' 个录像 · ' +
                      clips.reduce((a, b) => a + b.size, 0).toFixed(1) +
                      ' GB',
                    '查看直播、录制和推送事件',
                    '根据已保存的录像汇总',
                    '管理本地偏好与服务连接',
                  ][page]
                )}
              </div>
            </div>
            <div className="actions">
              <button
                className="icon"
                title={dark ? '切换浅色' : '切换深色'}
                onClick={() => prefs({ theme: dark ? '浅色' : '深色' })}
              >
                {dark ? <Sun /> : <Moon />}
              </button>
              <button
                className="icon"
                title="通知中心"
                onClick={() => {
                  open({ type: 'inbox' })
                  set((d) => ({ ...d, read: Date.now() }))
                }}
              >
                <Bell />
                {logs.some((e) => e.at > data.read && ['异常', '推送'].includes(e.kind)) && <i />}
              </button>
              {page < 2 && (
                <button
                  className="primary"
                  aria-label="添加主播"
                  onClick={() => open({ type: 'editor' })}
                >
                  <Plus size={19} />
                  <span>添加主播</span>
                </button>
              )}
            </div>
          </header>
          <motion.div
            key={page}
            initial={{ opacity: 0, y: 6 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.24 }}
          >
            {page === 0 && dashboard}
            {page === 1 && (
              <>
                {toolbar}
                {list.length ? (
                  <div className="grid-cards">{list.map((s) => card(s, true))}</div>
                ) : (
                  <Empty text="暂无匹配的主播" />
                )}
              </>
            )}
            {page === 2 && (
              <>
                {toolbar}
                {library.length ? (
                  <div className="grid-cards">{library.map((c) => clip(c))}</div>
                ) : (
                  <Empty text="暂无匹配的录像" />
                )}
              </>
            )}
            {page === 3 && (
              <>
                {toolbar}
                <div className="panel lower">
                  <Events items={history} full />
                </div>
              </>
            )}
            {page === 4 && <Analytics data={data} />}
            {page === 5 && (
              <Preferences
                area={area}
                set={(tab) => go(5, undefined, tab)}
                data={data}
                savePath={async (path, mount) => {
                  if (await sync({ op: 'storage', path, mount }))
                    toast.success('已验证目录，新录制将使用此位置')
                }}
                p={p}
                update={prefs}
                logs={logs}
              />
            )}
          </motion.div>
        </main>
        <nav className="dock">
          {[0, 1, 2, 3].map((i) => navItem(i, 'dock'))}
          <Pop
            label="更多"
            trigger={
              <span className={page >= 4 ? 'on' : ''}>
                <Ellipsis size={21} />
                更多
              </span>
            }
          >
            {[4, 5].map((i) => (
              <Item key={i} onSelect={() => go(i)}>
                {nav[i]}
              </Item>
            ))}
          </Pop>
        </nav>
        {dialog?.type === 'editor' && (
          <Editor busy={busy} s={dialog.s} data={data} close={close} save={save} />
        )}
        {dialog?.type === 'inbox' && (
          <Modal title="通知中心" close={close}>
            <Events items={logs.filter((e) => ['异常', '推送'].includes(e.kind))} full />
            <button className="secondary" onClick={() => go(3)}>
              查看历史记录
            </button>
          </Modal>
        )}
        {dialog?.type === 'confirm' && (
          <Modal title={dialog.title} close={close}>
            <p className="desc">{dialog.detail}</p>
            <div className="end">
              <button className="secondary" onClick={close}>
                取消
              </button>
              <button
                className="primary"
                onClick={() => {
                  dialog.run()
                  close()
                }}
              >
                确认
              </button>
            </div>
          </Modal>
        )}
        {current && (
          <Modal title={current.title} close={close}>
            <Replay clip={current} />
            <p className="desc">
              {current.name} · {day(current.start)} {time(current.start)} · {current.quality}
              {current.media && ' · ' + current.media} · {duration(current.seconds)} ·{' '}
              {current.size.toFixed(2)} GB
            </p>
            <div className="between">
              <button
                className="danger row"
                onClick={() =>
                  confirm('删除这条录像？', '录像和对应的弹幕文件会一起删除，无法撤销。', () =>
                    sync({ op: 'delete', id: current.id }),
                  )
                }
              >
                <Trash2 size={16} />
                删除
              </button>
              <a
                href={'/media/' + current.id}
                download={current.name + '-' + current.start + '.mp4'}
                className="primary"
              >
                <Download size={17} />
                下载录像
              </a>
            </div>
          </Modal>
        )}
        <Toaster theme={dark ? 'dark' : 'light'} position="top-center" />
      </div>
    </MotionConfig>
  )
}

function Editor({
  busy,
  s,
  data,
  save,
  close,
}: {
  busy: boolean
  s?: Streamer
  data: Data
  save: (s: Streamer, editing: boolean) => void
  close: () => void
}) {
  const [url, setUrl] = useState(s?.link || ''),
    [note, memo] = useState(s?.note || '')
  const [preferred, prefer] = useState(s?.preferred || '')
  const [flags, toggle] = useState({ monitor: true, notify: true, auto: false, danmu: true })
  const info = room(url)
  const duplicate = data.streamers.some((t) => t.link === info?.link && t.id !== s?.id)

  const ok = s || (info && !duplicate)
  return (
    <Modal title={s ? '主播资料' : '添加主播'} close={close}>
      <form
        onSubmit={(e) => {
          e.preventDefault()
          if (s) {
            save({ ...s, preferred, note: note.trim() }, true)
            return
          }
          if (!info || duplicate) return
          save(
            {
              id: String(Date.now()),
              link: info.link,
              platform: info.platform,
              title: '等待开播',
              name: '',
              art: '',
              avatar: '',
              checked: 0,
              reason: '',
              preferred,
              note: note.trim(),
              ...flags,
              since: 0,
              rec: 0,
              error: false,
              stopped: false,
            },
            false,
          )
        }}
      >
        {!s && (
          <>
            <label>
              直播间链接
              <input
                autoFocus
                value={url}
                placeholder="粘贴 B 站直播间链接"
                onChange={(e) => setUrl(e.target.value)}
              />
            </label>
            <p className={'hint ' + (duplicate || (url && !info) ? 'danger' : '')}>
              {duplicate
                ? '已添加过这个直播间'
                : info
                  ? '已识别 ' + info.platform + ' · ' + info.code
                  : url
                    ? '请输入有效的 B 站直播间链接'
                    : '保存时从平台读取昵称、头像、标题和开播状态。'}
            </p>
          </>
        )}
        {s && (
          <div className="row">
            <Art n={s.avatar} avatar />
            <PlatformIcon platform={s.platform} />
            {s.platform} · {status(s)}
            {s.link && (
              <a className="more" href={s.link} target="_blank" rel="noreferrer">
                进入直播间
                <ArrowUpRight size={15} />
              </a>
            )}
          </div>
        )}
        {s && (
          <p className="desc">
            {s.name} ·{' '}
            {s.checked ? '上次检测 ' + new Date(s.checked).toLocaleString('zh-CN') : '等待检测'}
          </p>
        )}
        <label>
          录制画质
          <select value={preferred} onChange={(e) => prefer(e.target.value)}>
            <option value="">跟随全局（{data.prefs.quality}）</option>
            {qualities.map((q) => (
              <option key={q}>{q}</option>
            ))}
          </select>
        </label>
        <label>
          备注
          <input
            maxLength={60}
            value={note}
            placeholder="可选，仅自己可见"
            onChange={(e) => memo(e.target.value)}
          />
        </label>
        {!s && (
          <div className="switches">
            {(['monitor', 'notify', 'auto', 'danmu'] as const).map((k, i) => (
              <Toggle
                key={k}
                label={['监控', '开播/下播提醒', '自动录制', '录制弹幕'][i]}
                checked={flags[k]}
                disabled={i > 0 && !flags.monitor}
                onChange={() => toggle({ ...flags, [k]: !flags[k] })}
              />
            ))}
          </div>
        )}
        <div className="end">
          <button className="secondary" type="button" onClick={close}>
            取消
          </button>
          <button type="submit" className="primary" disabled={busy || !ok}>
            {busy ? '正在处理…' : s ? '保存修改' : '确认添加'}
          </button>
        </div>
      </form>
    </Modal>
  )
}
createRoot(document.getElementById('root')!).render(
  <AccountGate>
    <App />
  </AccountGate>,
)

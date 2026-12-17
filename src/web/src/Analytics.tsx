import { useLayoutEffect, useRef, useState } from 'react'
import {
  Grid2X2,
  Clock3,
  CalendarCheck,
  Flame,
  Activity,
  MousePointer2,
  ChartColumn,
  Trophy,
  Users,
  CalendarDays,
} from 'lucide-react'
import { Modal } from './ui'
import { day, type Data, type Clip } from './model'
import './analytics.css'

const key = (r: Pick<Clip, 'name' | 'platform'>) => r.platform + ' · ' + r.name
const hours = (s: number) =>
  s > 0 && s < 360
    ? '<0.1'
    : (s / 3600).toLocaleString('en-US', { maximumFractionDigits: 1 })
const detailTime = (s: number) =>
  s > 0 && s < 3600
    ? Math.floor(s / 60) + ' 分 ' + Math.floor(s % 60) + ' 秒'
    : hours(s) + ' 小时'
const colors = ['#956adb', '#69b6a6', '#ea987a', '#819ae0']
function bucket(date: string) {
  return { date, total: 0, people: new Map<string, number>() }
}
type Bucket = ReturnType<typeof bucket>
function add(b: Bucket, k: string, seconds: number) {
  b.total += seconds
  b.people.set(k, (b.people.get(k) || 0) + seconds)
}
function aggregate(clips: Clip[], who: string, year: number, today: string) {
  const last = new Date(today + 'T00:00:00')
  const first = new Date(last)
  if (year) {
    first.setFullYear(year, 0, 1)
    last.setFullYear(year, 11, 31)
  } else first.setDate(first.getDate() - 364)
  const offset = first.getDay()
  const dates = new Map<string, Bucket>(),
    months = new Map<string, Bucket>(),
    total = bucket('')
  const cursor = new Date(first)
  while (cursor <= last) {
    const date = day(+cursor),
      month = date.slice(0, 7)
    dates.set(date, bucket(date))
    if (!months.has(month)) months.set(month, bucket(month))
    cursor.setDate(cursor.getDate() + 1)
  }
  for (const clip of clips) {
    const k = key(clip)
    if (who && who !== k) continue
    const end = Math.min(+cursor, clip.start + clip.seconds * 1000)
    // Split at local midnight so month and year boundaries count only the overlapping time.
    for (let t = Math.max(+first, clip.start); t < end; ) {
      const date = day(t),
        next = new Date(t)
      next.setHours(24, 0, 0, 0)
      const until = Math.min(+next, end),
        seconds = (until - t) / 1000
      add(dates.get(date)!, k, seconds)
      add(months.get(date.slice(0, 7))!, k, seconds)
      add(total, k, seconds)
      t = until
    }
  }
  let active = 0,
    longest = 0,
    run = 0
  for (const b of dates.values()) {
    if (b.total) {
      active++
      longest = Math.max(longest, ++run)
    } else run = 0
  }
  return {
    offset,
    days: [...dates.values()],
    months: [...months.values()],
    total,
    active,
    longest,
  }
}
export function Analytics({ data }: { data: Data }) {
  const [who, choose] = useState(''),
    [year, setYear] = useState(0),
    [selected, select] = useState('')
  const scroll = useRef<HTMLDivElement>(null)
  const today = day(Date.now()),
    current = Number(today.slice(0, 4))
  const people = new Map(
    [...data.streamers, ...data.clips].map((r) => [key(r), r.name]),
  )
  const years = new Set([current, current - 1])
  for (const c of data.clips) years.add(new Date(c.start).getFullYear())
  const { offset, days, months, total, active, longest } = aggregate(
    data.clips,
    people.has(who) ? who : '',
    year,
    today,
  )
  const cols = Math.ceil((days.length + offset) / 7)
  const peak = Math.max(...months.map((b) => b.total))
  const step = Math.max(1, Math.ceil(peak / 14400))
  const ranking = [...total.people].sort((a, b) => b[1] - a[1])
  const detail = (selected.length === 7 ? months : days).find(
    (b) => b.date === selected,
  )
  useLayoutEffect(() => {
    const el = scroll.current!
    el.scrollLeft = el.scrollWidth
  }, [year, today])
  const stats = [
    {
      icon: Clock3,
      label: '累计录制时长',
      value: hours(total.total),
      unit: '小时',
    },
    { icon: CalendarCheck, label: '活跃天数', value: active, unit: '天' },
    { icon: Flame, label: '最长连续活跃', value: longest, unit: '天' },
    {
      icon: Activity,
      label: '活跃日均时长',
      value: hours(total.total / (active || 1)),
      unit: '小时',
    },
  ]
  const desc = (b: Bucket) => b.date + ' · ' + detailTime(b.total)
  return (
    <div className="analytics">
      <section className="panel">
        <div className="between ana-head">
          <h2>
            <Grid2X2 />
            录制活跃度
          </h2>
          <div className="row ana-filter">
            <label>
              <Users />
              <select
                aria-label="主播"
                value={people.has(who) ? who : ''}
                onChange={(e) => choose(e.target.value)}
              >
                <option value="">全部主播</option>
                {[...people].map(([k]) => (
                  <option key={k} value={k}>
                    {k}
                  </option>
                ))}
              </select>
            </label>
            <label>
              <CalendarDays />
              <select
                aria-label="统计范围"
                value={year}
                onChange={(e) => setYear(+e.target.value)}
              >
                <option value={0}>近一年</option>
                {[...years]
                  .sort((a, b) => b - a)
                  .map((y) => (
                    <option key={y} value={y}>
                      {y} 年
                    </option>
                  ))}
              </select>
            </label>
          </div>
        </div>
        <div className="ana-stats">
          {stats.map(({ icon: Icon, label, value, unit }) => (
            <div key={label}>
              <small>
                <Icon />
                {label}
              </small>
              <b>{value}</b> <small>{unit}</small>
            </div>
          ))}
        </div>
        <div className="ana-scroll" ref={scroll}>
          <div
            className="ana-grid"
            style={{ gridTemplateColumns: '36px repeat(' + cols + ',1fr)' }}
          >
            {days.map(({ date }, i) => {
              const col = 2 + Math.floor((i + offset) / 7)
              return date.endsWith('-01') && col <= cols ? (
                <span
                  key={date}
                  style={{ gridRow: 1, gridColumn: col + ' / span 2' }}
                >
                  {+date.slice(5, 7)}月
                </span>
              ) : null
            })}
            {['', '周一', '', '周三', '', '周五', ''].map((w, i) => (
              <span
                key={i}
                className="ana-week"
                style={{ gridColumn: 1, gridRow: i + 2 }}
              >
                {w}
              </span>
            ))}
            {days.map((b, i) => {
              const index = i + offset,
                level = b.total
                  ? 1 + [5400, 10800, 18000].filter((v) => b.total > v).length
                  : 0
              const future = b.date > today
              return (
                <button
                  key={b.date}
                  disabled={future}
                  className={'heat h' + level}
                  style={{
                    gridRow: 2 + (index % 7),
                    gridColumn: 2 + Math.floor(index / 7),
                  }}
                  title={future ? b.date : desc(b)}
                  aria-label={desc(b)}
                  onClick={() => select(b.date)}
                />
              )
            })}
          </div>
        </div>
        <div className="between ana-foot">
          <small>
            <MousePointer2 />
            点击方格查看当天录制详情
          </small>
          <small>
            少
            {[0, 1, 2, 3, 4].map((i) => (
              <i className={'heat h' + i} key={i} />
            ))}
            多
          </small>
        </div>
      </section>
      <div className="ana-lower">
        <section className="panel">
          <h2>
            <ChartColumn />
            月度趋势
          </h2>
          <div className="ana-plot">
            {[4, 3, 2, 1, 0].map((i) => (
              <div className="ana-line" key={i}>
                <span>{i * step}h</span>
              </div>
            ))}
            <div className="ana-bars">
              {months.map((b, i) => (
                <button
                  key={b.date}
                  title={desc(b)}
                  aria-label={desc(b)}
                  onClick={() => select(b.date)}
                  disabled={b.date > today.slice(0, 7)}
                >
                  <i
                    style={{
                      height: b.total / (step * 144) + '%',
                      minHeight: b.total ? 3 : 0,
                      background:
                        b.total === peak ? 'var(--accent)' : undefined,
                    }}
                  />
                  <small>
                    {+b.date.slice(5)}月
                    {!year && (i === 0 || i === 12) && (
                      <>
                        <br />
                        {b.date.slice(0, 4)}
                      </>
                    )}
                  </small>
                </button>
              ))}
            </div>
          </div>
        </section>
        <section className="panel">
          <div className="between">
            <h2>
              <Trophy />
              主播排行
            </h2>
            <small>录制时长</small>
          </div>
          {!ranking.length && (
            <p className="desc">所选范围内暂无已保存的录像</p>
          )}
          <div className="ana-rank">
            {ranking.map(([k, s], i) => {
              const color = colors[i % 4],
                name = people.get(k)!
              return (
                <button
                  className="row"
                  key={k}
                  title={k}
                  onClick={() => choose(who ? '' : k)}
                >
                  <b style={{ color, background: color + '24' }}>
                    {Array.from(name)[0]}
                  </b>
                  <div>
                    <div className="between">
                      <span>{name}</span>
                      <small>{detailTime(s)}</small>
                    </div>
                    <div className="ana-track">
                      <div
                        style={{
                          width: (s / ranking[0][1]) * 100 + '%',
                          background: color,
                        }}
                      />
                    </div>
                  </div>
                </button>
              )
            })}
          </div>
        </section>
      </div>
      {detail && (
        <Modal title={detail.date} close={() => select('')}>
          <p className="desc">
            {detail.total ? '累计录制 ' + detailTime(detail.total) : '暂无录制'}
          </p>
          {[...detail.people].map(([k, s]) => (
            <div className="between rank" key={k}>
              {k}
              <span>{detailTime(s)}</span>
            </div>
          ))}
        </Modal>
      )}
    </div>
  )
}

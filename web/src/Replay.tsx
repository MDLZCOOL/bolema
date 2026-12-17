import { useEffect, useRef, useState } from 'react'
import { Minimize, Download, Maximize, MessageSquareText, Settings2 } from 'lucide-react'
import type { Clip } from './model'
import './replay.css'

type Comment = { time: number; text: string; color: string; mode: number }
async function readXML(url: string, signal: AbortSignal) {
  const res = await fetch(url, { signal })
  if (res.status === 401) window.dispatchEvent(new Event('session-ended'))
  if (!res.ok || !res.body) throw Error()
  // Each d element is a complete line. Parse in batches to avoid a second full XML tree.
  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
  const parser = new DOMParser()
  let pending = ''
  const rows: Comment[] = []
  for (;;) {
    const { value, done } = await reader.read()
    if (done) break
    const parts = (pending + value).split('\n')
    pending = parts.pop()!
    const lines = parts.filter((line) => line.startsWith('<d '))
    if (!lines.length) continue
    const doc = parser.parseFromString('<i>' + lines.join('') + '</i>', 'application/xml')
    if (doc.querySelector('parsererror')) throw Error()
    for (const d of doc.querySelectorAll('d')) {
      const [time, mode, , color] = (d.getAttribute('p') || '').split(',').map(Number)
      if (Number.isFinite(time))
        rows.push({
          time,
          mode,
          text: d.textContent || '',
          color: '#' + color.toString(16).padStart(6, '0'),
        })
    }
  }
  return rows
}

function overlay(
  video: HTMLVideoElement,
  canvas: HTMLCanvasElement,
  rows: Comment[],
  size: number,
  speed: number,
) {
  const ctx = canvas.getContext('2d')!
  let raf = 0,
    width = 0,
    height = 0,
    lanes = 1,
    velocity = 1
  type Item = Comment & { x: number; y: number; end: number }
  let active: Item[] = [],
    next = 0,
    last = -1
  let free: number[] = []
  const reset = (time: number) => {
    active = []
    free = Array(lanes).fill(-1)
    let lo = 0,
      hi = rows.length
    while (lo < hi) {
      const mid = (lo + hi) >> 1
      if (rows[mid].time < time - 12 / speed) lo = mid + 1
      else hi = mid
    }
    next = lo
  }
  const paint = () => {
    cancelAnimationFrame(raf)
    const t = video.currentTime
    if (last < 0 || t < last || t - last > 0.7 || video.seeking) reset(t)
    last = t
    ctx.clearRect(0, 0, width, height)
    while (next < rows.length && rows[next].time <= t) {
      const row = rows[next++]
      let lane = free.findIndex((v) => v <= row.time)
      if (row.mode === 4 && lane >= 0) {
        lane = free.length - 1
        while (free[lane] > row.time) lane--
      }
      if (lane < 0) continue
      const length = ctx.measureText(row.text).width
      const scroll = row.mode === 1
      const duration = scroll ? Math.min(12 / speed, (width + length) / velocity) : 3 / speed
      free[lane] = row.time + (scroll ? (length + 28) / velocity : duration)
      active.push({
        ...row,
        x: scroll ? width : (width - length) / 2,
        y: 6 + lane * (size + 6),
        end: row.time + duration,
      })
    }
    active = active.filter((row) => row.end > t)
    for (const row of active) {
      const x = row.mode === 1 ? width - (t - row.time) * velocity : row.x
      ctx.fillStyle = row.color
      ctx.strokeText(row.text, x, row.y)
      ctx.fillText(row.text, x, row.y)
    }
    if (!video.paused && !video.ended && !video.seeking) raf = requestAnimationFrame(paint)
  }
  const resize = () => {
    const ratio = Math.min(devicePixelRatio, 2)
    width = canvas.clientWidth
    height = canvas.clientHeight
    if (!width || !height) return
    canvas.width = width * ratio
    canvas.height = height * ratio
    ctx.scale(ratio, ratio)
    ctx.font = 'bold ' + size + 'px "Microsoft YaHei",sans-serif'
    ctx.textBaseline = 'top'
    ctx.lineWidth = 3
    ctx.lineJoin = 'round'
    ctx.strokeStyle = '#000b'
    lanes = Math.max(1, Math.floor((height - 54) / (size + 6)))
    velocity = Math.max(75, width / 6) * speed
    last = -1
    paint()
  }
  const events = ['play', 'seeking', 'seeked', 'pause', 'ended', 'loadedmetadata']
  const observer = new ResizeObserver(resize)
  observer.observe(canvas)
  events.forEach((e) => video.addEventListener(e, paint))
  resize()
  return () => {
    observer.disconnect()
    cancelAnimationFrame(raf)
    events.forEach((e) => video.removeEventListener(e, paint))
    ctx.clearRect(0, 0, width, height)
  }
}
export function Replay({ clip }: { clip: Clip }) {
  const video = useRef<HTMLVideoElement>(null),
    canvas = useRef<HTMLCanvasElement>(null)
  const [rows, setRows] = useState<Comment[]>([]),
    [enabled, toggle] = useState(true),
    [failed, fail] = useState(false)
  const [size, font] = useState(20),
    [opacity, alpha] = useState(0.9),
    [speed, rate] = useState(1),
    [options, expand] = useState(false)
  const src = '/media/' + clip.id
  useEffect(() => {
    if (!clip.danmu) return
    const abort = new AbortController()
    readXML(src + '.xml', abort.signal)
      .then((result) => {
        if (result.length !== clip.comments) throw Error()
        setRows(result)
      })
      .catch(() => {
        if (!abort.signal.aborted) fail(true)
      })
    return () => abort.abort()
  }, [src, clip.danmu, clip.comments])
  useEffect(() => {
    if (!enabled || !rows.length || !video.current || !canvas.current) return
    return overlay(video.current, canvas.current, rows, size, speed)
  }, [rows, enabled, size, speed])
  return (
    <>
      <div className="replay">
        <video
          ref={video}
          src={src}
          controls
          autoPlay
          playsInline
          controlsList={clip.danmu ? 'nofullscreen' : undefined}
        />
        {clip.danmu && <canvas ref={canvas} aria-hidden style={{ opacity }} />}
        <button
          className="exit-full"
          aria-label="退出全屏"
          onClick={() => document.exitFullscreen()}
        >
          <Minimize size={18} />
        </button>
      </div>
      {clip.danmu && (
        <>
          <div className="chat-tools">
            <button aria-pressed={enabled} disabled={!rows.length} onClick={() => toggle(!enabled)}>
              <MessageSquareText size={17} />
              {enabled ? '弹幕开' : '弹幕关'} · {clip.comments}
            </button>
            <button
              aria-label="弹幕设置"
              title="弹幕设置"
              aria-expanded={options}
              onClick={() => expand(!options)}
            >
              <Settings2 size={18} />
            </button>
            <a href={src + '.xml'} download={clip.name + '-' + clip.start + '.xml'}>
              <Download size={16} />
              弹幕 XML
            </a>
            {document.fullscreenEnabled && (
              <button
                title="全屏播放"
                aria-label="全屏播放"
                onClick={() => video.current?.parentElement?.requestFullscreen()}
              >
                <Maximize size={17} />
              </button>
            )}
          </div>
          {failed && <small role="alert">弹幕读取失败，视频仍可播放。</small>}
          {options && (
            <div className="chat-options">
              <label>
                透明度
                <input
                  type="range"
                  min={0.1}
                  max={1}
                  step={0.05}
                  value={opacity}
                  onChange={(e) => alpha(+e.target.value)}
                />
              </label>
              <label>
                字号
                <select value={size} onChange={(e) => font(+e.target.value)}>
                  {[14, 16, 20, 24, 30, 36].map((v) => (
                    <option key={v}>{v}</option>
                  ))}
                </select>
              </label>
              <label>
                速度
                <select value={speed} onChange={(e) => rate(+e.target.value)}>
                  {[0.5, 0.75, 1, 1.25, 1.5, 2].map((v) => (
                    <option key={v} value={v}>
                      {v}×
                    </option>
                  ))}
                </select>
              </label>
            </div>
          )}
        </>
      )}
    </>
  )
}

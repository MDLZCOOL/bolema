import type { ReactNode } from 'react'
import { useEffect, useState } from 'react'
import * as D from '@radix-ui/react-dialog'
import * as Switch from '@radix-ui/react-switch'
import * as Menu from '@radix-ui/react-dropdown-menu'
import {
  Bell,
  Radio,
  Video,
  Settings2,
  TriangleAlert,
  Ellipsis,
  ChevronRight,
  X,
} from 'lucide-react'
import { type LogEntry, type Platform, day, duration, time } from './model'

export function Logo() {
  return (
    <svg width="45" height="45" viewBox="0 0 48 48" fill="none" aria-hidden>
      <path
        d="M17 12 12 6m17 6 6-7"
        stroke="currentColor"
        strokeWidth="3.8"
        strokeLinecap="round"
      />
      <rect x="3" y="10" width="42" height="33" rx="12" fill="currentColor" />
      <path d="M19 20Q19 17 22 18.5L32 24.6Q35 26.5 32 28.5L22 34.3Q19 36 19 33Z" fill="white" />
    </svg>
  )
}
export function Landscape() {
  return (
    <svg className="land" viewBox="0 0 240 196" fill="none" aria-hidden>
      <circle cx="180" cy="64" r="26" fill="#ffdfaa" opacity=".74" />
      <path
        d="M32 47h45c-3-10-8-10-14-9-6-16-23-9-24 1-5 0-8 3-7 8M135 89h48c-1-8-8-10-13-8-8-16-22-8-23 1-7-2-11 3-12 7"
        fill="white"
      />
      <path d="M0 120Q32 86 79 112T150 113Q219 71 240 90V196H0" fill="#e8e0fa" />
      <path d="M0 102Q38 125 82 116T182 131L240 107V196H0" fill="#dacdf6" />
      <g stroke="#8d72cb" strokeWidth="2.5" strokeLinejoin="round" strokeLinecap="round">
        <path d="M60 133L76 74 92 135M69 101H83L64 119H88L69 101M76 74V60" />
        <circle cx="76" cy="59" r="3.5" fill="#8d72cb" />
        <path d="M69 52q-7 7 0 14m14-14q7 7 0 14m-19-19q-12 12 0 24m24-24q12 12 0 24" />
      </g>
      <path d="M0 137Q65 103 148 146T240 128V196H0" fill="#c6b5ee" />
      <path d="M0 171Q58 177 141 141T240 123V196H0" fill="#b39de4" />
      <g fill="#9172cf">
        <path
          id="tree"
          d="M0 0 7-14H3L10-29 17-14H13L20 0H11V6H9V0Z"
          transform="translate(182 138)"
        />
        <path d="m163 148 10-25 10 25m17-12 8-20 8 20M13 162l9-26 9 26" />
      </g>
      <path d="M0 153Q63 139 151 174T240 148V196H0" fill="#a284d9" />
      <g stroke="#a991d6" strokeWidth="1.6" strokeLinecap="round">
        <path d="M118 57q4-2 7 2 2-5 6-5m-22 10q3-1 6 2 1-4 4-4" />
      </g>
    </svg>
  )
}
export function PlatformIcon({ platform: p }: { platform: Platform }) {
  return (
    <span className="platform" title={p} aria-label={p}>
      <svg viewBox="0 0 20 20" fill="none" stroke="#f06598" strokeWidth="2" strokeLinecap="round">
        <rect x="1.5" y="5.4" width="17" height="12.4" rx="3.4" />
        <path d="m5 2 3 3m7-3-3 3m-5.3 5v2m6.6-2v2" />
      </svg>
    </span>
  )
}
// Room covers can be 100 MP. Bound both dimensions without changing the crop.
function thumbnail(url: string, avatar: boolean) {
  if (!/^https:\/\/i\d+\.hdslb\.com\/[^@?#]+\.(?:jpe?g|png|webp)$/i.test(url)) return url
  return url + (avatar ? '@96w_96h_1c.webp' : '@864w_648h_0e.webp')
}
// Warm only the first row of resized images. Polling returns fresh objects
// every few seconds, so depend on the URLs, not the identity of the array.
export function useCardPreviews(rooms: { art: string; avatar: string }[]) {
  const sources = rooms
    .slice(0, 3)
    .flatMap(({ art, avatar }) => {
      const cover = art || avatar
      return [thumbnail(cover, false), thumbnail(avatar, true)].filter(
        (url) => url && url !== cover && url !== avatar,
      )
    })
    .join('\n')
  useEffect(() => {
    if (!sources) return
    for (const url of new Set(sources.split('\n'))) {
      const image = new Image()
      image.referrerPolicy = 'no-referrer'
      image.fetchPriority = 'low'
      image.src = url
      void image.decode().catch(() => {}) // Art retries with the original on failure.
    }
  }, [sources])
}
export function Art({ n, avatar = false }: { n: string; avatar?: boolean }) {
  const src = thumbnail(n, avatar)
  return (
    <span
      className={avatar ? 'art avatar' : 'art'}
      style={{
        background: 'var(--soft)',
        display: 'grid',
        placeItems: 'center',
        color: 'var(--accent)',
      }}
    >
      <Radio size={avatar ? 20 : 40} />
      {n && (
        <img
          key={n}
          alt=""
          src={src}
          decoding="async"
          referrerPolicy="no-referrer"
          loading="lazy"
          onError={({ currentTarget: image }) => {
            if (src !== n && image.getAttribute('src') === src) image.src = n
            else image.style.display = 'none'
          }}
          style={{ inset: 0, width: '100%', height: '100%', objectFit: 'cover' }}
        />
      )}
    </span>
  )
}
export function Timer({ since }: { since: number }) {
  const [now, set] = useState(Date.now)
  useEffect(() => {
    const id = setInterval(() => set(Date.now()), 1000)
    return () => clearInterval(id)
  }, [])
  return <>{duration((now - since) / 1000)}</>
}
export function Toggle({
  label,
  checked,
  disabled,
  onChange,
}: {
  label: string
  checked: boolean
  disabled?: boolean
  onChange: () => void
}) {
  return (
    <label className="toggle">
      <span>{label}</span>
      <Switch.Root
        aria-label={label}
        className="switch"
        checked={checked}
        disabled={disabled}
        onCheckedChange={onChange}
      >
        <Switch.Thumb />
      </Switch.Root>
    </label>
  )
}
export function Pop({
  children,
  trigger,
  label = '更多操作',
}: {
  children: ReactNode
  trigger?: ReactNode
  label?: string
}) {
  return (
    <Menu.Root modal={false}>
      <Menu.Trigger className={trigger ? 'custom-trigger' : 'icon'} aria-label={label}>
        {trigger ?? <Ellipsis size={19} />}
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Content className="pop" sideOffset={7} align="end" collisionPadding={10}>
          {children}
        </Menu.Content>
      </Menu.Portal>
    </Menu.Root>
  )
}
export const Item = Menu.Item
export function Modal({
  title,
  children,
  close,
}: {
  title: string
  children: ReactNode
  close: () => void
}) {
  return (
    <D.Root
      open
      onOpenChange={(v) => {
        if (!v) close()
      }}
    >
      <D.Portal>
        <D.Overlay className="overlay" />
        <D.Content className="modal" aria-describedby={undefined}>
          <div className="between">
            <D.Title>{title}</D.Title>
            <D.Close className="icon" aria-label="关闭">
              <X size={20} />
            </D.Close>
          </div>
          {children}
        </D.Content>
      </D.Portal>
    </D.Root>
  )
}
export function More({ go, text = '查看全部' }: { go: () => void; text?: string }) {
  return (
    <button className="more" onClick={go}>
      {text}
      <ChevronRight size={15} />
    </button>
  )
}
export function Events({ items, full = false }: { items: LogEntry[]; full?: boolean }) {
  return (
    <div className="events">
      {items.map((e, i) => {
        const Icon = { 直播: Radio, 推送: Bell, 录制: Video, 异常: TriangleAlert, 管理: Settings2 }[
          e.kind
        ]
        return (
          <div className="event" key={i}>
            <span className="tile" data-kind={e.kind}>
              <Icon size={16} />
            </span>
            <div>
              <b>{e.name}</b> {e.text}
            </div>
            <time>
              {full ? day(e.at) + ' ' : ''}
              {time(e.at)}
            </time>
          </div>
        )
      })}
      {!items.length && <Empty text="暂无匹配的动态" />}
    </div>
  )
}
export function Empty({ text, children }: { text: string; children?: ReactNode }) {
  return (
    <div className="empty">
      <Radio size={30} />
      <p>{text}</p>
      {children}
    </div>
  )
}

import { useEffect, useState } from 'react'
import { CheckCircle2, RefreshCw, LoaderCircle, ScanLine } from 'lucide-react'
import { Modal } from './ui'
import './bili-login.css'

type Stage = 'loading' | 'waiting' | 'scanned' | 'expired' | 'failed' | 'success'
type Reply = { state: Stage; id?: string; image?: string }
async function request(op: string, id?: string, signal?: AbortSignal): Promise<Reply> {
  const res = await fetch('/api/bili-login', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Bolema': 'settings' },
    body: JSON.stringify({ op, id }),
    cache: 'no-store',
    redirect: 'error',
    signal,
    keepalive: op === 'cancel',
  })
  if (res.status === 401) window.dispatchEvent(new Event('session-ended'))
  if (!res.ok) {
    if (res.status === 502 && op === 'poll') throw new TypeError()
    throw Error((await res.text()).trim() || '登录失败，请重试')
  }
  return res.json()
}
export function BiliLogin({ close, done }: { close: () => void; done: () => void }) {
  const [version, refresh] = useState(0)
  const [stage, setStage] = useState<Stage>('loading')
  const [image, setImage] = useState('')
  const [error, fail] = useState('')
  useEffect(() => {
    const ctrl = new AbortController()
    let id: string | undefined,
      timer: number,
      expiry: number,
      attempts = 0
    const stopped = () => ctrl.signal.aborted
    function finish(next: Stage, message = '') {
      clearTimeout(timer)
      clearTimeout(expiry)
      setStage(next)
      fail(message)
    }
    async function poll() {
      try {
        const res = await request('poll', id, ctrl.signal)
        if (stopped()) return
        attempts = 0
        if (res.state === 'success') {
          id = undefined
          finish('success')
          done()
          return
        }
        if (res.state === 'expired' || res.state === 'failed') {
          id = undefined
          finish(res.state)
          return
        }
        setStage(res.state)
        fail('')
      } catch (e) {
        if (stopped()) return
        if (!(e instanceof TypeError)) {
          finish('failed', (e as Error).message)
          return
        }
        if (++attempts > 4) {
          finish('failed', '暂时无法查询扫码状态，请重新获取二维码')
          return
        }
        fail('连接中断，正在重试…')
      }
      timer = window.setTimeout(poll, attempts ? 4000 : 2000)
    }
    setStage('loading')
    setImage('')
    fail('')
    request('generate', undefined, ctrl.signal)
      .then((res) => {
        if (stopped()) return
        if (!res.id || !res.image) throw Error('未获取到二维码，请重试')
        id = res.id
        setImage(res.image)
        setStage('waiting')
        timer = window.setTimeout(poll, 2000)
        expiry = window.setTimeout(() => {
          finish('expired')
          ctrl.abort()
        }, 180000)
      })
      .catch((e) => {
        if (!stopped())
          finish('failed', e instanceof TypeError ? '连接失败，请检查网络后重试' : e.message)
      })
    return () => {
      ctrl.abort()
      clearTimeout(timer)
      clearTimeout(expiry)
      if (id) void request('cancel', id).catch(() => {})
    }
  }, [version])
  const retry = stage === 'expired' || stage === 'failed'
  return (
    <Modal title="哔哩哔哩扫码登录" close={close}>
      <div className="bili-login">
        <p>用哔哩哔哩 App 扫码，在手机上确认登录</p>
        <div className="bili-code">
          {stage === 'waiting' ? (
            <img src={image} alt="哔哩哔哩登录二维码" />
          ) : stage === 'loading' ? (
            <LoaderCircle className="qr-loading" size={34} />
          ) : stage === 'scanned' ? (
            <CheckCircle2 size={48} />
          ) : (
            <ScanLine size={42} />
          )}
        </div>
        <strong role="status">
          {error ||
            {
              loading: '正在获取二维码…',
              waiting: '等待扫码',
              scanned: '扫码成功，请在手机上确认登录',
              expired: '二维码已失效',
              failed: '登录未完成，请重新扫码',
              success: '登录成功',
            }[stage]}
        </strong>
        {retry && (
          <button type="button" className="primary" onClick={() => refresh((v) => v + 1)}>
            <RefreshCw size={16} />
            重新获取二维码
          </button>
        )}
      </div>
    </Modal>
  )
}

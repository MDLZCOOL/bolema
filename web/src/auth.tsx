import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { Moon, Sun, Eye, EyeOff, LogOut } from 'lucide-react'
import { Logo } from './ui'
import { restore } from './model'
import { toast } from 'sonner'
import './auth.css'

export const Account = createContext({ username: '', setName: (_name: string) => {} })
async function request(op: string, body: Record<string, unknown> = {}): Promise<string> {
  let response: Response
  try {
    response = await fetch('/api/auth', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Bolema': 'settings' },
      body: JSON.stringify({ op, ...body }),
      cache: 'no-store',
      signal: AbortSignal.timeout(15000),
    })
  } catch {
    throw Error('连接失败，请检查网络后重试')
  }
  if (response.status === 401) window.dispatchEvent(new Event('session-ended'))
  if (!response.ok) throw Error((await response.text()).trim() || '请求失败，请重试')
  return (await response.json()).username
}

export function AccountGate({ children }: { children: ReactNode }) {
  const [username, setName] = useState<string | null>(null)
  const [error, fail] = useState('')
  const [busy, wait] = useState(false)
  const [show, reveal] = useState(false)
  const [dark, toggle] = useState(() => {
    const { theme } = restore().prefs
    return (
      theme === '深色' ||
      (theme === '跟随系统' && matchMedia('(prefers-color-scheme:dark)').matches)
    )
  })
  useEffect(() => {
    const expired = () => {
      fail('登录已失效，请重新登录')
      setName('')
    }
    window.addEventListener('session-ended', expired)
    request('session')
      .then(setName)
      .catch((e) => {
        fail(e.message)
        setName('')
      })
    return () => window.removeEventListener('session-ended', expired)
  }, [])
  useEffect(() => {
    if (username === '') document.title = '登录 · 播了吗'
    if (!username) document.documentElement.dataset.theme = dark ? 'dark' : 'light'
  }, [dark, username])
  if (username) return <Account.Provider value={{ username, setName }}>{children}</Account.Provider>
  return (
    <div className="login-page">
      <div className="login-top between">
        <div className="row">
          <Logo />
          播了吗
        </div>
        <button
          className="icon"
          aria-label={dark ? '切换浅色' : '切换深色'}
          onClick={() => toggle(!dark)}
        >
          {dark ? <Sun /> : <Moon />}
        </button>
      </div>
      {username === null ? (
        <span>正在连接…</span>
      ) : (
        <form
          className="login-box"
          onSubmit={async (e) => {
            e.preventDefault()
            if (busy) return
            const values = new FormData(e.currentTarget)
            wait(true)
            fail('')
            try {
              const name = await request('login', {
                username: values.get('username'),
                password: values.get('password'),
                remember: values.has('remember'),
              })
              reveal(false)
              setName(name)
            } catch (e) {
              fail((e as Error).message)
            } finally {
              wait(false)
            }
          }}
        >
          <h1>登录</h1>
          <p>欢迎回到播了吗</p>
          <div className="login-field">
            <input
              required
              name="username"
              id="username"
              autoComplete="username"
              maxLength={32}
              placeholder=" "
            />
            <label htmlFor="username">用户名</label>
          </div>
          <div className="login-field">
            <input
              required
              name="password"
              id="password"
              type={show ? 'text' : 'password'}
              autoComplete="current-password"
              maxLength={128}
              placeholder=" "
            />
            <label htmlFor="password">密码</label>
            <button
              type="button"
              aria-label={show ? '隐藏密码' : '显示密码'}
              onClick={() => reveal(!show)}
            >
              {show ? <Eye size={21} /> : <EyeOff size={21} />}
            </button>
          </div>
          <label className="remember">
            <input type="checkbox" name="remember" />
            记住我
          </label>
          {error && (
            <div className="login-error" role="alert">
              {error}
            </div>
          )}
          <button disabled={busy} className="login-submit">
            {busy ? '正在登录…' : '登录'}
          </button>
        </form>
      )}
    </div>
  )
}

export function AccountSettings() {
  const { username, setName } = useContext(Account)
  const [name, rename] = useState(username)
  const [error, fail] = useState('')
  const [busy, wait] = useState(false)
  return (
    <form
      className="account-settings"
      onSubmit={async (e) => {
        e.preventDefault()
        if (busy) return
        const form = e.currentTarget
        const values = new FormData(form)
        const newPassword = values.get('newPassword')
        if (newPassword !== values.get('confirm')) return fail('两次输入的新密码不一致')
        if (!newPassword && name.trim() === username) return fail('请修改用户名或填写新密码')
        wait(true)
        fail('')
        try {
          const saved = await request('update', {
            username: name,
            password: values.get('current'),
            newPassword,
          })
          form.reset()
          rename(saved)
          setName(saved)
          toast.success('账号已更新，其他设备需要重新登录')
        } catch (e) {
          fail((e as Error).message)
        } finally {
          wait(false)
        }
      }}
    >
      <p className="desc">只修改用户名时，新密码留空即可。</p>
      <label>
        用户名
        <input
          name="username"
          autoComplete="username"
          value={name}
          onChange={(e) => rename(e.target.value)}
          required
          maxLength={32}
        />
      </label>
      <label>
        当前密码
        <input
          name="current"
          type="password"
          autoComplete="current-password"
          required
          maxLength={128}
        />
      </label>
      <label>
        新密码
        <input
          name="newPassword"
          type="password"
          autoComplete="new-password"
          placeholder="至少 8 个字符"
          minLength={8}
          maxLength={128}
        />
      </label>
      <label>
        确认新密码
        <input name="confirm" type="password" autoComplete="new-password" maxLength={128} />
      </label>
      {error && (
        <div role="alert" className="login-error">
          {error}
        </div>
      )}
      <div className="between">
        <button
          type="button"
          className="more"
          disabled={busy}
          onClick={async () => {
            wait(true)
            try {
              await request('logout')
              setName('')
            } catch (e) {
              fail((e as Error).message)
            } finally {
              wait(false)
            }
          }}
        >
          <LogOut size={16} />
          退出登录
        </button>
        <button className="primary" disabled={busy}>
          {busy ? '保存中…' : '保存修改'}
        </button>
      </div>
    </form>
  )
}

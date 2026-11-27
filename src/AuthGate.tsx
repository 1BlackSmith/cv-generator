import { useEffect, useState, type FormEvent } from 'react'
import { ArrowRight, CheckCircle2, FileText, LoaderCircle, LockKeyhole, Mail, RefreshCw, Sparkles } from 'lucide-react'
import App from './App'
import { apiError, type User } from './auth'
import { executeRecaptcha } from './recaptcha'

export function AuthGate() {
  const [user, setUser] = useState<User | null>(null)
  const [loading, setLoading] = useState(true)
  const verificationToken = new URLSearchParams(window.location.hash.slice(1)).get('verify-email')

  useEffect(() => {
    fetch('/api/auth/me')
      .then(async (response) => response.ok ? response.json() as Promise<{ user: User }> : null)
      .then((payload) => setUser(payload?.user ?? null))
      .finally(() => setLoading(false))
  }, [])

  const logout = async () => {
    await fetch('/api/auth/logout', { method: 'POST' })
    setUser(null)
  }

  if (verificationToken) return <EmailVerification token={verificationToken} />
  if (loading) return <div className="auth-loading"><LoaderCircle className="spin" /><span>Загружаем Folio</span></div>
  if (!user) return <AuthScreen onAuthenticated={setUser} />
  return <App user={user} onLogout={logout} />
}

function AuthScreen({ onAuthenticated }: { onAuthenticated: (user: User) => void }) {
  const [mode, setMode] = useState<'login' | 'register'>('login')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [pendingEmail, setPendingEmail] = useState('')

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setSubmitting(true)
    setError('')
    try {
      const recaptchaToken = await executeRecaptcha(mode)
      const response = await fetch(`/api/auth/${mode}`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ email, password, recaptchaToken }),
      })
      if (!response.ok) {
        const message = await apiError(response, 'Не удалось продолжить')
        if ((mode === 'register' && response.status === 503) || (mode === 'login' && response.status === 403)) setPendingEmail(email)
        throw new Error(message)
      }
      if (mode === 'register') {
        setPendingEmail(email)
      } else {
        const payload = await response.json() as { user: User }
        onAuthenticated(payload.user)
      }
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Не удалось продолжить')
    } finally {
      setSubmitting(false)
    }
  }

  const resend = async () => {
    setSubmitting(true)
    setError('')
    try {
      const recaptchaToken = await executeRecaptcha('resend')
      const response = await fetch('/api/auth/email-verification/resend', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ email: pendingEmail, recaptchaToken }),
      })
      if (!response.ok) throw new Error(await apiError(response, 'Не удалось отправить письмо'))
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Не удалось отправить письмо')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <main className="auth-page">
      <section className="auth-story">
        <a className="auth-brand" href="/"><span><FileText size={19} /></span>Folio</a>
        <div className="auth-story-copy">
          <span className="auth-eyebrow"><Sparkles size={14} /> Resume studio</span>
          <h1>Опыт заслуживает<br /><em>хорошей подачи.</em></h1>
          <p>Соберите профессиональное резюме, проверьте результат и получите готовый PDF за несколько минут.</p>
        </div>
        <p className="auth-footnote">A4 · RU / EN · временные защищённые ссылки</p>
      </section>
      <section className="auth-panel">
        {pendingEmail ? <div className="auth-form auth-confirmation">
          <span className="confirmation-icon"><Mail size={24} /></span>
          <p className="auth-step">02 / Подтверждение</p>
          <h2>Проверьте почту</h2>
          <p className="auth-subtitle">Мы отправили ссылку на <strong>{pendingEmail}</strong>. Она действует один час.</p>
          {error && <div className="auth-error" role="alert">{error}</div>}
          <button className="auth-submit" disabled={submitting} onClick={() => void resend()}>{submitting ? <LoaderCircle className="spin" size={17} /> : <RefreshCw size={16} />}Отправить ещё раз</button>
          <button className="auth-switch" onClick={() => { setPendingEmail(''); setMode('login') }}>Вернуться ко входу</button>
        </div> : <form className="auth-form" onSubmit={submit}>
          <p className="auth-step">01 / Аккаунт</p>
          <h2>{mode === 'login' ? 'С возвращением' : 'Создать аккаунт'}</h2>
          <p className="auth-subtitle">{mode === 'login' ? 'Продолжите работу над своим резюме.' : 'Начните с email и надёжного пароля.'}</p>
          {error && <div className="auth-error" role="alert">{error}</div>}
          <label className="auth-field"><span>Email</span><div><Mail size={16} /><input type="email" value={email} onChange={(event) => setEmail(event.target.value)} placeholder="you@example.com" required autoComplete="email" /></div></label>
          <label className="auth-field"><span>Пароль</span><div><LockKeyhole size={16} /><input type="password" value={password} onChange={(event) => setPassword(event.target.value)} placeholder="Минимум 8 символов" minLength={8} required autoComplete={mode === 'login' ? 'current-password' : 'new-password'} /></div></label>
          <button className="auth-submit" disabled={submitting}>{submitting ? <LoaderCircle className="spin" size={17} /> : <ArrowRight size={17} />}{mode === 'login' ? 'Войти' : 'Зарегистрироваться'}</button>
          <button type="button" className="auth-switch" onClick={() => { setMode(mode === 'login' ? 'register' : 'login'); setError('') }}>
            {mode === 'login' ? 'Нет аккаунта? Создать' : 'Уже есть аккаунт? Войти'}
          </button>
        </form>}
      </section>
    </main>
  )
}

function EmailVerification({ token }: { token: string }) {
  const [status, setStatus] = useState<'loading' | 'success' | 'error'>('loading')
  const [message, setMessage] = useState('Подтверждаем ваш email')

  useEffect(() => {
    fetch('/api/auth/email-verification/confirm', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ token }),
    }).then(async (response) => {
      if (!response.ok) throw new Error(await apiError(response, 'Не удалось подтвердить email'))
      window.history.replaceState(null, '', window.location.pathname)
      setStatus('success')
      setMessage('Email подтверждён. Теперь можно войти в аккаунт.')
    }).catch((cause: unknown) => {
      setStatus('error')
      setMessage(cause instanceof Error ? cause.message : 'Не удалось подтвердить email')
    })
  }, [token])

  return <main className="verification-page"><section>
    <span className={`verification-icon ${status}`}>{status === 'loading' ? <LoaderCircle className="spin" /> : status === 'success' ? <CheckCircle2 /> : <Mail />}</span>
    <p className="auth-step">Folio account</p>
    <h1>{status === 'loading' ? 'Один момент' : status === 'success' ? 'Готово' : 'Ссылка не сработала'}</h1>
    <p>{message}</p>
    {status !== 'loading' && <a href="/">Перейти ко входу <ArrowRight size={16} /></a>}
  </section></main>
}

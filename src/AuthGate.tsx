import { useEffect, useState, type FormEvent } from 'react'
import { ArrowRight, FileText, LoaderCircle, LockKeyhole, Sparkles, UserRound } from 'lucide-react'
import App from './App'
import { apiError, type User } from './auth'
import { executeRecaptcha } from './recaptcha'

export function AuthGate() {
  const [user, setUser] = useState<User | null>(null)
  const [loading, setLoading] = useState(true)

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

  if (loading) return <div className="auth-loading"><LoaderCircle className="spin" /><span>Загружаем Folio</span></div>
  if (!user) return <AuthScreen onAuthenticated={setUser} />
  return <App user={user} onLogout={logout} />
}

function AuthScreen({ onAuthenticated }: { onAuthenticated: (user: User) => void }) {
  const [mode, setMode] = useState<'login' | 'register'>('login')
  const [nickname, setNickname] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const registering = mode === 'register'

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setSubmitting(true)
    setError('')
    try {
      const recaptchaToken = await executeRecaptcha(mode)
      const response = await fetch(`/api/auth/${mode}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ nickname, password, recaptchaToken }),
      })
      if (!response.ok) {
        throw new Error(await apiError(response, 'Не удалось продолжить'))
      }
      const { user } = await response.json() as { user: User }
      onAuthenticated(user)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Не удалось продолжить')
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
        <form className="auth-form" onSubmit={submit}>
          <h2>{registering ? 'Создать аккаунт' : 'Войти в аккаунт'}</h2>
          <p className="auth-subtitle">{registering ? 'Придумайте ник и пароль.' : 'Введите ник и пароль.'}</p>
          {error && <div className="auth-error" role="alert">{error}</div>}
          <label className="auth-field">
            <span>Ник</span>
            <div>
              <UserRound size={16} />
              <input name="nickname" value={nickname} onChange={(event) => setNickname(event.target.value)}
                autoComplete="username" autoCapitalize="none" spellCheck={false} maxLength={40} required />
            </div>
          </label>
          <label className="auth-field">
            <span>Пароль</span>
            <div>
              <LockKeyhole size={16} />
              <input name="password" type="password" value={password} onChange={(event) => setPassword(event.target.value)}
                placeholder={registering ? 'Минимум 8 символов' : undefined} minLength={registering ? 8 : undefined}
                autoComplete={registering ? 'new-password' : 'current-password'} required />
            </div>
          </label>
          <button className="auth-submit" disabled={submitting}>
            {submitting ? <LoaderCircle className="spin" size={17} /> : <ArrowRight size={17} />}
            {registering ? 'Зарегистрироваться' : 'Войти'}
          </button>
          <button type="button" className="auth-switch" disabled={submitting}
            onClick={() => { setMode(registering ? 'login' : 'register'); setError('') }}>
            {registering ? 'Уже есть аккаунт? Войти' : 'Нет аккаунта? Создать'}
          </button>
        </form>
      </section>
    </main>
  )
}

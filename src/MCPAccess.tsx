import { useEffect, useState, type FormEvent } from 'react'
import { Check, Copy, KeyRound, LoaderCircle, Plus, Trash2, X } from 'lucide-react'
import { apiError } from './auth'

type MCPToken = {
  id: string
  name: string
  prefix: string
  createdAt: string
  expiresAt: string
  lastUsedAt?: string
}

export function MCPAccess({ onClose }: { onClose: () => void }) {
  const [tokens, setTokens] = useState<MCPToken[]>([])
  const [name, setName] = useState('My MCP client')
  const [secret, setSecret] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [copied, setCopied] = useState('')

  const load = async () => {
    const response = await fetch('/api/mcp-tokens')
    if (!response.ok) throw new Error(await apiError(response, 'Не удалось загрузить токены'))
    const payload = await response.json() as { tokens: MCPToken[] }
    setTokens(payload.tokens)
  }

  useEffect(() => {
    void load().catch((cause: unknown) => setError(cause instanceof Error ? cause.message : 'Ошибка загрузки')).finally(() => setLoading(false))
  }, [])

  const create = async (event: FormEvent) => {
    event.preventDefault()
    setLoading(true)
    setError('')
    try {
      const response = await fetch('/api/mcp-tokens', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }),
      })
      if (!response.ok) throw new Error(await apiError(response, 'Не удалось создать токен'))
      const payload = await response.json() as { metadata: MCPToken; token: string }
      setSecret(payload.token)
      setTokens((current) => [payload.metadata, ...current])
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Не удалось создать токен')
    } finally {
      setLoading(false)
    }
  }

  const revoke = async (token: MCPToken) => {
    if (!window.confirm(`Отозвать токен «${token.name}»?`)) return
    const response = await fetch(`/api/mcp-tokens/${token.id}`, { method: 'DELETE' })
    if (!response.ok) return setError(await apiError(response, 'Не удалось отозвать токен'))
    setTokens((current) => current.filter((item) => item.id !== token.id))
  }

  const copy = async (value: string, key: string) => {
    await navigator.clipboard.writeText(value)
    setCopied(key)
    window.setTimeout(() => setCopied(''), 1500)
  }

  const endpoint = `${window.location.origin}/mcp`

  return <div className="admin-overlay" role="dialog" aria-modal="true" aria-label="MCP-доступ">
    <div className="mcp-modal">
      <header><div><span>Personal integration</span><h2>MCP-доступ</h2></div><button onClick={onClose} aria-label="Закрыть"><X /></button></header>
      <div className="mcp-content">
        <section className="mcp-connect">
          <span className="upload-icon"><KeyRound /></span>
          <h3>Удалённое подключение</h3>
          <p>Передавайте токен в заголовке <code>Authorization: Bearer &lt;token&gt;</code>.</p>
          <label><span>Streamable HTTP endpoint</span><div><code>{endpoint}</code><button onClick={() => void copy(endpoint, 'endpoint')}>{copied === 'endpoint' ? <Check /> : <Copy />}</button></div></label>
          <form onSubmit={create}>
            <label><span>Название нового токена</span><input value={name} onChange={(event) => setName(event.target.value)} required maxLength={80} /></label>
            <button className="auth-submit" disabled={loading}>{loading ? <LoaderCircle className="spin" size={16} /> : <Plus size={16} />}Создать токен</button>
          </form>
          {secret && <div className="mcp-secret"><strong>Сохраните токен сейчас</strong><p>После закрытия он больше не будет показан.</p><div><code>{secret}</code><button onClick={() => void copy(secret, 'secret')}>{copied === 'secret' ? <Check /> : <Copy />}</button></div></div>}
          {error && <div className="auth-error">{error}</div>}
        </section>
        <section className="mcp-token-list">
          <div className="catalog-heading"><span>Активные токены</span><strong>{tokens.length}</strong></div>
          {!loading && tokens.length === 0 && <p className="mcp-empty">Активных токенов пока нет.</p>}
          {tokens.map((token) => <article className="template-row" key={token.id}>
            <span className="template-row-icon"><KeyRound size={17} /></span>
            <div><strong>{token.name}</strong><p>{token.prefix}… · до {new Date(token.expiresAt).toLocaleDateString('ru-RU')}{token.lastUsedAt ? ` · использован ${new Date(token.lastUsedAt).toLocaleDateString('ru-RU')}` : ''}</p></div>
            <button onClick={() => void revoke(token)} aria-label={`Отозвать ${token.name}`}><Trash2 size={15} /></button>
          </article>)}
        </section>
      </div>
    </div>
  </div>
}

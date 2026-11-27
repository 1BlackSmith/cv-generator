import { useRef, useState, type FormEvent } from 'react'
import { FileCode2, LoaderCircle, Plus, Trash2, X } from 'lucide-react'
import { apiError, type TemplateMetadata } from './auth'

export function AdminTemplates({ templates, onClose, onChanged }: {
  templates: TemplateMetadata[]
  onClose: () => void
  onChanged: () => Promise<void>
}) {
  const [name, setName] = useState('')
  const [locale, setLocale] = useState<'all' | 'ru' | 'en'>('all')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const fileRef = useRef<HTMLInputElement>(null)

  const upload = async (event: FormEvent) => {
    event.preventDefault()
    const file = fileRef.current?.files?.[0]
    if (!file) return setError('Выберите HTML-файл')
    setSaving(true)
    setError('')
    const form = new FormData()
    form.set('name', name)
    form.set('locale', locale)
    form.set('file', file)
    try {
      const response = await fetch('/api/admin/templates', { method: 'POST', body: form })
      if (!response.ok) throw new Error(await apiError(response, 'Не удалось загрузить шаблон'))
      setName('')
      if (fileRef.current) fileRef.current.value = ''
      await onChanged()
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Не удалось загрузить шаблон')
    } finally {
      setSaving(false)
    }
  }

  const remove = async (template: TemplateMetadata) => {
    if (!window.confirm(`Удалить шаблон «${template.name}»?`)) return
    const response = await fetch(`/api/admin/templates/${template.id}`, { method: 'DELETE' })
    if (!response.ok) return setError(await apiError(response, 'Не удалось удалить шаблон'))
    await onChanged()
  }

  return (
    <div className="admin-overlay" role="dialog" aria-modal="true" aria-label="Управление шаблонами">
      <div className="admin-modal">
        <header><div><span>Admin workspace</span><h2>Шаблоны резюме</h2></div><button onClick={onClose} aria-label="Закрыть"><X /></button></header>
        <div className="admin-grid">
          <form className="template-upload" onSubmit={upload}>
            <div className="upload-icon"><FileCode2 /></div>
            <h3>Новый HTML-шаблон</h3>
            <p>Go template с объектами <code>.Resume</code> и <code>.Labels</code>, до 2 МБ.</p>
            {error && <div className="auth-error">{error}</div>}
            <label><span>Название</span><input value={name} onChange={(event) => setName(event.target.value)} required maxLength={100} placeholder="Editorial Dark" /></label>
            <label><span>Язык</span><select value={locale} onChange={(event) => setLocale(event.target.value as 'all' | 'ru' | 'en')}><option value="all">RU + EN</option><option value="ru">RU</option><option value="en">EN</option></select></label>
            <label className="template-file"><span>HTML-файл</span><input ref={fileRef} type="file" accept="text/html,.html" required /></label>
            <button className="auth-submit" disabled={saving}>{saving ? <LoaderCircle className="spin" size={16} /> : <Plus size={16} />}Загрузить шаблон</button>
          </form>
          <section className="template-catalog">
            <div className="catalog-heading"><span>Доступные</span><strong>{templates.length}</strong></div>
            {templates.map((template) => (
              <article key={template.id} className="template-row">
                <span className="template-row-icon"><FileCode2 size={17} /></span>
                <div><strong>{template.name}</strong><p>{template.locale === 'all' ? 'RU + EN' : template.locale.toUpperCase()} · {new Date(template.createdAt).toLocaleDateString('ru-RU')}</p></div>
                {template.isDefault ? <span className="default-badge">Default</span> : <button onClick={() => remove(template)} aria-label={`Удалить ${template.name}`}><Trash2 size={15} /></button>}
              </article>
            ))}
          </section>
        </div>
      </div>
    </div>
  )
}

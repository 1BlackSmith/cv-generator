import { useEffect, useState } from 'react'
import { AlertCircle, Check, LayoutTemplate, LoaderCircle, Plus, X } from 'lucide-react'
import type { TemplateMetadata, User } from './auth'
import type { ResumeData } from './types'

type PreviewState = { html?: string; error?: string }

export function TemplateGallery({ templates, selectedId, resume, user, onSelect, onAdd, onClose }: {
  templates: TemplateMetadata[]
  selectedId: string
  resume: ResumeData
  user: User
  onSelect: (id: string) => void
  onAdd: () => void
  onClose: () => void
}) {
  const [previews, setPreviews] = useState<Record<string, PreviewState>>({})

  useEffect(() => {
    const controller = new AbortController()
    setPreviews({})
    for (const template of templates) {
      void fetch(`/api/templates/${template.id}/preview`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(resume),
        signal: controller.signal,
      }).then(async (response) => {
        if (!response.ok) throw new Error('Не удалось загрузить предпросмотр')
        const html = await response.text()
        setPreviews((current) => ({ ...current, [template.id]: { html } }))
      }).catch((cause: unknown) => {
        if (controller.signal.aborted) return
        setPreviews((current) => ({
          ...current,
          [template.id]: { error: cause instanceof Error ? cause.message : 'Ошибка предпросмотра' },
        }))
      })
    }
    return () => controller.abort()
  }, [resume, templates])

  return (
    <div className="gallery-overlay" role="dialog" aria-modal="true" aria-label="Галерея шаблонов" onMouseDown={(event) => event.target === event.currentTarget && onClose()}>
      <div className="gallery-modal">
        <header className="gallery-header">
          <div>
            <span>Коллекция Folio</span>
            <h2>Выберите характер резюме</h2>
            <p>Каждый макет показан с вашими текущими данными.</p>
          </div>
          <div className="gallery-actions">
            {user.role === 'admin' && <button className="gallery-add" onClick={onAdd}><Plus size={16} /> Добавить шаблон</button>}
            <button className="gallery-close" onClick={onClose} aria-label="Закрыть галерею"><X size={20} /></button>
          </div>
        </header>

        <div className="template-gallery-grid">
          {templates.map((template, index) => {
            const preview = previews[template.id]
            const selected = template.id === selectedId
            return (
              <article className={`template-gallery-card ${selected ? 'selected' : ''}`} key={template.id}>
                <div className="template-browser-bar"><i /><i /><i /><span>{String(index + 1).padStart(2, '0')}</span></div>
                <div className="template-preview-stage">
                  {preview?.html && <iframe sandbox="" srcDoc={preview.html} title={`Предпросмотр шаблона ${template.name}`} />}
                  {!preview && <div className="template-preview-status"><LoaderCircle className="spin" size={20} /><span>Готовим макет</span></div>}
                  {preview?.error && <div className="template-preview-status error"><AlertCircle size={20} /><span>{preview.error}</span></div>}
                </div>
                <footer>
                  <div>
                    <span>{template.locale === 'all' ? 'RU / EN' : template.locale.toUpperCase()}{template.isDefault ? ' · Базовый' : ''}</span>
                    <h3>{template.name}</h3>
                  </div>
                  <button className={selected ? 'selected' : ''} onClick={() => { onSelect(template.id); onClose() }}>
                    {selected ? <Check size={15} /> : <LayoutTemplate size={15} />}
                    {selected ? 'Выбран' : 'Выбрать'}
                  </button>
                </footer>
              </article>
            )
          })}
        </div>
      </div>
    </div>
  )
}

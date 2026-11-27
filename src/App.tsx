import { useEffect, useRef, useState, type ChangeEvent, type ReactNode } from 'react'
import {
  ArrowDownToLine,
  BriefcaseBusiness,
  Check,
  ChevronDown,
  CircleUserRound,
  Eye,
  ExternalLink,
  FileText,
  FolderKanban,
  GraduationCap,
  ImagePlus,
  Languages,
  LayoutTemplate,
  LayoutList,
  KeyRound,
  LoaderCircle,
  Link2,
  LogOut,
  Plus,
  RotateCcw,
  ShieldCheck,
  Sparkles,
  Trash2,
  UserRound,
  Wrench,
} from 'lucide-react'
import { ResumePreview } from './ResumePreview'
import { sampleData } from './sampleData'
import type { Education, Experience, Language, Project, ResumeData, Skill } from './types'
import { AdminTemplates } from './AdminTemplates'
import { TemplateGallery } from './TemplateGallery'
import { MCPAccess } from './MCPAccess'
import type { TemplateMetadata, User } from './auth'

const STORAGE_KEY = 'folio-resume-draft'

type GeneratedResume = {
  url: string
  previewUrl: string
  downloadUrl: string
  expiresAt: string
}

const emptySkill = (): Skill => ({ category: '', items: '' })
const emptyExperience = (): Experience => ({
  company: '', role: '', period: '', location: '', description: '', stack: '',
})
const emptyProject = (): Project => ({ name: '', link: '', description: '' })
const emptyEducation = (): Education => ({ institution: '', degree: '', period: '' })
const emptyLanguage = (): Language => ({ name: '', level: '' })

function loadDraft(): ResumeData {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    return saved ? JSON.parse(saved) as ResumeData : sampleData
  } catch {
    return sampleData
  }
}

function App({ user, onLogout }: { user: User; onLogout: () => Promise<void> }) {
  const [data, setData] = useState<ResumeData>(loadDraft)
  const [activeView, setActiveView] = useState<'editor' | 'preview'>('editor')
  const [isGenerating, setIsGenerating] = useState(false)
  const [generatedResume, setGeneratedResume] = useState<GeneratedResume | null>(null)
  const [error, setError] = useState('')
  const [saved, setSaved] = useState(false)
  const [templates, setTemplates] = useState<TemplateMetadata[]>([])
  const [templateId, setTemplateId] = useState('')
  const [showGallery, setShowGallery] = useState(false)
  const [showAdmin, setShowAdmin] = useState(false)
  const [showMCP, setShowMCP] = useState(false)
  const saveTimer = useRef<number | undefined>(undefined)

  useEffect(() => {
    window.clearTimeout(saveTimer.current)
    saveTimer.current = window.setTimeout(() => {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(data))
      setSaved(true)
      window.setTimeout(() => setSaved(false), 1400)
    }, 500)
    return () => window.clearTimeout(saveTimer.current)
  }, [data])

  useEffect(() => setGeneratedResume(null), [data])

  const loadTemplates = async () => {
    const response = await fetch('/api/templates')
    if (!response.ok) return
    const payload = await response.json() as { templates: TemplateMetadata[] }
    setTemplates(payload.templates)
    setTemplateId((current) => payload.templates.some((item) => item.id === current)
      ? current
      : payload.templates.find((item) => item.isDefault)?.id || payload.templates[0]?.id || '')
  }

  useEffect(() => { void loadTemplates() }, [])

  const updateRoot = (field: keyof ResumeData, value: string) => {
    setData((current) => ({ ...current, [field]: value }))
  }

  const updateContact = (field: keyof ResumeData['contacts'], value: string) => {
    setData((current) => ({ ...current, contacts: { ...current.contacts, [field]: value } }))
  }

  const updateArray = <K extends 'skills' | 'experience' | 'projects' | 'education' | 'languages'>(
    key: K,
    index: number,
    field: keyof ResumeData[K][number],
    value: string,
  ) => {
    setData((current) => ({
      ...current,
      [key]: current[key].map((item, itemIndex) =>
        itemIndex === index ? { ...item, [field]: value } : item,
      ),
    }))
  }

  const addArrayItem = <K extends 'skills' | 'experience' | 'projects' | 'education' | 'languages'>(
    key: K,
    item: ResumeData[K][number],
  ) => setData((current) => ({ ...current, [key]: [...current[key], item] }))

  const removeArrayItem = <K extends 'skills' | 'experience' | 'projects' | 'education' | 'languages'>(
    key: K,
    index: number,
  ) => setData((current) => ({ ...current, [key]: current[key].filter((_, i) => i !== index) }))

  const handlePhoto = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    if (!file) return
    if (file.size > 4 * 1024 * 1024) {
      setError('Фото должно быть меньше 4 МБ')
      event.target.value = ''
      return
    }
    const reader = new FileReader()
    reader.onload = () => {
      updateRoot('photo', String(reader.result))
      setError('')
    }
    reader.readAsDataURL(file)
  }

  const generatePdf = async () => {
    setIsGenerating(true)
    setError('')
    try {
      const response = await fetch(`/api/resumes${templateId ? `?templateId=${encodeURIComponent(templateId)}` : ''}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(data),
      })
      if (!response.ok) {
        const payload = await response.json().catch(() => null) as { error?: string } | null
        throw new Error(payload?.error || 'Не удалось сформировать PDF')
      }
      const generated = await response.json() as GeneratedResume
      setGeneratedResume(generated)
      const link = document.createElement('a')
      link.href = generated.downloadUrl
      link.rel = 'noopener'
      link.click()
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'Не удалось сформировать PDF')
    } finally {
      setIsGenerating(false)
    }
  }

  const completion = Math.round([
    data.name, data.position, data.contacts.email, data.summary,
    data.skills.some((item) => item.items),
    data.experience.some((item) => item.company),
    data.education.some((item) => item.institution),
  ].filter(Boolean).length / 7 * 100)

  return (
    <div className="app-shell">
      <header className="app-header">
        <a className="brand" href="#top" aria-label="Folio, на главную">
          <span className="brand-mark"><FileText size={18} /></span>
          <span>Folio</span>
        </a>
        <div className="header-status">
          <span className={`save-status ${saved ? 'visible' : ''}`}><Check size={14} /> Черновик сохранён</span>
          <div className="locale-switch" role="group" aria-label="Язык шаблона">
            <button className={(data.locale ?? 'ru') === 'ru' ? 'active' : ''} onClick={() => setData((current) => ({ ...current, locale: 'ru' }))}>RU</button>
            <button className={data.locale === 'en' ? 'active' : ''} onClick={() => setData((current) => ({ ...current, locale: 'en' }))}>EN</button>
          </div>
          <div className="completion" title={`Заполнено на ${completion}%`}>
            <span>Готовность</span>
            <div><i style={{ width: `${completion}%` }} /></div>
            <strong>{completion}%</strong>
          </div>
        </div>
        <div className="account-actions">
          <button className="mcp-button" onClick={() => setShowMCP(true)} title="MCP-доступ"><KeyRound size={16} /></button>
          {user.role === 'admin' && <button className="admin-button" onClick={() => setShowAdmin(true)} title="Управление шаблонами"><ShieldCheck size={16} /></button>}
          <span className="account-nickname" title={user.nickname}>{user.nickname}</span>
          <button className="logout-button" onClick={() => void onLogout()} title="Выйти"><LogOut size={16} /></button>
        </div>
        <button className="download-button header-download" onClick={generatePdf} disabled={isGenerating}>
          {isGenerating ? <LoaderCircle className="spin" size={17} /> : <ArrowDownToLine size={17} />}
          {isGenerating ? 'Собираем PDF' : 'Скачать PDF'}
        </button>
      </header>

      <div className="mobile-switcher" role="tablist" aria-label="Режим отображения">
        <button className={activeView === 'editor' ? 'active' : ''} onClick={() => setActiveView('editor')}>
          <LayoutList size={16} /> Редактор
        </button>
        <button className={activeView === 'preview' ? 'active' : ''} onClick={() => setActiveView('preview')}>
          <Eye size={16} /> Превью
        </button>
      </div>

      <main className="workspace" id="top">
        <section className={`editor-pane ${activeView !== 'editor' ? 'mobile-hidden' : ''}`}>
          <div className="editor-intro">
            <span className="intro-icon"><Sparkles size={17} /></span>
            <div>
              <p>Конструктор резюме</p>
              <h1>Расскажите о себе</h1>
              <span>Изменения сразу появятся в макете справа.</span>
            </div>
          </div>

          <div className="template-picker">
            <span>Шаблон PDF</span>
            <button onClick={() => setShowGallery(true)}>
              <span className="template-picker-icon"><LayoutTemplate size={16} /></span>
              <span><strong>{templates.find((template) => template.id === templateId)?.name || 'Выберите шаблон'}</strong><small>Открыть галерею и посмотреть макеты</small></span>
              <span className="template-picker-count">{templates.length}</span>
            </button>
          </div>

          {error && <div className="error-message" role="alert">{error}</div>}
          {generatedResume && (
            <div className="generated-resume" role="status">
              <span className="generated-icon"><Link2 size={17} /></span>
              <div className="generated-info">
                <strong>PDF готов</strong>
                <p>Ссылка активна до {new Date(generatedResume.expiresAt).toLocaleString('ru-RU')}</p>
              </div>
              <div className="generated-actions">
                <a href={generatedResume.previewUrl} target="_blank" rel="noreferrer">
                  Открыть <ExternalLink size={14} />
                </a>
                <a href={generatedResume.downloadUrl}>
                  Скачать <ArrowDownToLine size={14} />
                </a>
              </div>
            </div>
          )}

          <FormSection icon={<UserRound size={18} />} title="Основное" subtitle="Имя, позиция и фото" defaultOpen>
            <div className="photo-control">
              <div className="photo-control-preview">
                {data.photo ? <img src={data.photo} alt="Загруженный портрет" /> : <CircleUserRound size={28} />}
              </div>
              <div>
                <label className="file-button">
                  <ImagePlus size={15} /> {data.photo ? 'Заменить фото' : 'Загрузить фото'}
                  <input type="file" accept="image/png,image/jpeg,image/webp" onChange={handlePhoto} />
                </label>
                <p>JPG, PNG или WebP до 4 МБ</p>
              </div>
              {data.photo && (
                <button className="icon-button" onClick={() => updateRoot('photo', '')} aria-label="Удалить фото">
                  <Trash2 size={16} />
                </button>
              )}
            </div>
            <Field label="Имя и фамилия" value={data.name} onChange={(value) => updateRoot('name', value)} placeholder="Анна Смирнова" />
            <Field label="Желаемая позиция" value={data.position} onChange={(value) => updateRoot('position', value)} placeholder="Senior Product Designer" />
            <Field label="Локация" value={data.location} onChange={(value) => updateRoot('location', value)} placeholder="Москва, Россия" />
          </FormSection>

          <FormSection icon={<CircleUserRound size={18} />} title="Контакты" subtitle="Как с вами связаться" defaultOpen>
            <Field label="Email" type="email" value={data.contacts.email} onChange={(value) => updateContact('email', value)} placeholder="name@example.com" />
            <Field label="LinkedIn" value={data.contacts.linkedin} onChange={(value) => updateContact('linkedin', value)} placeholder="linkedin.com/in/name" />
            <Field label="GitHub" value={data.contacts.github} onChange={(value) => updateContact('github', value)} placeholder="github.com/name" />
          </FormSection>

          <FormSection icon={<FileText size={18} />} title="О себе" subtitle="Короткое профессиональное интро" defaultOpen>
            <TextArea label="Summary" value={data.summary} onChange={(value) => updateRoot('summary', value)} placeholder="Опыт, специализация и главная профессиональная ценность..." rows={5} />
          </FormSection>

          <FormSection icon={<Wrench size={18} />} title="Навыки" subtitle={`${data.skills.length} ${plural(data.skills.length, 'группа', 'группы', 'групп')}`}>
            {data.skills.map((skill, index) => (
              <RepeatCard key={index} title={skill.category || `Группа ${index + 1}`} onRemove={() => removeArrayItem('skills', index)}>
                <Field label="Категория" value={skill.category} onChange={(value) => updateArray('skills', index, 'category', value)} placeholder="Backend" />
                <TextArea label="Навыки через запятую" value={skill.items} onChange={(value) => updateArray('skills', index, 'items', value)} placeholder="Node.js, TypeScript, PostgreSQL" rows={3} />
              </RepeatCard>
            ))}
            <AddButton label="Добавить группу" onClick={() => addArrayItem('skills', emptySkill())} />
          </FormSection>

          <FormSection icon={<BriefcaseBusiness size={18} />} title="Опыт работы" subtitle={`${data.experience.length} ${plural(data.experience.length, 'место', 'места', 'мест')}`} defaultOpen>
            {data.experience.map((item, index) => (
              <RepeatCard key={index} title={item.company || `Место работы ${index + 1}`} onRemove={() => removeArrayItem('experience', index)}>
                <div className="field-grid">
                  <Field label="Компания" value={item.company} onChange={(value) => updateArray('experience', index, 'company', value)} placeholder="Название компании" />
                  <Field label="Роль" value={item.role} onChange={(value) => updateArray('experience', index, 'role', value)} placeholder="Ваша должность" />
                  <Field label="Период" value={item.period} onChange={(value) => updateArray('experience', index, 'period', value)} placeholder="2022 — сейчас" />
                  <Field label="Локация" value={item.location} onChange={(value) => updateArray('experience', index, 'location', value)} placeholder="Москва" />
                </div>
                <TextArea label="Достижения, каждое с новой строки" value={item.description} onChange={(value) => updateArray('experience', index, 'description', value)} placeholder={'Запустил новый продукт...\nУвеличил конверсию на 20%...'} rows={5} />
                <Field label="Стек / инструменты" value={item.stack} onChange={(value) => updateArray('experience', index, 'stack', value)} placeholder="React, TypeScript, Figma" />
              </RepeatCard>
            ))}
            <AddButton label="Добавить место работы" onClick={() => addArrayItem('experience', emptyExperience())} />
          </FormSection>

          <FormSection icon={<FolderKanban size={18} />} title="Pet-проекты" subtitle={`${data.projects.length} ${plural(data.projects.length, 'проект', 'проекта', 'проектов')}`}>
            {data.projects.map((project, index) => (
              <RepeatCard key={index} title={project.name || `Проект ${index + 1}`} onRemove={() => removeArrayItem('projects', index)}>
                <Field label="Название" value={project.name} onChange={(value) => updateArray('projects', index, 'name', value)} placeholder="Название проекта" />
                <Field label="Ссылка" value={project.link} onChange={(value) => updateArray('projects', index, 'link', value)} placeholder="project.example.com" />
                <TextArea label="Описание" value={project.description} onChange={(value) => updateArray('projects', index, 'description', value)} placeholder="Что вы сделали и какого результата достигли" rows={4} />
              </RepeatCard>
            ))}
            <AddButton label="Добавить проект" onClick={() => addArrayItem('projects', emptyProject())} />
          </FormSection>

          <FormSection icon={<GraduationCap size={18} />} title="Образование" subtitle={`${data.education.length} ${plural(data.education.length, 'запись', 'записи', 'записей')}`}>
            {data.education.map((item, index) => (
              <RepeatCard key={index} title={item.institution || `Образование ${index + 1}`} onRemove={() => removeArrayItem('education', index)}>
                <Field label="Учебное заведение" value={item.institution} onChange={(value) => updateArray('education', index, 'institution', value)} placeholder="Университет" />
                <Field label="Специальность" value={item.degree} onChange={(value) => updateArray('education', index, 'degree', value)} placeholder="Бакалавр, Прикладная информатика" />
                <Field label="Период" value={item.period} onChange={(value) => updateArray('education', index, 'period', value)} placeholder="2016 — 2020" />
              </RepeatCard>
            ))}
            <AddButton label="Добавить образование" onClick={() => addArrayItem('education', emptyEducation())} />
          </FormSection>

          <FormSection icon={<Languages size={18} />} title="Языки" subtitle={`${data.languages.length} ${plural(data.languages.length, 'язык', 'языка', 'языков')}`}>
            {data.languages.map((language, index) => (
              <RepeatCard key={index} title={language.name || `Язык ${index + 1}`} onRemove={() => removeArrayItem('languages', index)} compact>
                <div className="field-grid">
                  <Field label="Язык" value={language.name} onChange={(value) => updateArray('languages', index, 'name', value)} placeholder="English" />
                  <Field label="Уровень" value={language.level} onChange={(value) => updateArray('languages', index, 'level', value)} placeholder="C1 · Advanced" />
                </div>
              </RepeatCard>
            ))}
            <AddButton label="Добавить язык" onClick={() => addArrayItem('languages', emptyLanguage())} />
          </FormSection>

          <div className="editor-footer">
            <button className="reset-button" onClick={() => setData(sampleData)}><RotateCcw size={15} /> Вернуть пример</button>
            <button className="download-button" onClick={generatePdf} disabled={isGenerating}>
              {isGenerating ? <LoaderCircle className="spin" size={17} /> : <ArrowDownToLine size={17} />}
              {isGenerating ? 'Собираем PDF' : 'Скачать PDF'}
            </button>
          </div>
        </section>

        <section className={`preview-pane ${activeView !== 'preview' ? 'mobile-hidden' : ''}`}>
          <div className="preview-toolbar">
            <div><Eye size={15} /> Предпросмотр <span>A4</span></div>
            <p>PDF сохранит этот макет и активные ссылки</p>
          </div>
          <div className="preview-scroll">
            <div className="preview-scale-wrap">
              <ResumePreview data={data} />
            </div>
          </div>
        </section>
      </main>
      {showGallery && <TemplateGallery
        templates={templates}
        selectedId={templateId}
        resume={data}
        user={user}
        onSelect={setTemplateId}
        onAdd={() => { setShowGallery(false); setShowAdmin(true) }}
        onClose={() => setShowGallery(false)}
      />}
      {showAdmin && <AdminTemplates templates={templates} onClose={() => setShowAdmin(false)} onChanged={loadTemplates} />}
      {showMCP && <MCPAccess onClose={() => setShowMCP(false)} />}
    </div>
  )
}

function FormSection({ icon, title, subtitle, children, defaultOpen = false }: {
  icon: ReactNode
  title: string
  subtitle: string
  children: ReactNode
  defaultOpen?: boolean
}) {
  const [open, setOpen] = useState(defaultOpen)
  return (
    <section className={`form-section ${open ? 'open' : ''}`}>
      <button className="form-section-header" onClick={() => setOpen((value) => !value)} aria-expanded={open}>
        <span className="section-icon">{icon}</span>
        <span className="section-heading"><strong>{title}</strong><small>{subtitle}</small></span>
        <ChevronDown className="chevron" size={18} />
      </button>
      {open && <div className="form-section-body">{children}</div>}
    </section>
  )
}

function Field({ label, value, onChange, placeholder, type = 'text' }: {
  label: string
  value: string
  onChange: (value: string) => void
  placeholder?: string
  type?: string
}) {
  return (
    <label className="field">
      <span>{label}</span>
      <input type={type} value={value} onChange={(event) => onChange(event.target.value)} placeholder={placeholder} />
    </label>
  )
}

function TextArea({ label, value, onChange, placeholder, rows }: {
  label: string
  value: string
  onChange: (value: string) => void
  placeholder?: string
  rows: number
}) {
  return (
    <label className="field">
      <span>{label}</span>
      <textarea value={value} onChange={(event) => onChange(event.target.value)} placeholder={placeholder} rows={rows} />
    </label>
  )
}

function RepeatCard({ title, onRemove, children, compact = false }: {
  title: string
  onRemove: () => void
  children: ReactNode
  compact?: boolean
}) {
  return (
    <div className={`repeat-card ${compact ? 'compact' : ''}`}>
      <div className="repeat-card-header"><strong>{title}</strong><button onClick={onRemove} aria-label={`Удалить ${title}`}><Trash2 size={15} /></button></div>
      {children}
    </div>
  )
}

function AddButton({ label, onClick }: { label: string; onClick: () => void }) {
  return <button className="add-button" onClick={onClick}><Plus size={16} /> {label}</button>
}

function plural(value: number, one: string, few: string, many: string) {
  const mod10 = value % 10
  const mod100 = value % 100
  if (mod10 === 1 && mod100 !== 11) return one
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return few
  return many
}

export default App

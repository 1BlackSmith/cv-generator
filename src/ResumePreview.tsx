import { ExternalLink, Github, Linkedin, Mail, MapPin } from 'lucide-react'
import type { ResumeData } from './types'

type Props = {
  data: ResumeData
}

const cleanUrl = (value: string) => {
  if (!value) return '#'
  return /^https?:\/\//i.test(value) ? value : `https://${value}`
}

const lines = (value: string) => value.split('\n').map((line) => line.trim()).filter(Boolean)

export function ResumePreview({ data }: Props) {
  const locale = data.locale ?? 'ru'
  const copy = translations[locale]
  const hasContacts = data.contacts.email || data.contacts.linkedin || data.contacts.github

  return (
    <article className="resume-page" aria-label={copy.previewLabel} lang={locale}>
      <aside className="resume-aside">
        <div className="aside-topline" />
        {data.photo ? (
          <img className="resume-photo" src={data.photo} alt="" />
        ) : (
          <div className="photo-placeholder" aria-hidden="true">
            {data.name
              .split(' ')
              .slice(0, 2)
              .map((part) => part[0])
              .join('') || 'CV'}
          </div>
        )}

        <div className="aside-section contact-section">
          <h2>{copy.contacts}</h2>
          {!hasContacts && <p className="empty-copy">{copy.emptyContacts}</p>}
          {data.location && (
            <div className="contact-row">
              <MapPin size={13} />
              <span>{data.location}</span>
            </div>
          )}
          {data.contacts.email && (
            <a className="contact-row" href={`mailto:${data.contacts.email}`}>
              <Mail size={13} />
              <span>{data.contacts.email}</span>
            </a>
          )}
          {data.contacts.linkedin && (
            <a className="contact-row" href={cleanUrl(data.contacts.linkedin)}>
              <Linkedin size={13} />
              <span>{data.contacts.linkedin.replace(/^https?:\/\//, '')}</span>
            </a>
          )}
          {data.contacts.github && (
            <a className="contact-row" href={cleanUrl(data.contacts.github)}>
              <Github size={13} />
              <span>{data.contacts.github.replace(/^https?:\/\//, '')}</span>
            </a>
          )}
        </div>

        {data.skills.some((skill) => skill.category || skill.items) && (
          <div className="aside-section">
            <h2>{copy.skills}</h2>
            <div className="skill-list">
              {data.skills.map((skill, index) =>
                skill.category || skill.items ? (
                  <div className="skill-item" key={index}>
                    {skill.category && <h3>{skill.category}</h3>}
                    {skill.items && <p>{skill.items}</p>}
                  </div>
                ) : null,
              )}
            </div>
          </div>
        )}

        {data.languages.some((language) => language.name || language.level) && (
          <div className="aside-section language-section">
            <h2>{copy.languages}</h2>
            {data.languages.map((language, index) =>
              language.name || language.level ? (
                <div className="language-row" key={index}>
                  <strong>{language.name}</strong>
                  <span>{language.level}</span>
                </div>
              ) : null,
            )}
          </div>
        )}
      </aside>

      <main className="resume-main">
        <header className="resume-heading">
          <h1>{data.name || copy.defaultName}</h1>
          <p>{data.position || copy.defaultPosition}</p>
        </header>

        {data.summary && (
          <section className="resume-section summary-section">
            <SectionTitle number="01" title={copy.about} />
            <p className="summary-text">{data.summary}</p>
          </section>
        )}

        {data.experience.some((item) => item.company || item.role || item.description) && (
          <section className="resume-section">
            <SectionTitle number="02" title={copy.experience} />
            <div className="timeline">
              {data.experience.map((item, index) =>
                item.company || item.role || item.description ? (
                  <div className="timeline-item" key={index}>
                    <div className="timeline-dot" />
                    <div className="timeline-meta">
                      <span>{item.period}</span>
                      <span>{item.location}</span>
                    </div>
                    <div className="timeline-title">
                      <h3>{item.role}</h3>
                      <strong>{item.company}</strong>
                    </div>
                    {item.description && (
                      <ul>
                        {lines(item.description).map((line, lineIndex) => (
                          <li key={lineIndex}>{line.replace(/^[-•]\s*/, '')}</li>
                        ))}
                      </ul>
                    )}
                    {item.stack && <p className="stack-line"><span>{copy.tools}</span> {item.stack}</p>}
                  </div>
                ) : null,
              )}
            </div>
          </section>
        )}

        {data.projects.some((project) => project.name || project.description) && (
          <section className="resume-section">
            <SectionTitle number="03" title={copy.projects} />
            <div className="project-list">
              {data.projects.map((project, index) =>
                project.name || project.description ? (
                  <div className="project-item" key={index}>
                    <div className="project-heading">
                      <h3>{project.name}</h3>
                      {project.link && (
                        <a href={cleanUrl(project.link)} aria-label={`${copy.openProject} ${project.name}`}>
                          <ExternalLink size={14} />
                        </a>
                      )}
                    </div>
                    <p>{project.description}</p>
                    {project.link && <span className="project-link">{project.link.replace(/^https?:\/\//, '')}</span>}
                  </div>
                ) : null,
              )}
            </div>
          </section>
        )}

        {data.education.some((item) => item.institution || item.degree) && (
          <section className="resume-section">
            <SectionTitle number="04" title={copy.education} />
            <div className="education-list">
              {data.education.map((item, index) =>
                item.institution || item.degree ? (
                  <div className="education-item" key={index}>
                    <span>{item.period}</span>
                    <div>
                      <h3>{item.institution}</h3>
                      <p>{item.degree}</p>
                    </div>
                  </div>
                ) : null,
              )}
            </div>
          </section>
        )}
      </main>
    </article>
  )
}

const translations = {
  ru: {
    previewLabel: 'Предпросмотр резюме',
    contacts: 'Контакты',
    emptyContacts: 'Добавьте способы связи',
    skills: 'Навыки',
    languages: 'Языки',
    defaultName: 'Ваше имя',
    defaultPosition: 'Желаемая позиция',
    about: 'Обо мне',
    experience: 'Опыт',
    tools: 'Инструменты',
    projects: 'Проекты',
    openProject: 'Открыть',
    education: 'Образование',
  },
  en: {
    previewLabel: 'Resume preview',
    contacts: 'Contacts',
    emptyContacts: 'Add contact details',
    skills: 'Skills',
    languages: 'Languages',
    defaultName: 'Your name',
    defaultPosition: 'Target position',
    about: 'Profile',
    experience: 'Experience',
    tools: 'Tools',
    projects: 'Projects',
    openProject: 'Open',
    education: 'Education',
  },
} as const

function SectionTitle({ number, title }: { number: string; title: string }) {
  return (
    <div className="resume-section-title">
      <span>{number}</span>
      <h2>{title}</h2>
      <div />
    </div>
  )
}

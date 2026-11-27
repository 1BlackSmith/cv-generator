import type { ResumeData } from './types'

export const sampleData: ResumeData = {
  locale: 'ru',
  photo: '',
  name: 'Демо-кандидат',
  position: 'Senior Product Designer',
  location: 'Санкт-Петербург, Россия',
  contacts: {
    email: 'designer@example.com',
    linkedin: '',
    github: '',
  },
  summary:
    'Продуктовый дизайнер с 6-летним опытом создания сложных B2B-сервисов. Соединяю исследования, системное мышление и визуальный дизайн, чтобы превращать запутанные процессы в ясные пользовательские сценарии.',
  skills: [
    { category: 'Design', items: 'Product design, UX/UI, Prototyping, Design systems' },
    { category: 'Research', items: 'Customer interviews, JTBD, Usability testing' },
    { category: 'Tools', items: 'Figma, FigJam, Maze, Notion, Amplitude' },
  ],
  experience: [
    {
      company: 'Демо-компания',
      role: 'Senior Product Designer',
      period: 'Май 2022 — настоящее время',
      location: 'Санкт-Петербург',
      description:
        'Перезапустил ключевой сценарий аналитической платформы и сократил время настройки отчёта на 34%.\nСоздал дизайн-систему из 60+ компонентов совместно с frontend-командой.\nПровёл 25 интервью с пользователями и сформировал продуктовую стратегию на два квартала.',
      stack: 'Figma, Storybook, Amplitude, Linear',
    },
    {
      company: 'Демо-студия',
      role: 'Product Designer',
      period: 'Август 2019 — Апрель 2022',
      location: 'Москва',
      description:
        'Проектировал веб- и мобильные продукты для fintech и retail клиентов.\nВёл проекты от исследования и концепции до запуска и анализа метрик.',
      stack: 'Figma, Miro, Principle, Jira',
    },
  ],
  projects: [
    {
      name: 'Route — планировщик путешествий',
      link: 'route.example.com',
      description:
        'Спроектировал и запустил MVP планировщика совместных поездок. Провёл 12 проблемных интервью, собрал интерактивный прототип и проверил его на первых пользователях.',
    },
  ],
  education: [
    {
      institution: 'Демо-университет',
      degree: 'Магистр, Информационный дизайн',
      period: '2017 — 2019',
    },
  ],
  languages: [
    { name: 'Русский', level: 'Родной' },
    { name: 'English', level: 'C1 · Advanced' },
  ],
}

export type Skill = {
  category: string
  items: string
}

export type Experience = {
  company: string
  role: string
  period: string
  location: string
  description: string
  stack: string
}

export type Project = {
  name: string
  link: string
  description: string
}

export type Education = {
  institution: string
  degree: string
  period: string
}

export type Language = {
  name: string
  level: string
}

export type ResumeData = {
  locale: 'ru' | 'en'
  photo: string
  name: string
  position: string
  location: string
  contacts: {
    email: string
    linkedin: string
    github: string
  }
  summary: string
  skills: Skill[]
  experience: Experience[]
  projects: Project[]
  education: Education[]
  languages: Language[]
}

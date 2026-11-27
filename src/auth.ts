export type User = {
  id: string
  email: string
  role: 'user' | 'admin'
  emailVerified: boolean
  createdAt: string
}

export type TemplateMetadata = {
  id: string
  name: string
  locale: 'all' | 'ru' | 'en'
  isDefault: boolean
  createdAt: string
}

export async function apiError(response: Response, fallback: string) {
  const payload = await response.json().catch(() => null) as { error?: string } | null
  return payload?.error || fallback
}

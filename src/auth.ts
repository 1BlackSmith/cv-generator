export type User = {
  id: string
  nickname: string
  role: 'user' | 'admin'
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

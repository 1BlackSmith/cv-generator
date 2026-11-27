type PublicConfig = { recaptcha: { enabled: boolean; siteKey: string } }

declare global {
  interface Window {
    grecaptcha?: {
      ready: (callback: () => void) => void
      execute: (siteKey: string, options: { action: string }) => Promise<string>
    }
  }
}

let configPromise: Promise<PublicConfig> | undefined
let scriptPromise: Promise<void> | undefined

async function publicConfig() {
  configPromise ??= fetch('/api/config/public').then((response) => {
    if (!response.ok) throw new Error('Не удалось загрузить настройки безопасности')
    return response.json() as Promise<PublicConfig>
  })
  return configPromise
}

function loadScript(siteKey: string) {
  if (window.grecaptcha) return Promise.resolve()
  scriptPromise ??= new Promise<void>((resolve, reject) => {
    const script = document.createElement('script')
    script.src = `https://www.google.com/recaptcha/api.js?render=${encodeURIComponent(siteKey)}`
    script.async = true
    script.onload = () => resolve()
    script.onerror = () => reject(new Error('Не удалось загрузить reCAPTCHA'))
    document.head.appendChild(script)
  })
  return scriptPromise
}

export async function executeRecaptcha(action: 'login' | 'register' | 'resend') {
  const { recaptcha } = await publicConfig()
  if (!recaptcha.enabled) return ''
  await loadScript(recaptcha.siteKey)
  return new Promise<string>((resolve, reject) => {
    window.grecaptcha?.ready(() => {
      window.grecaptcha?.execute(recaptcha.siteKey, { action }).then(resolve, reject)
    })
  })
}

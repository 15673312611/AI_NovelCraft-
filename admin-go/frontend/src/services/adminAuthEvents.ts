export interface AdminAuthNotice {
  message: string
  status?: number
  source?: string
}

const ADMIN_AUTH_REQUIRED_EVENT = 'admin-auth-required'
const ADMIN_AUTH_NOTICE_KEY = 'admin_auth_notice'

export function emitAdminAuthRequired(detail: AdminAuthNotice) {
  if (typeof window === 'undefined') {
    return
  }

  try {
    window.sessionStorage.setItem(ADMIN_AUTH_NOTICE_KEY, JSON.stringify(detail))
  } catch {
    // ignore storage failures
  }

  window.dispatchEvent(new CustomEvent<AdminAuthNotice>(ADMIN_AUTH_REQUIRED_EVENT, { detail }))
}

export function subscribeAdminAuthRequired(listener: (detail: AdminAuthNotice) => void) {
  if (typeof window === 'undefined') {
    return () => undefined
  }

  const handler = (event: Event) => {
    listener((event as CustomEvent<AdminAuthNotice>).detail)
  }

  window.addEventListener(ADMIN_AUTH_REQUIRED_EVENT, handler)
  return () => window.removeEventListener(ADMIN_AUTH_REQUIRED_EVENT, handler)
}

export function consumeAdminAuthNotice(): AdminAuthNotice | null {
  if (typeof window === 'undefined') {
    return null
  }

  const raw = window.sessionStorage.getItem(ADMIN_AUTH_NOTICE_KEY)
  if (!raw) {
    return null
  }

  window.sessionStorage.removeItem(ADMIN_AUTH_NOTICE_KEY)

  try {
    const parsed = JSON.parse(raw) as Partial<AdminAuthNotice>
    if (!parsed || typeof parsed.message !== 'string' || !parsed.message.trim()) {
      return null
    }

    return {
      message: parsed.message,
      status: typeof parsed.status === 'number' ? parsed.status : undefined,
      source: typeof parsed.source === 'string' ? parsed.source : undefined,
    }
  } catch {
    return null
  }
}

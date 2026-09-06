const TOKEN_STORAGE_KEY = 'token'
const AUTH_EXPIRED_EVENT = 'auth:expired'

let installed = false
let expiring = false

export const clearStoredAuth = () => {
  localStorage.removeItem(TOKEN_STORAGE_KEY)
}

export const expireAuthSession = () => {
  if (expiring) return
  expiring = true
  clearStoredAuth()
  window.dispatchEvent(new CustomEvent(AUTH_EXPIRED_EVENT))
  window.setTimeout(() => {
    expiring = false
  }, 1000)
}

export const onAuthExpired = (handler: () => void) => {
  window.addEventListener(AUTH_EXPIRED_EVENT, handler)
  return () => window.removeEventListener(AUTH_EXPIRED_EVENT, handler)
}

const shouldHandleUnauthorized = (input: RequestInfo | URL) => {
  const url = typeof input === 'string'
    ? input
    : input instanceof URL
      ? input.pathname
      : input.url

  if (!url.includes('/api/')) return false
  return !/\/api\/auth\/(login|register|email(?:\/|$)|wechat(?:\/|$))/.test(url)
}

export const installAuthFetchGuard = () => {
  if (installed || typeof window === 'undefined') return
  installed = true

  const nativeFetch = window.fetch.bind(window)
  window.fetch = async (input: RequestInfo | URL, init?: RequestInit) => {
    const response = await nativeFetch(input, init)
    if (response.status === 401 && shouldHandleUnauthorized(input)) {
      expireAuthSession()
    }
    return response
  }
}

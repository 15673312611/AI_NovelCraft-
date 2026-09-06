const ADMIN_TOKEN_KEY = 'admin_token'

type RecordLike = Record<string, unknown>

function asRecord(value: unknown): RecordLike | null {
  if (!value || typeof value !== 'object' || Array.isArray(value)) {
    return null
  }
  return value as RecordLike
}

function normalizeToken(value: unknown): string | null {
  if (typeof value !== 'string') {
    return null
  }
  const token = value.trim()
  return token ? token : null
}

export function readAdminToken(): string | null {
  return normalizeToken(localStorage.getItem(ADMIN_TOKEN_KEY))
}

export function writeAdminToken(token: unknown): string | null {
  const normalized = normalizeToken(token)
  if (!normalized) {
    localStorage.removeItem(ADMIN_TOKEN_KEY)
    return null
  }
  localStorage.setItem(ADMIN_TOKEN_KEY, normalized)
  return normalized
}

export function clearAdminToken() {
  localStorage.removeItem(ADMIN_TOKEN_KEY)
}

export function extractAuthToken(payload: unknown): string | null {
  const direct = asRecord(payload)
  if (!direct) {
    return null
  }

  for (const candidate of [direct.token, direct.accessToken, direct.jwt, direct.jwtToken]) {
    const token = normalizeToken(candidate)
    if (token) {
      return token
    }
  }

  const nested = asRecord(direct.data)
  if (!nested) {
    return null
  }

  for (const candidate of [nested.token, nested.accessToken, nested.jwt, nested.jwtToken]) {
    const token = normalizeToken(candidate)
    if (token) {
      return token
    }
  }

  return null
}

export function unwrapPayload<T = RecordLike>(payload: unknown): T | RecordLike {
  const direct = asRecord(payload)
  if (!direct) {
    return {}
  }

  const nested = asRecord(direct.data)
  if (nested) {
    return nested as T
  }

  return direct as T
}

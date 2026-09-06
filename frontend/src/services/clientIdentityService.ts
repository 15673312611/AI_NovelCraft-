const BROWSER_ID_STORAGE_KEY = 'novel.browser_id'

type ClientIdentityProfile = {
  browserId: string
  fingerprintHash: string
  platform: string
  language: string
  timezone: string
  screen: string
  deviceMemory: string
  hardwareConcurrency: string
  touchPoints: string
}

let identityPromise: Promise<ClientIdentityProfile> | null = null

function getOrCreateBrowserId(): string {
  const existing = window.localStorage.getItem(BROWSER_ID_STORAGE_KEY)
  if (existing) {
    return existing
  }

  const browserId =
    typeof window.crypto?.randomUUID === 'function'
      ? window.crypto.randomUUID()
      : `browser-${Date.now()}-${Math.random().toString(36).slice(2, 12)}`

  window.localStorage.setItem(BROWSER_ID_STORAGE_KEY, browserId)
  return browserId
}

function collectFingerprintSource() {
  const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone || ''
  const screenValue =
    typeof window.screen !== 'undefined'
      ? `${window.screen.width}x${window.screen.height}x${window.screen.colorDepth || 0}`
      : ''

  return {
    userAgent: navigator.userAgent || '',
    platform: navigator.platform || '',
    vendor: navigator.vendor || '',
    language: navigator.language || '',
    timezone,
    screen: screenValue,
    hardwareConcurrency: String(navigator.hardwareConcurrency || ''),
    deviceMemory: String((navigator as Navigator & { deviceMemory?: number }).deviceMemory || ''),
    touchPoints: String(navigator.maxTouchPoints || ''),
  }
}

async function sha256Hex(input: string): Promise<string> {
  if (!window.crypto?.subtle) {
    return input
  }

  const encoded = new TextEncoder().encode(input)
  const digest = await window.crypto.subtle.digest('SHA-256', encoded)
  return Array.from(new Uint8Array(digest))
    .map((byte) => byte.toString(16).padStart(2, '0'))
    .join('')
}

async function buildClientIdentityProfile(): Promise<ClientIdentityProfile> {
  const browserId = getOrCreateBrowserId()
  const fingerprintSource = collectFingerprintSource()
  const fingerprintHash = await sha256Hex(JSON.stringify(fingerprintSource))

  return {
    browserId,
    fingerprintHash,
    platform: fingerprintSource.platform,
    language: fingerprintSource.language,
    timezone: fingerprintSource.timezone,
    screen: fingerprintSource.screen,
    deviceMemory: fingerprintSource.deviceMemory,
    hardwareConcurrency: fingerprintSource.hardwareConcurrency,
    touchPoints: fingerprintSource.touchPoints,
  }
}

export async function getClientIdentityHeaders(): Promise<Record<string, string>> {
  if (typeof window === 'undefined') {
    return {}
  }

  identityPromise ??= buildClientIdentityProfile()
  const profile = await identityPromise

  return {
    'X-Browser-Id': profile.browserId,
    'X-Fingerprint-Hash': profile.fingerprintHash,
    'X-Client-Platform': profile.platform,
    'X-Client-Language': profile.language,
    'X-Client-Timezone': profile.timezone,
    'X-Client-Screen': profile.screen,
    'X-Client-Device-Memory': profile.deviceMemory,
    'X-Client-Hardware-Concurrency': profile.hardwareConcurrency,
    'X-Client-Touch-Points': profile.touchPoints,
  }
}

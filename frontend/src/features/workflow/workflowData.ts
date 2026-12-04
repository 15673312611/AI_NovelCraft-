export function safeJsonParse<T>(raw?: string | null): T | null {
  if (!raw) return null;
  try {
    return JSON.parse(raw) as T;
  } catch {
    return null;
  }
}

export function extractData(res: any) {
  if (!res) return res;
  if (res.data && typeof res.data === 'object' && !Array.isArray(res)) return res.data;
  if (Array.isArray(res.data)) return res.data;
  return res;
}

export function clamp(n: number, min: number, max: number) {
  return Math.max(min, Math.min(max, n));
}

import api from './api'

export interface InspirationEntry {
  id: number
  version: number
  stage: 'CANDIDATE' | 'POOL' | 'MERGED' | 'DISCARDED'
  status: 'UNUSED' | 'ACTIVE' | 'USED' | 'ABANDONED'
  expectation: string
  possibilities: string[]
  suggestions?: string[]
  entities: string[]
  sources: { chapterNumber: number; sourceHash: string; evidence: string }[]
  starred: boolean
  locked: boolean
  authorEdited: boolean
  reviewRequired: boolean
  sourceRevision?: string
  cold: boolean
  deleted: boolean
  mergedInto?: number
  reason?: string
  resolution?: { chapterNumber: number; evidence: string; reason: string }
}

export interface InspirationPool {
  revision: number
  entries: InspirationEntry[]
  plans: { id: number; chapterNumber: number; action: string; detail: string }[]
  jobs: Record<string, { state: string; lastError?: string; attempt: number }>
  lastConsolidationError?: string
  lastConsolidatedThrough: number
}

export type InspirationEdit = Partial<Pick<InspirationEntry, 'expectation' | 'possibilities' | 'starred' | 'locked' | 'deleted' | 'cold' | 'status'>> & { confirmSource?: boolean }

const path = (novelId: number) => `/novels/${novelId}/inspirations`
export const inspirationService = {
  get: (novelId: number) => api.get<InspirationPool>(path(novelId)),
  update: (novelId: number, entry: InspirationEntry, edit: InspirationEdit) => api.patch<InspirationPool>(`${path(novelId)}/${entry.id}`, { version: entry.version, sourceRevision: entry.sourceRevision, ...edit }),
  // Both actions use the same saved model as the automatic writing workflow.
  read: (novelId: number, chapterNumber: number) => api.post<InspirationPool>(`${path(novelId)}/read`, { chapterNumber }),
  consolidate: (novelId: number) => api.post<InspirationPool>(`${path(novelId)}/consolidate`, {}),
}

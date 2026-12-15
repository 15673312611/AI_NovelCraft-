import api from '@/services/api'
import type {
  ArcDTO,
  BDJobSnapshot,
  BookSummary,
  CastDTO,
  ChapterCardPayload,
  ChapterDetail,
  ChapterListItem,
  DissectionImportPreview,
  ExportDissectionInput,
  ForkSessionDTO,
  JobEstimate,
  JobPlanInput,
  MarginaliaItem,
  OverviewDTO,
  ReportDTO,
  ReportKindDef,
  StructureDTO,
  TemplateDTO,
  ThreadDTO,
  UserNoteItem,
} from '../types'

const unwrap = <T>(res: any): T => (res?.data !== undefined ? res.data : res)

// ================================================================
// 通用鉴权 SSE 流式客户端（支持 GET 与 POST，避免 EventSource 无法带 Bearer 头）
// ================================================================
export async function streamBDSSE(
  url: string,
  options: {
    method?: 'GET' | 'POST'
    body?: any
    signal?: AbortSignal
    onEvent: (event: string, data: any) => void
  },
): Promise<void> {
  const token = localStorage.getItem('token')
  const headers: Record<string, string> = {}
  if (token) headers.Authorization = `Bearer ${token}`
  if (options.body !== undefined) headers['Content-Type'] = 'application/json'

  const resp = await fetch(`/api${url}`, {
    method: options.method ?? 'POST',
    headers,
    body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
    signal: options.signal,
  })
  if (!resp.ok) {
    let msg = `请求失败 (${resp.status})`
    try {
      const errJson = await resp.json()
      if (errJson?.message) msg = errJson.message
    } catch {
      // ignore
    }
    throw new Error(msg)
  }

  const reader = resp.body?.getReader()
  if (!reader) return
  const decoder = new TextDecoder()
  let buffer = ''
  let currentEvent = 'message'

  const flushBlock = (block: string) => {
    const lines = block.split('\n')
    let evt = currentEvent
    const dataParts: string[] = []
    for (const rawLine of lines) {
      const line = rawLine.trimEnd()
      if (line.startsWith('event:')) {
        evt = line.slice(6).trim()
      } else if (line.startsWith('data:')) {
        dataParts.push(line.slice(5).trim())
      }
    }
    if (dataParts.length === 0) return
    const rawData = dataParts.join('\n')
    if (rawData === '[DONE]') return
    try {
      options.onEvent(evt, JSON.parse(rawData))
    } catch {
      options.onEvent(evt, { content: rawData })
    }
    currentEvent = 'message'
  }

  try {
    while (true) {
      const { done, value } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })
      const blocks = buffer.split('\n\n')
      buffer = blocks.pop() || ''
      for (const blk of blocks) {
        if (blk.trim() && !blk.trim().startsWith(':')) {
          flushBlock(blk)
        }
      }
    }
    if (buffer.trim() && !buffer.trim().startsWith(':')) {
      flushBlock(buffer)
    }
  } finally {
    try {
      await reader.cancel()
    } catch {
      // ignore
    }
  }
}

// ================================================================
// 拆书 V2 全量 API
// ================================================================
export const bdApi = {
  // 导入与作品
  async previewImportFiles(files: File[], title?: string): Promise<DissectionImportPreview> {
    const form = new FormData()
    files.forEach(f => form.append('files', f))
    if (title) form.append('title', title)
    const res = await api.post('/book-dissection/import/preview', form, {
      headers: { 'Content-Type': 'multipart/form-data' },
    })
    return unwrap<DissectionImportPreview>(res)
  },

  async previewImportText(rawText: string, title?: string): Promise<DissectionImportPreview> {
    const res = await api.post('/book-dissection/import/preview', { rawText, title })
    return unwrap<DissectionImportPreview>(res)
  },

  async createBook(payload: {
    title: string
    author?: string
    genreTags?: string[]
    chapters: { chapterNo: number; title: string; content: string }[]
  }): Promise<BookSummary> {
    return unwrap<BookSummary>(await api.post('/book-dissection/books', payload))
  },

  async listBooks(): Promise<BookSummary[]> {
    return unwrap<BookSummary[]>(await api.get('/book-dissection/books'))
  },

  async getBook(bookId: number): Promise<BookSummary> {
    return unwrap<BookSummary>(await api.get(`/book-dissection/books/${bookId}`))
  },

  async patchBook(
    bookId: number,
    payload: { title?: string; author?: string; genreTags?: string[]; clearRawText?: boolean },
  ): Promise<BookSummary> {
    return unwrap<BookSummary>(await api.patch(`/book-dissection/books/${bookId}`, payload))
  },

  async deleteBook(bookId: number): Promise<void> {
    await api.delete(`/book-dissection/books/${bookId}`)
  },

  // 任务
  async estimateJob(bookId: number, input: JobPlanInput): Promise<JobEstimate> {
    return unwrap<JobEstimate>(await api.post(`/book-dissection/books/${bookId}/jobs/estimate`, input))
  },

  async createJob(bookId: number, input: JobPlanInput): Promise<BDJobSnapshot> {
    return unwrap<BDJobSnapshot>(await api.post(`/book-dissection/books/${bookId}/jobs`, input))
  },

  async getJob(jobId: number): Promise<BDJobSnapshot> {
    return unwrap<BDJobSnapshot>(await api.get(`/book-dissection/jobs/${jobId}`))
  },

  async pauseJob(jobId: number): Promise<void> {
    await api.post(`/book-dissection/jobs/${jobId}/pause`)
  },

  async resumeJob(jobId: number): Promise<void> {
    await api.post(`/book-dissection/jobs/${jobId}/resume`)
  },

  async cancelJob(jobId: number): Promise<void> {
    await api.post(`/book-dissection/jobs/${jobId}/cancel`)
  },

  async retryJob(jobId: number, itemId?: number): Promise<void> {
    await api.post(`/book-dissection/jobs/${jobId}/retry`, itemId ? { itemId } : {})
  },

  // 洞察、结构、人物、伏笔
  async getOverview(bookId: number): Promise<OverviewDTO> {
    return unwrap<OverviewDTO>(await api.get(`/book-dissection/books/${bookId}/overview`))
  },

  async getStructure(bookId: number): Promise<StructureDTO> {
    return unwrap<StructureDTO>(await api.get(`/book-dissection/books/${bookId}/structure`))
  },

  async updateArc(bookId: number, arcId: number, payload: { startNo: number; endNo: number; name?: string }): Promise<ArcDTO> {
    return unwrap<ArcDTO>(await api.patch(`/book-dissection/books/${bookId}/arcs/${arcId}`, payload))
  },

  async getCast(bookId: number): Promise<CastDTO> {
    return unwrap<CastDTO>(await api.get(`/book-dissection/books/${bookId}/cast`))
  },

  async getThreads(bookId: number): Promise<ThreadDTO[]> {
    return unwrap<ThreadDTO[]>(await api.get(`/book-dissection/books/${bookId}/threads`))
  },

  // 阅读台
  async listChapters(bookId: number): Promise<ChapterListItem[]> {
    return unwrap<ChapterListItem[]>(await api.get(`/book-dissection/books/${bookId}/chapters`))
  },

  async getChapterDetail(bookId: number, chapterNo: number): Promise<ChapterDetail> {
    return unwrap<ChapterDetail>(await api.get(`/book-dissection/books/${bookId}/chapters/${chapterNo}`))
  },

  async updateChapterCard(bookId: number, chapterNo: number, card: ChapterCardPayload): Promise<ChapterCardPayload> {
    return unwrap<ChapterCardPayload>(await api.patch(`/book-dissection/books/${bookId}/chapters/${chapterNo}/card`, card))
  },

  async saveChapterNotes(bookId: number, chapterNo: number, marginalia?: MarginaliaItem[], userNotes?: UserNoteItem[]): Promise<void> {
    await api.post(`/book-dissection/books/${bookId}/chapters/${chapterNo}/notes`, { marginalia, userNotes })
  },

  // 专题报告
  async listReports(bookId: number): Promise<{ kinds: ReportKindDef[]; reports: ReportDTO[] }> {
    return unwrap<{ kinds: ReportKindDef[]; reports: ReportDTO[] }>(await api.get(`/book-dissection/books/${bookId}/reports`))
  },

  async patchReport(bookId: number, reportId: number, contentMd: string, summaryPoints?: string[]): Promise<ReportDTO> {
    return unwrap<ReportDTO>(await api.patch(`/book-dissection/books/${bookId}/reports/${reportId}`, { contentMd, summaryPoints }))
  },

  async deleteReport(bookId: number, reportId: number): Promise<void> {
    await api.delete(`/book-dissection/books/${bookId}/reports/${reportId}`)
  },

  // 模板与闭环
  async listTemplates(params?: { bookId?: number; type?: string; status?: string; q?: string }): Promise<TemplateDTO[]> {
    return unwrap<TemplateDTO[]>(await api.get('/book-dissection/templates', { params }))
  },

  async extractTemplate(
    bookId: number,
    payload: {
      type: string
      name?: string
      stageTags?: string[]
      sourceData?: Record<string, any>
      startNo?: number
      endNo?: number
      modelId?: string
    },
  ): Promise<TemplateDTO> {
    return unwrap<TemplateDTO>(await api.post(`/book-dissection/books/${bookId}/templates/extract`, payload))
  },

  async patchTemplate(
    tplId: number,
    payload: { name?: string; genreTags?: string[]; stageTags?: string[]; deorig?: Record<string, any>; status?: 'DRAFT' | 'CONFIRMED' },
  ): Promise<TemplateDTO> {
    return unwrap<TemplateDTO>(await api.patch(`/book-dissection/templates/${tplId}`, payload))
  },

  async deleteTemplate(tplId: number): Promise<void> {
    await api.delete(`/book-dissection/templates/${tplId}`)
  },

  async reDeorigTemplate(tplId: number, modelId?: string): Promise<TemplateDTO> {
    return unwrap<TemplateDTO>(await api.post(`/book-dissection/templates/${tplId}/deorig`, { modelId }))
  },

  async attachTemplatesToNovel(novelId: number, templateIds: number[]): Promise<{ attached: number }> {
    return unwrap<{ attached: number }>(await api.post('/book-dissection/templates/attach-novel', { novelId, templateIds }))
  },

  // 改写开书会话
  async listForkSessions(bookId: number): Promise<ForkSessionDTO[]> {
    return unwrap<ForkSessionDTO[]>(await api.get(`/book-dissection/books/${bookId}/fork-sessions`))
  },

  async saveForkSession(bookId: number, payload: Partial<ForkSessionDTO>): Promise<ForkSessionDTO> {
    return unwrap<ForkSessionDTO>(await api.post(`/book-dissection/books/${bookId}/fork-sessions`, payload))
  },

  async deleteForkSession(bookId: number, sessionId: number): Promise<void> {
    await api.delete(`/book-dissection/books/${bookId}/fork-sessions/${sessionId}`)
  },

  // 导出 Word (.docx) 或 Markdown (.md)
  async exportBook(bookId: number, payload: ExportDissectionInput, fallbackName: string): Promise<void> {
    const token = localStorage.getItem('token')
    const resp = await fetch(`/api/book-dissection/books/${bookId}/export`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
      },
      body: JSON.stringify(payload),
    })
    if (!resp.ok) {
      let msg = `导出失败 (${resp.status})`
      try {
        const j = await resp.json()
        if (j?.message) msg = j.message
      } catch {
        // ignore
      }
      throw new Error(msg)
    }
    const blob = await resp.blob()
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `${fallbackName}-拆书笔记.${payload.format}`
    a.click()
    URL.revokeObjectURL(url)
  },

  // 旧本地数据云端迁移
  async migrateLocal(payload: any): Promise<{ books: number; reports: number; templates: number }> {
    return unwrap(await api.post('/book-dissection/migrate-local', payload))
  },
}

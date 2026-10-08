import api from './api'
import { extractSseEvents } from '@/utils/sse'

export interface AgentRunEvent {
  id: number
  eventType: string
  stepKey?: string
  title: string
  content?: string
  status?: string
  payload?: Record<string, any>
  createdAt: string
}

export interface AgentRunArtifact {
  id: number
  artifactType: string
  title: string
  summary?: string
  content?: string
  folderId?: number | null
  documentId?: number | null
  metadata?: Record<string, any>
  createdAt: string
  updatedAt: string
}

export interface AgentRun {
  id: number
  novelId: number
  chapterId?: number | null
  documentId?: number | null
  mode: string
  status: string
  title: string
  userRequest?: string
  selectedSkillIds: number[]
  selectedModel?: string
  contextSummary?: string
  plan: Record<string, any>
  resultSummary?: string
  currentStepKey?: string
  currentStepLabel?: string
  currentPhase?: string
  startedAt?: string | null
  completedAt?: string | null
  lastHeartbeatAt?: string | null
  createdAt: string
  updatedAt: string
  events?: AgentRunEvent[]
  artifacts?: AgentRunArtifact[]
}

export interface AgentRunCreatePayload {
  novelId: number
  chapterId?: number | null
  documentId?: number | null
  title?: string
  userRequest: string
  selectedSkillIds?: number[]
  linkedDocumentIds?: number[]
  selectedModel?: string
}

export interface AgentRunExecutionPayload {
  phase?: string
  stepKey?: string
  stepLabel?: string
  status?: string
  summary?: string
  events?: Array<Record<string, any>>
  artifacts?: Array<Record<string, any>>
}

export interface AgentRunStreamHandlers {
  onRun?: (run: AgentRun) => void
  onDone?: (run: AgentRun) => void
  onKeepalive?: () => void
  onError?: (error: Error) => void
}

const unwrap = <T>(response: any): T => {
  if (response?.success === false) {
    throw new Error(response.message || '请求失败')
  }
  if (response?.code && Number(response.code) !== 200) {
    throw new Error(response.message || '请求失败')
  }
  return (response?.data ?? response) as T
}

export const agentRunService = {
  list: async (novelId: number, limit?: number): Promise<AgentRun[]> => {
    const response = await api.get('/agent-runs', { params: { novelId, limit } })
    return unwrap<AgentRun[]>(response)
  },

  get: async (id: number): Promise<AgentRun> => {
    const response = await api.get(`/agent-runs/${id}`)
    return unwrap<AgentRun>(response)
  },

  create: async (payload: AgentRunCreatePayload): Promise<AgentRun> => {
    const response = await api.post('/agent-runs', payload)
    return unwrap<AgentRun>(response)
  },

  start: async (id: number): Promise<AgentRun> => {
    const response = await api.post(`/agent-runs/${id}/start`)
    return unwrap<AgentRun>(response)
  },

  patchExecution: async (id: number, payload: AgentRunExecutionPayload): Promise<AgentRun> => {
    const response = await api.post(`/agent-runs/${id}/execution`, payload)
    return unwrap<AgentRun>(response)
  },

  cancel: async (id: number): Promise<AgentRun> => {
    const response = await api.post(`/agent-runs/${id}/cancel`)
    return unwrap<AgentRun>(response)
  },

  streamEvents: async (
    id: number,
    handlers: AgentRunStreamHandlers,
    signal?: AbortSignal
  ): Promise<void> => {
    const token = localStorage.getItem('token')
    const response = await fetch(`/api/agent-runs/${id}/events`, {
      method: 'GET',
      headers: {
        Accept: 'text/event-stream',
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
      },
      signal,
    })

    if (!response.ok || !response.body) {
      throw new Error(`Agent 事件流连接失败 (${response.status})`)
    }

    const reader = response.body.getReader()
    const decoder = new TextDecoder()
    let buffer = ''

    const parseRun = (data: string): AgentRun => JSON.parse(data) as AgentRun

    try {
      while (true) {
        const { done, value } = await reader.read()
        if (done) break

        buffer += decoder.decode(value, { stream: true })
        const parsed = extractSseEvents(buffer)
        buffer = parsed.remaining

        for (const event of parsed.events) {
          if (event.event === 'run') {
            handlers.onRun?.(parseRun(event.data))
          } else if (event.event === 'done') {
            handlers.onDone?.(parseRun(event.data))
          } else if (event.event === 'keepalive') {
            handlers.onKeepalive?.()
          } else if (event.event === 'error') {
            let message = 'Agent 事件流中断'
            try {
              message = JSON.parse(event.data)?.message || message
            } catch {
              message = event.data || message
            }
            throw new Error(message)
          }
        }
      }

      if (buffer.trim()) {
        const parsed = extractSseEvents(`${buffer}\n\n`)
        for (const event of parsed.events) {
          if (event.event === 'run') {
            handlers.onRun?.(parseRun(event.data))
          } else if (event.event === 'done') {
            handlers.onDone?.(parseRun(event.data))
          } else if (event.event === 'error') {
            let message = 'Agent 事件流中断'
            try {
              message = JSON.parse(event.data)?.message || message
            } catch {
              message = event.data || message
            }
            throw new Error(message)
          }
        }
      }
    } catch (error: any) {
      if (error?.name !== 'AbortError') {
        handlers.onError?.(error instanceof Error ? error : new Error(String(error)))
        throw error
      }
    } finally {
      // 关闭底层连接，避免连接泄漏（对已完成的流是 no-op）
      try {
        await reader.cancel()
      } catch {
        // ignore closed reader
      }
    }
  },
}

export default agentRunService

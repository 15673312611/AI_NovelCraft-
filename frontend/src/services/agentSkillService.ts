import api from './api'

export interface AgentSkill {
  id: number
  name: string
  slug: string
  description?: string
  category: string
  scope: 'system' | 'admin' | 'user'
  ownerUserId?: number | null
  promptTemplateId?: number | null
  promptTemplateName?: string | null
  enabled: boolean
  manualOnly: boolean
  system: boolean
  usageCount: number
  triggerKeywords: string[]
  toolPreferences: string[]
  config: Record<string, any>
  createdAt: string
  updatedAt: string
}

export interface AgentSkillUpsertPayload {
  name: string
  slug?: string
  description?: string
  category?: string
  promptTemplateId?: number | null
  enabled?: boolean
  manualOnly?: boolean
  triggerKeywords?: string[]
  toolPreferences?: string[]
  config?: Record<string, any>
}

export interface AgentSkillDraftPayload {
  idea: string
  preferredCategory?: string
  targetOutcome?: string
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

export const agentSkillService = {
  list: async (enabledOnly?: boolean): Promise<AgentSkill[]> => {
    const response = await api.get('/agent-skills', { params: { enabledOnly } })
    return unwrap<AgentSkill[]>(response)
  },

  get: async (id: number): Promise<AgentSkill> => {
    const response = await api.get(`/agent-skills/${id}`)
    return unwrap<AgentSkill>(response)
  },

  create: async (payload: AgentSkillUpsertPayload): Promise<AgentSkill> => {
    const response = await api.post('/agent-skills', payload)
    return unwrap<AgentSkill>(response)
  },

  update: async (id: number, payload: AgentSkillUpsertPayload): Promise<AgentSkill> => {
    const response = await api.put(`/agent-skills/${id}`, payload)
    return unwrap<AgentSkill>(response)
  },

  remove: async (id: number): Promise<void> => {
    const response = await api.delete(`/agent-skills/${id}`)
    unwrap(response)
  },

  generateDraft: async (payload: AgentSkillDraftPayload): Promise<AgentSkill> => {
    const response = await api.post('/agent-skills/draft', payload)
    return unwrap<AgentSkill>(response)
  },
}

export default agentSkillService


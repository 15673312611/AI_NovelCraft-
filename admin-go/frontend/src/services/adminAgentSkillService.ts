import request from './request'
import type { AgentSkillAdmin } from '@/types'

export interface AgentSkillQueryParams {
  keyword?: string
  scope?: string
  category?: string
  status?: string
  page?: number
  size?: number
}

export const adminAgentSkillService = {
  getSkills: (params?: AgentSkillQueryParams) => {
    return request.get<{ records?: AgentSkillAdmin[]; content?: AgentSkillAdmin[]; data?: AgentSkillAdmin[]; total?: number }>('/agent-skills', { params })
  },

  getSkillById: (id: number) => {
    return request.get<AgentSkillAdmin>(`/agent-skills/${id}`)
  },

  createSkill: (data: Partial<AgentSkillAdmin>) => {
    return request.post('/agent-skills', data)
  },

  updateSkill: (id: number, data: Partial<AgentSkillAdmin>) => {
    return request.put(`/agent-skills/${id}`, data)
  },

  deleteSkill: (id: number) => {
    return request.delete(`/agent-skills/${id}`)
  },
}

import request from './request'
import type { Template } from '@/types'

export interface TemplateQueryParams {
  category?: string
  type?: string
  keyword?: string
  active?: string
  scope?: string
  page?: number
  size?: number
}

export const adminTemplateService = {
  getTemplates: (params?: TemplateQueryParams) => {
    return request.get<{ records?: Template[]; content?: Template[]; data?: Template[]; total?: number }>('/templates', { params })
  },

  getTemplateById: (id: number) => {
    return request.get<Template>(`/templates/${id}`)
  },

  createTemplate: (data: Partial<Template>) => {
    return request.post('/templates', data)
  },

  updateTemplate: (id: number, data: Partial<Template>) => {
    return request.put(`/templates/${id}`, data)
  },

  deleteTemplate: (id: number) => {
    return request.delete(`/templates/${id}`)
  },

  setDefaultTemplate: (id: number) => {
    return request.post(`/templates/${id}/set-default`)
  },

  updateTemplateSortOrder: (id: number, sortOrder: number) => {
    return request.put(`/templates/${id}/sort-order`, { sortOrder })
  },

  batchUpdateSortOrder: (templateIds: number[]) => {
    return request.post('/templates/sort-order', { templateIds })
  },
}

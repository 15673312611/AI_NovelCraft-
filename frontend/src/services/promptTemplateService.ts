import api from './api'

export interface PromptTemplate {
  id: number
  name: string
  // 列表接口不返回提示词正文；仅在读取本人自定义模板详情时存在。
  content?: string
  type: string
  category: string
  description: string
  promptKey?: string
  variables?: string
  isActive: boolean
  isDefault?: boolean
  usageCount: number
  createdTime: string
  updatedTime: string
  isFavorited?: boolean
}

export interface CustomPromptPayload {
  name: string
  content: string
  category: string
  description?: string
}

const unwrapTemplates = (response: any): PromptTemplate[] => {
  if (Array.isArray(response)) return response
  if (Array.isArray(response?.data)) return response.data
  return []
}

const unwrapTemplate = (response: any): PromptTemplate => {
  if (response?.data && typeof response.data === 'object') {
    return response.data
  }
  return response
}

/**
 * 获取公开的模板列表（用于写作/任务配置下拉框选用系统官方模板）
 */
export const getWritingStyleTemplates = async (category?: string): Promise<PromptTemplate[]> => {
  const response = await api.get('/prompt-templates/public', {
    params: {
      category,
    },
  })
  return unwrapTemplates(response)
}

export const getPromptTemplateByKey = async (promptKey: string): Promise<PromptTemplate | null> => {
  const response = await api.get('/prompt-templates/public', {
    params: {
      promptKey,
    },
  })
  const templates = unwrapTemplates(response)
  return templates.find(template => template.promptKey === promptKey) ?? null
}

/**
 * 获取用户个人自定义提示词列表
 */
export const getUserCustomTemplates = async (category?: string): Promise<PromptTemplate[]> => {
  const response = await api.get('/prompt-templates/custom', {
    params: category ? { category } : undefined,
  })
  return unwrapTemplates(response)
}

/**
 * 获取本人自定义提示词详情（含正文内容）
 */
export const getPromptTemplateDetail = async (id: number): Promise<PromptTemplate> => {
  const response = await api.get(`/prompt-templates/${id}`)
  return unwrapTemplate(response)
}

/**
 * 创建个人提示词
 */
export const createCustomPromptTemplate = async (payload: CustomPromptPayload): Promise<PromptTemplate> => {
  const response = await api.post('/prompt-templates', payload)
  return unwrapTemplate(response)
}

/**
 * 更新个人提示词
 */
export const updateCustomPromptTemplate = async (id: number, payload: CustomPromptPayload): Promise<void> => {
  await api.put(`/prompt-templates/${id}`, payload)
}

/**
 * 删除个人提示词
 */
export const deleteCustomPromptTemplate = async (id: number): Promise<void> => {
  await api.delete(`/prompt-templates/${id}`)
}

/**
 * 获取用户收藏的模板
 */
export const getUserFavoriteTemplates = async (category?: string): Promise<PromptTemplate[]> => {
  const response = await api.get('/prompt-templates/favorites', {
    params: {
      category,
    },
  })
  return unwrapTemplates(response)
}

/**
 * 收藏模板
 */
export const favoriteTemplate = async (id: number): Promise<void> => {
  await api.post(`/prompt-templates/${id}/favorite`)
}

/**
 * 取消收藏模板
 */
export const unfavoriteTemplate = async (id: number): Promise<void> => {
  await api.delete(`/prompt-templates/${id}/favorite`)
}

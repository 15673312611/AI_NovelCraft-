import api from './api'

export interface PromptTemplate {
  id: number
  name: string
  // 列表接口不返回提示词正文；仅在读取本人自定义模板详情时可能存在。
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

/**
 * 获取公开的写作风格模板（章节生成模板）
 */
export const getWritingStyleTemplates = async (category?: string): Promise<PromptTemplate[]> => {
  const response = await api.get('/prompt-templates/public', {
    params: {
      category,
    },
  })
  return response.data
}

const unwrapTemplates = (response: any): PromptTemplate[] => {
  if (Array.isArray(response)) return response
  if (Array.isArray(response?.data)) return response.data
  return []
}

export const getPromptTemplateByKey = async (promptKey: string): Promise<PromptTemplate | null> => {
  const response = await api.get('/prompt-templates/public')
  const templates = unwrapTemplates(response)
  return templates.find(template => template.promptKey === promptKey) ?? null
}

/**
 * 获取用户自定义模板
 */
export const getUserCustomTemplates = async (category?: string): Promise<PromptTemplate[]> => {
  const response = await api.get('/prompt-templates/custom', {
    params: {
      category,
    },
  })
  return response.data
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
  return response.data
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


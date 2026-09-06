export interface User {
  id: number
  username: string
  email: string
  role: string
  status: string
  createdAt: string
}

export interface Novel {
  id: number
  title: string
  author: string
  genre: string
  status: string
  chapterCount: number
  wordCount: number
  createdAt: string
}

export interface AITask {
  id: number
  name: string
  type: string
  status: string
  progress: number
  cost: number
  createdAt: string
  completedAt?: string
}

export interface Template {
  id: number
  name: string
  category: string
  type: string
  userId?: number
  content: string
  description?: string
  remark?: string
  promptKey?: string
  variables?: string
  usageCount: number
  isActive: boolean
  isDefault?: boolean
  sortOrder?: number
  favoriteCount?: number
  createdAt: string
  updatedAt?: string
}

export interface DashboardStats {
  totalUsers: number
  totalNovels: number
  totalAITasks: number
  totalCost: number
}

export interface AgentSkillAdmin {
  id: number
  name: string
  slug: string
  description?: string
  category: string
  scope: string
  ownerUserId?: number | null
  promptTemplateId?: number | null
  configJson?: string
  triggerKeywords?: string
  toolPreferences?: string
  isEnabled: boolean
  isManualOnly: boolean
  isSystem: boolean
  usageCount: number
  createdAt: string
  updatedAt?: string
}

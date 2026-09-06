import request from './request'

export interface AdminSystemConfig {
  qimaoEnabled: boolean
  qimaoInterval: number
  qimaoMaxRetry: number
  maxUploadSize: number
  sessionTimeout: number
}

export interface SystemTableHealth {
  table_name: string
  table_rows: number
  data_length_mb: number
  index_length_mb: number
  engine: string
}

export interface SystemHealthData {
  status: string
  dbSizeMb?: number
  counts?: {
    users: number
    novels: number
    chapters: number
    ai_tasks: number
  }
  tables?: SystemTableHealth[]
}

export const adminSystemService = {
  getConfig: () => {
    return request.get<AdminSystemConfig>('/system/config')
  },

  saveConfig: (data: Partial<AdminSystemConfig>) => {
    return request.post('/system/config', data)
  },

  getSystemHealth: () => {
    return request.get<SystemHealthData>('/system/health')
  },
}

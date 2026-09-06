import request from './request'

export const adminAITaskService = {
  getAITasks: (params?: { status?: string; type?: string; keyword?: string; novelId?: string | number; userId?: string | number; page?: number; size?: number }) => {
    return request.get('/ai-tasks', { params })
  },

  getAITaskById: (id: number) => {
    return request.get(`/ai-tasks/${id}`)
  },

  retryTask: (id: number) => {
    return request.post(`/ai-tasks/${id}/retry`)
  },

  deleteTask: (id: number) => {
    return request.delete(`/ai-tasks/${id}`)
  },

  batchRetryTasks: (data?: { taskIds?: number[]; retryAllFailed?: boolean } | number[]) => {
    const payload = Array.isArray(data) ? { taskIds: data } : data || {}
    return request.post<{ retriedCount?: number }>('/ai-tasks/batch-retry', payload)
  },

  batchDeleteTasks: (taskIds: number[]) => {
    return request.post<{ deletedCount?: number }>('/ai-tasks/batch-delete', { taskIds })
  },

  getTaskStats: () => {
    return request.get('/ai-tasks/stats')
  },
}

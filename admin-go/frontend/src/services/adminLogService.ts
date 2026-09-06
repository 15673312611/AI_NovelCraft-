import request from './request'

export const adminLogService = {
  getLogs: (params?: {
    username?: string
    ip?: string
    module?: string
    action?: string
    startDate?: string
    endDate?: string
    page?: number
    size?: number
  }) => {
    return request.get('/logs', { params })
  },

  getLogStats: () => {
    return request.get('/logs/stats')
  },

  getEmailVerificationLogs: (params?: {
    email?: string
    ip?: string
    type?: string
    success?: string
    startDate?: string
    endDate?: string
    page?: number
    size?: number
  }) => {
    return request.get('/email-verification-logs', { params })
  },
}

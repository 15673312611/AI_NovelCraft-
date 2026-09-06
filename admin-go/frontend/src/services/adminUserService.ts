import request from './request'

export const adminUserService = {
  getUsers: (params?: { keyword?: string; status?: string; role?: string; page?: number; size?: number }) => {
    return request.get('/users', { params })
  },

  getSummary: () => {
    return request.get('/users/summary')
  },

  getDeviceClusters: (params?: {
    groupBy?: 'browser_id' | 'fingerprint_hash' | 'ip_address'
    minUsers?: number
    days?: number
    keyword?: string
    page?: number
    size?: number
  }) => {
    return request.get('/users/device-clusters', { params })
  },

  getUserById: (id: number) => {
    return request.get(`/users/${id}`)
  },

  createUser: (data: any) => {
    return request.post('/users', data)
  },

  updateUser: (id: number, data: any) => {
    return request.put(`/users/${id}`, data)
  },

  deleteUser: (id: number) => {
    return request.delete(`/users/${id}`)
  },

  updatePassword: (id: number, password: string) => {
    return request.put(`/users/${id}/password`, { password })
  },

  updateStatus: (id: number, status: string) => {
    return request.put(`/users/${id}/status`, { status })
  },

  batchUpdateStatus: (userIds: number[], status: string) => {
    return request.post('/users/batch-status', { userIds, status })
  },

  batchGiftCredits: (userIds: number[], amount: number, description?: string) => {
    return request.post('/users/batch-gift', { userIds, amount, description })
  },

  batchDeleteUsers: (userIds: number[]) => {
    return request.post('/users/batch-delete', { userIds })
  },

  getUserDetail: (id: number) => {
    return request.get(`/users/${id}/detail`)
  },

  getUserStats: (id: number) => {
    return request.get(`/users/${id}/stats`)
  },
}

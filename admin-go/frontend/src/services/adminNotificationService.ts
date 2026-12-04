import request from './request'

export interface NotificationTargetUserOption {
  value: number
  label: string
}

export interface AdminNotificationListItem {
  id: number
  title: string
  summary: string
  category: string
  priority: number
  popupType?: 'NONE' | 'ONCE' | 'DAILY'
  receiverType: 'ALL' | 'USER'
  status: 'DRAFT' | 'PUBLISHED' | 'REVOKED'
  actionText?: string
  actionUrl?: string
  publishTime?: string
  expireTime?: string
  publishedAt?: string
  createdAt: string
  updatedAt: string
  targetUserCount: number
  createdByName?: string
  publishedByName?: string
}

export interface AdminNotificationDetail extends AdminNotificationListItem {
  content: string
  contentFormat: string
  targetUserIds: number[]
  targetUsers: NotificationTargetUserOption[]
}

export interface AdminNotificationPayload {
  title: string
  summary?: string
  content: string
  category: string
  priority: number
  popupType?: 'NONE' | 'ONCE' | 'DAILY'
  receiverType: 'ALL' | 'USER'
  actionText?: string
  actionUrl?: string
  publishTime?: string
  expireTime?: string
  targetUserIds?: number[]
}

interface PageResponse<T> {
  content?: T[]
  records?: T[]
  total?: number
  totalElements?: number
  current?: number
  currentPage?: number
  number?: number
  size?: number
}

interface UserListRow {
  id: number
  username: string
  nickname?: string
}

export const adminNotificationService = {
  list(params: { page: number; size: number; keyword?: string; status?: string }) {
    return request.get<PageResponse<AdminNotificationListItem>>('/notifications', { params })
  },

  get(id: number) {
    return request.get<AdminNotificationDetail>(`/notifications/${id}`)
  },

  create(payload: AdminNotificationPayload) {
    return request.post<{ id: number; message: string }>('/notifications', payload)
  },

  update(id: number, payload: AdminNotificationPayload) {
    return request.put<{ message: string }>(`/notifications/${id}`, payload)
  },

  publish(id: number) {
    return request.post<{ message: string }>(`/notifications/${id}/publish`)
  },

  revoke(id: number) {
    return request.post<{ message: string }>(`/notifications/${id}/revoke`)
  },

  async searchUsers(keyword: string) {
    const res = await request.get<PageResponse<UserListRow>>('/users', {
      params: {
        page: 1,
        size: 20,
        keyword,
      },
      skipErrorToast: true,
    })

    const rows = res.content || res.records || []
    return rows.map((row) => ({
      value: row.id,
      label: row.nickname || row.username || `用户 ${row.id}`,
    }))
  },
}

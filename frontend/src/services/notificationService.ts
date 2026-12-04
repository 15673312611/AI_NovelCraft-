import api from './api'

export interface AppNotificationListItem {
  id: number
  title: string
  summary: string
  category: string
  priority: number
  popupType?: 'NONE' | 'ONCE' | 'DAILY'
  receiverType: 'ALL' | 'USER'
  publishTime?: string
  expireTime?: string
  publishedAt?: string
  updatedAt?: string
  readAt?: string
  isRead: boolean
  isActive: boolean
}

export interface AppNotificationDetail extends AppNotificationListItem {
  content: string
  contentFormat: string
  actionText?: string
  actionUrl?: string
}

interface ResultResponse<T> {
  code: number
  message: string
  data: T
}

interface NotificationPageResponse {
  content: AppNotificationListItem[]
  totalElements: number
  totalPages: number
  currentPage: number
  size: number
}

class NotificationService {
  async getUnreadCount(): Promise<number> {
    const res = (await api.get('/notifications/unread-count')) as ResultResponse<{ count: number }>
    return Number(res?.data?.count || 0)
  }

  async getNotifications(box: 'all' | 'unread', page = 0, size = 20): Promise<NotificationPageResponse> {
    const res = (await api.get('/notifications', {
      params: { box, page, size },
    })) as ResultResponse<NotificationPageResponse>
    return res.data
  }

  async getNotificationDetail(id: number): Promise<AppNotificationDetail> {
    const res = (await api.get(`/notifications/${id}`)) as ResultResponse<AppNotificationDetail>
    return res.data
  }

  async markAsRead(id: number): Promise<void> {
    await api.post(`/notifications/${id}/read`)
  }

  async markAllAsRead(): Promise<number> {
    const res = (await api.post('/notifications/read-all')) as ResultResponse<{ readCount: number }>
    return Number(res?.data?.readCount || 0)
  }
}

export const notificationService = new NotificationService()

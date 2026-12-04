import request from './request'

export interface ErrorLog {
  id: number; traceId: string; module: string; operation: string; status: string
  userId: number; username: string; novelId: number; novelTitle: string; chapterNumber: number
  model: string; sourceHash: string; attempt: number; errorCode: string; message: string
  details?: string; createdAt: string; resolvedAt?: string
}
export interface ErrorFilters {
  keyword?: string; module?: string; status?: string; novelId?: number; userId?: number
  chapterNumber?: number; startDate?: string; endDate?: string
}
export interface ErrorStats { total: number; failed: number; recovered: number; retrying: number; warning: number }
export const adminErrorLogService = {
  list: (params: ErrorFilters & { page: number; size: number }) =>
    request.get<{ records: ErrorLog[]; total: number }>('/error-logs', { params }),
  stats: (params: ErrorFilters) => request.get<ErrorStats>('/error-logs/stats', { params }),
  detail: (id: number) => request.get<ErrorLog>('/error-logs/' + id),
}

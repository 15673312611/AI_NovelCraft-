import api from './api'

interface ResultEnvelope<T> {
  code?: number | string
  message?: string
  data?: T
  success?: boolean
}

export interface InviteRules {
  enabled: boolean
  mode: 'REGISTER_ONLY' | 'RECHARGE_ONLY' | 'BOTH'
  registerInviterCredits: number
  registerInviteeCredits: number
  rebatePercent: number
  inviteeBonusPercent: number
  rechargeMinAmount: number
  rebateMaxPerOrder: number
  dailyRewardCap: number
  maxRewardedInvitees: number
  rewardAsset: 'CREDITS'
  cashbackEnabled: false
}

export interface InviteInfo {
  inviteCode: string
  inviteCount: number
  totalEarned: number
  registerEarned: number
  rechargeEarned: number
  todayEarned: number
  rules: InviteRules
}

export interface InviteRecord {
  inviteeId: number
  inviteeName: string
  registerReward: number
  rebateTotal: number
  status: 'ACTIVE' | 'BLOCKED'
  createdAt: string
}

export interface InviteRecordPage {
  content: InviteRecord[]
  totalElements: number
  totalPages: number
  currentPage: number
  size: number
}

const unwrapResult = <T>(response: ResultEnvelope<T> | T): T => {
  if (response && typeof response === 'object') {
    const payload = response as ResultEnvelope<T>

    if (typeof payload.success === 'boolean') {
      if (!payload.success) {
        throw new Error(payload.message || '请求失败')
      }
      return payload.data as T
    }

    if (payload.code !== undefined) {
      const code = Number(payload.code)
      if (!Number.isNaN(code) && code !== 200) {
        throw new Error(payload.message || '请求失败')
      }
      return payload.data as T
    }
  }

  return response as T
}

export const inviteService = {
  getInviteInfo: async (): Promise<InviteInfo> => {
    return unwrapResult<InviteInfo>(await api.get('/invites/info'))
  },

  getInviteRecords: async (page: number = 0, size: number = 20): Promise<InviteRecordPage> => {
    return unwrapResult<InviteRecordPage>(await api.get('/invites/records', { params: { page, size } }))
  },
}

export default inviteService

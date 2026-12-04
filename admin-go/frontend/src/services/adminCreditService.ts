import request from './request'

export interface UserCredit {
  id: number
  userId: number
  balance: number
  totalRecharged: number
  totalConsumed: number
  totalGifted: number
  frozenAmount: number
  dailyFreeBalance?: number
  dailyFreeLastReset?: string | null
  username?: string
  email?: string
  nickname?: string
  role?: string
  status?: string
  userCreatedAt?: string
  lastLoginAt?: string
  lastLoginIp?: string
  registerIp?: string
  browserId?: string
  fingerprintHash?: string
  createdAt: string
  updatedAt: string
}

export interface CreditTransaction {
  id: number
  userId: number
  type: 'RECHARGE' | 'CONSUME' | 'GIFT' | 'REDEEM_CODE' | 'REFUND' | 'ADMIN_ADJUST' | 'INVITE_REWARD'
  amount: number
  balanceBefore: number
  balanceAfter: number
  aiTaskId?: number
  modelId?: string
  inputTokens?: number
  outputTokens?: number
  creditSource?: string
  description?: string
  operatorId?: number
  username?: string
  operatorName?: string
  createdAt: string
}

export interface CreditStatistics {
  totalBalance: number
  totalConsumed: number
  totalRecharged: number
  todayConsumed: number
  todayRecharged: number
  monthConsumed: number
  monthRecharged: number
}

export interface ModelUsageStats {
  modelId: string
  callCount: number
  totalInputTokens: number
  totalOutputTokens: number
  inputTokens?: number
  outputTokens?: number
  totalCost: number
}

export interface CreditPackage {
  id: number
  name: string
  price: number
  credits: number
  description?: string
  isActive: boolean
  sortOrder: number
}

export interface CreditRedeemCode {
  id: number
  code: string
  name: string
  credits: number
  description?: string
  status: 'ACTIVE' | 'DISABLED' | 'USED' | 'EXPIRED'
  expiresAt?: string | null
  usedBy?: number | null
  usedAt?: string | null
  usedCount: number
  maxTotalUses?: number | null
  maxUsesPerUser: number
  createdBy?: number | null
  createdAt: string
  updatedAt: string
  usedByUsername?: string
}

export interface CreditRedeemCodePayload {
  name: string
  code?: string
  codePrefix?: string
  generateCount?: number
  credits: number
  description?: string
  status?: 'ACTIVE' | 'DISABLED' | 'EXPIRED'
  expiresAt?: string | null
  maxTotalUses?: number | null
  maxUsesPerUser?: number
}

export interface CreditRedeemCodeCreateResult {
  success: boolean
  message: string
  createdCount: number
  codes: CreditRedeemCode[]
}

export type YiPayType = 'alipay' | 'wxpay' | 'qqpay' | 'cashier'

export interface YiPayConfig {
  enabled: boolean
  gatewayUrl: string
  pid: string
  key: string
  notifyUrl: string
  returnUrl: string
  orderExpireMinutes: number
  supportedTypes: YiPayType[]
}

export type YiPayConfigPayload = Partial<YiPayConfig> & Record<string, unknown>

export interface YiPayVerifyResult {
  success: boolean
  message: string
  code?: number
  pid?: string
  active?: number | string
  money?: string
  queryApi?: string
}

export const adminCreditService = {
  getUserCredits: (params?: { page?: number; size?: number; keyword?: string }) => {
    return request.get<{ content: UserCredit[]; totalElements: number; totalPages: number }>('/credits/users', { params })
  },

  getUserCredit: (userId: number) => {
    return request.get<UserCredit>(`/credits/users/${userId}`)
  },

  recharge: (userId: number, data: { amount: number; description?: string; operatorId?: number }) => {
    return request.post(`/credits/users/${userId}/recharge`, data)
  },

  gift: (userId: number, data: { amount: number; description?: string; operatorId?: number }) => {
    return request.post(`/credits/users/${userId}/gift`, data)
  },

  adjustBalance: (userId: number, data: { amount: number; description?: string; operatorId?: number }) => {
    return request.post(`/credits/users/${userId}/adjust`, data)
  },

  getTransactions: (params?: { page?: number; size?: number; userId?: number; type?: string }) => {
    return request.get<{ content: CreditTransaction[]; totalElements: number; totalPages: number }>('/credits/transactions', { params })
  },

  getStatistics: () => {
    return request.get<CreditStatistics>('/credits/statistics')
  },

  getModelUsageStats: (days: number = 30) => {
    return request.get<ModelUsageStats[]>('/credits/model-usage', { params: { days } })
  },

  getPackages: () => {
    return request.get<CreditPackage[]>('credits/packages')
  },

  createPackage: (data: Partial<CreditPackage>) => {
    return request.post<CreditPackage>('credits/packages', data)
  },

  updatePackage: (id: number, data: Partial<CreditPackage>) => {
    return request.put<CreditPackage>(`credits/packages/${id}`, data)
  },

  deletePackage: (id: number) => {
    return request.delete(`credits/packages/${id}`)
  },

  getRedeemCodes: (params?: { page?: number; size?: number; keyword?: string; status?: string }) => {
    return request.get<{ content: CreditRedeemCode[]; totalElements: number; totalPages: number }>('/credits/redeem-codes', { params })
  },

  createRedeemCodes: (data: CreditRedeemCodePayload) => {
    return request.post<CreditRedeemCodeCreateResult>('/credits/redeem-codes', data)
  },

  updateRedeemCode: (id: number, data: CreditRedeemCodePayload) => {
    return request.put<CreditRedeemCode>(`/credits/redeem-codes/${id}`, data)
  },

  deleteRedeemCode: (id: number) => {
    return request.delete(`/credits/redeem-codes/${id}`)
  },

  toggleRedeemCodeStatus: (id: number) => {
    return request.post<{ success: boolean; status: string }>(`/credits/redeem-codes/${id}/toggle-status`)
  },

  getRegistrationBonus: () => {
    return request.get<string>('credits/config/registration-bonus')
  },

  updateRegistrationBonus: (amount: string) => {
    return request.put('credits/config/registration-bonus', { amount })
  },

  getPaymentConfig: () => {
    return request.get<YiPayConfig & Record<string, unknown>>('credits/config/payment')
  },

  updatePaymentConfig: (config: YiPayConfigPayload) => {
    return request.put('credits/config/payment', config)
  },

  verifyPaymentConfig: (config: YiPayConfigPayload) => {
    return request.post<YiPayVerifyResult>('credits/config/payment/verify', config)
  },

  getInviteConfig: () => {
    return request.get<InviteConfig>('credits/config/invite')
  },

  updateInviteConfig: (config: InviteConfigPayload) => {
    return request.put('credits/config/invite', config)
  },

  getInviteRecords: (params?: { page?: number; size?: number; keyword?: string }) => {
    return request.get<{ content: InviteRecord[]; totalElements: number; totalPages: number }>('credits/invite-records', { params })
  },

  blockInviteRelation: (id: number) => {
    return request.put(`credits/invite-records/${id}/block`)
  },
}

export interface InviteConfig {
  enabled: boolean
  rewardMode: 'REGISTER_ONLY' | 'RECHARGE_ONLY' | 'BOTH'
  registerInviterCredits: number
  registerInviteeCredits: number
  rebatePercent: number
  inviteeBonusPercent: number
  rechargeMinAmount: number
  rebateMaxPerOrder: number
  maxRewardedInvitees: number
  dailyRewardCap: number
  blockSameIP: boolean
  blockSameDevice: boolean
  requireInviteeVerified: boolean
  maxBindPerIPPerDay: number
  uninitialized?: boolean
}

export type InviteConfigPayload = Partial<InviteConfig>

export interface InviteRecord {
  id: number
  inviterId: number
  inviterName: string
  inviteeId: number
  inviteeName: string
  inviteeEmail?: string
  inviteeIP?: string
  registerReward: number
  rebateTotal: number
  status: 'ACTIVE' | 'BLOCKED'
  createdAt: string
}

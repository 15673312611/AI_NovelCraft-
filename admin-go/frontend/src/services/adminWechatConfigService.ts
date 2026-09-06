import request from './request'

export interface WechatConfig {
  // Open Platform (PC QR code)
  openEnabled: boolean
  openAppId: string
  openAppSecret: string
  // MP (H5 web auth)
  mpEnabled: boolean
  mpAppId: string
  mpAppSecret: string
  // Common
  redirectUri: string
}

export interface TestResult {
  valid: boolean
  type: string
  message: string
}

export const adminWechatConfigService = {
  getConfig: (): Promise<WechatConfig> => {
    return request.get('/admin/wechat-config')
  },

  updateConfig: (config: Partial<WechatConfig>): Promise<void> => {
    return request.put('/admin/wechat-config', config)
  },

  testConfig: (type: 'open' | 'mp' = 'open'): Promise<TestResult> => {
    return request.post('/admin/wechat-config/test', { type })
  },
}

export default adminWechatConfigService

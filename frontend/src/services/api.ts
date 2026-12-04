import axios, { AxiosRequestConfig, AxiosResponse } from 'axios'
import { formatErrorMessage } from '@/utils/errorHandler'
import { expireAuthSession } from './authSession'

const TOKEN_STORAGE_KEY = 'token'
const RENEWED_TOKEN_HEADER = 'x-auth-token'

// These endpoints must remain usable with an expired/stale browser token.
// Some deployments reject an invalid Authorization header before reaching the
// public handler, which otherwise makes registration impossible after a token
// expires.
const isPublicAuthUrl = (url = '') => {
  const path = url.split('?')[0]
  return /\/auth\/(login|register|email(?:\/|$)|wechat(?:\/|$))/.test(path)
}

type ApiClient = {
  get: <T = any>(url: string, config?: AxiosRequestConfig) => Promise<T>
  delete: <T = any>(url: string, config?: AxiosRequestConfig) => Promise<T>
  post: <T = any>(url: string, data?: any, config?: AxiosRequestConfig) => Promise<T>
  put: <T = any>(url: string, data?: any, config?: AxiosRequestConfig) => Promise<T>
  patch: <T = any>(url: string, data?: any, config?: AxiosRequestConfig) => Promise<T>
  interceptors: any
  defaults: any
}

// 创建axios实例
// NOTE: 响应拦截器会把 AxiosResponse 转成 response.data，因此这里使用 ApiClient 抹平 AxiosResponse 包装。
const api: ApiClient = (axios.create({
  baseURL: '/api',
	  timeout: 900000, // 15分钟超时(AI长篇大纲、卷规划和章纲生成需要较长时间)
  headers: {
    'Content-Type': 'application/json',
  },
}) as unknown) as ApiClient

// 请求拦截器
api.interceptors.request.use(
  (config: any) => {
    const token = localStorage.getItem(TOKEN_STORAGE_KEY)
    if (token && config.headers && !isPublicAuthUrl(config.url || '')) {
      config.headers.Authorization = `Bearer ${token}`
    }
    return config
  },
  (error: any) => {
    return Promise.reject(error)
  }
)

// 响应拦截器
api.interceptors.response.use(
  (response: AxiosResponse) => {
    const renewedToken = getRenewedToken(response)
    if (renewedToken) {
      localStorage.setItem(TOKEN_STORAGE_KEY, renewedToken)
    }
    const payload: any = response.data
    if (payload && payload.code != null) {
      const businessCode = typeof payload.code === 'number' ? payload.code : Number(payload.code)
      // 非数字 code（字符串且无法解析）按业务错误处理，避免 NaN 放行
      if (!Number.isFinite(businessCode) || businessCode >= 400) {
        const businessError: any = new Error(payload.message || '请求失败')
        businessError.response = { status: Number.isFinite(businessCode) ? businessCode : 500, data: payload }
        return Promise.reject(businessError)
      }
    }
    return payload
  },
  (error: any) => {
    if (error.response) {
      const { status, data } = error.response
      
      // 提取后端返回的错误信息
      const rawErrorMessage = data?.message || data?.error || getDefaultErrorMessage(status)
      const errorMessage = formatErrorMessage(data ?? rawErrorMessage, getDefaultErrorMessage(status))

      switch (status) {
        case 401:
          // Decide from the failed API, not the current page. A stale token on
          // the register page must not be sent to public email endpoints, but a
          // protected request should still clear that token immediately.
          if (!isPublicAuthUrl(error.config?.url || '')) {
            console.error('认证失败，请重新登录')
            expireAuthSession()
          }
          break
        case 403:
          console.error('权限不足:', errorMessage)
          break
        case 404:
          console.error('请求的资源不存在:', errorMessage)
          break
        case 500:
          console.error('服务器内部错误:', errorMessage)
          break
        default:
          console.error('请求失败:', errorMessage)
      }
      
      // 创建一个包含后端错误信息的错误对象
      const enhancedError = new Error(errorMessage) as any
      enhancedError.rawMessage = rawErrorMessage
      enhancedError.response = error.response
      enhancedError.status = status
      enhancedError.data = data
      return Promise.reject(enhancedError)
    } else if (error.request) {
      const networkError = new Error('网络错误，请检查网络连接') as any
      networkError.isNetworkError = true
      return Promise.reject(networkError)
    } else {
      return Promise.reject(new Error('请求配置错误'))
    }
  }
)

// 根据状态码获取默认错误信息
function getDefaultErrorMessage(status: number): string {
  switch (status) {
    case 400:
      return '请求参数错误'
    case 402:
      return '字数点余额不足，请先充值'
    case 401:
      return '认证失败，请重新登录'
    case 403:
      return '权限不足'
    case 404:
      return '请求的资源不存在'
    case 500:
      return '服务器内部错误'
    case 502:
      return '网关错误'
    case 503:
      return '服务暂时不可用'
    default:
      return `请求失败 (${status})`
  }
}

function getRenewedToken(response: AxiosResponse): string | null {
  const headers = response.headers || {}
  const renewedToken = headers[RENEWED_TOKEN_HEADER] || headers['X-Auth-Token']

  if (typeof renewedToken === 'string' && renewedToken.trim()) {
    return renewedToken
  }

  return null
}

export default api 

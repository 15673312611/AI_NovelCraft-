import axios, { type AxiosRequestConfig, type AxiosResponse } from 'axios'
import { message } from 'antd'
import { emitAdminAuthRequired } from './adminAuthEvents'
import { clearAdminToken, readAdminToken } from './adminSession'

export interface AdminRequestConfig extends AxiosRequestConfig {
  skipAuthRedirect?: boolean
  skipErrorToast?: boolean
}

const client = axios.create({
  baseURL: '/admin',
  timeout: 30000,
})

client.interceptors.request.use(
  (config) => {
    const token = readAdminToken()
    if (token) {
      const headers = config.headers ?? {}
      if (typeof (headers as { set?: (key: string, value: string) => void }).set === 'function') {
        ;(headers as { set: (key: string, value: string) => void }).set('Authorization', `Bearer ${token}`)
      } else {
        ;(headers as Record<string, string>).Authorization = `Bearer ${token}`
      }
      config.headers = headers
    }
    return config
  },
  (error) => Promise.reject(error),
)

client.interceptors.response.use(
  (response: AxiosResponse) => response.data,
  (error) => {
    if (error.response) {
      const { status, data } = error.response
      const config = (error.config ?? {}) as AdminRequestConfig & { url?: string; method?: string }
      const errorMessage = data?.message || data?.error || getDefaultErrorMessage(status)
      const requestUrl = typeof config.url === 'string' ? config.url : undefined
      const requestMethod = typeof config.method === 'string' ? config.method.toUpperCase() : undefined

      if (status === 401) {
        clearAdminToken()

        if (!config.skipErrorToast) {
          message.error(errorMessage)
        }

        if (!config.skipAuthRedirect) {
          emitAdminAuthRequired({
            message: errorMessage,
            status,
            source: requestUrl,
          })
        }
      } else if (!config.skipErrorToast) {
        message.error(errorMessage)
      }

      const enhancedError = new Error(errorMessage) as Error & {
        response?: AxiosResponse
        status?: number
        data?: unknown
        url?: string
        method?: string
      }
      enhancedError.response = error.response
      enhancedError.status = status
      enhancedError.data = data
      enhancedError.url = requestUrl
      enhancedError.method = requestMethod
      return Promise.reject(enhancedError)
    }

    const networkError = new Error('网络错误，请检查网络连接') as Error & {
      isNetworkError?: boolean
    }
    networkError.isNetworkError = true
    message.error('网络错误')
    return Promise.reject(networkError)
  },
)

const request = {
  get<T = any>(url: string, config?: AdminRequestConfig): Promise<T> {
    return client.get(url, config) as unknown as Promise<T>
  },
  post<T = any>(url: string, data?: unknown, config?: AdminRequestConfig): Promise<T> {
    return client.post(url, data, config) as unknown as Promise<T>
  },
  put<T = any>(url: string, data?: unknown, config?: AdminRequestConfig): Promise<T> {
    return client.put(url, data, config) as unknown as Promise<T>
  },
  delete<T = any>(url: string, config?: AdminRequestConfig): Promise<T> {
    return client.delete(url, config) as unknown as Promise<T>
  },
}

function getDefaultErrorMessage(status: number): string {
  switch (status) {
    case 400:
      return '请求参数错误'
    case 401:
      return '认证失败，请重新登录'
    case 403:
      return '没有权限访问'
    case 404:
      return '请求的资源不存在'
    case 500:
      return '服务器内部错误'
    default:
      return `请求失败 (${status})`
  }
}

export default request

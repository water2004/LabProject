import axios, { type InternalAxiosRequestConfig } from 'axios'
import { getAccessToken, setAccessToken, clearAccessToken } from '@/composables/useAuth'

export const api = axios.create({
  baseURL: '/v1',
})

// Attach access token to every request.
api.interceptors.request.use((config) => {
  const token = getAccessToken()
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

const noRefreshPaths = ['/auth/login', '/auth/logout', '/auth/refresh', '/setup/admin', '/setup/status']
let refreshPromise: Promise<string> | null = null

interface RetriableRequestConfig extends InternalAxiosRequestConfig {
  _retry?: boolean
}

api.interceptors.response.use(
  (response) => response,
  async (error) => {
    const status = error.response?.status
    const config = error.config as RetriableRequestConfig | undefined
    if (!config || status !== 401 || config._retry || shouldSkipRefresh(config.url)) {
      return Promise.reject(error)
    }
    config._retry = true
    try {
      const newToken = await refreshAuthSession()
      config.headers.Authorization = `Bearer ${newToken}`
      return api(config)
    } catch {
      clearAccessToken()
      return Promise.reject(error)
    }
  },
)

function shouldSkipRefresh(url?: string) {
  if (!url) return true
  return noRefreshPaths.some((path) => url.includes(path))
}

async function refreshAuthSession(): Promise<string> {
  if (!refreshPromise) {
    refreshPromise = api
      .post<{ ok: boolean; access_token: string; expires_at: number }>('/auth/refresh')
      .then((res) => {
        setAccessToken(res.data.access_token, res.data.expires_at)
        return res.data.access_token
      })
      .finally(() => {
        refreshPromise = null
      })
  }
  return refreshPromise
}

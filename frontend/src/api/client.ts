import axios, { type InternalAxiosRequestConfig } from 'axios'

export const api = axios.create({
  baseURL: '/v1',
  withCredentials: true,
})

const noRefreshPaths = ['/auth/login', '/auth/logout', '/auth/session/refresh', '/setup/admin', '/setup/status']
let refreshPromise: Promise<void> | null = null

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
      await refreshAuthSession()
      return api(config)
    } catch {
      return Promise.reject(error)
    }
  },
)

function shouldSkipRefresh(url?: string) {
  if (!url) return true
  return noRefreshPaths.some((path) => url.includes(path))
}

async function refreshAuthSession() {
  if (!refreshPromise) {
    refreshPromise = api.post('/auth/session/refresh').then(() => undefined).finally(() => {
      refreshPromise = null
    })
  }
  return refreshPromise
}

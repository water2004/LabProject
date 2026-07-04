import { api } from './client'
import { setAccessToken, clearAccessToken } from '@/composables/useAuth'
import { setCurrentUser, clearCurrentUser } from '@/session'
import type { User } from './types'

interface LoginResponse {
  user_id: string
  permissions: string[]
  access_token: string
  expires_at: number
}

interface SetupAdminResponse {
  user: User
  access_token: string
}

export async function login(email: string, password: string) {
  const res = await api.post<LoginResponse>('/auth/login', { email, password })
  setAccessToken(res.data.access_token, res.data.expires_at)
  return res.data
}

export async function refreshAuth(): Promise<string> {
  const res = await api.post<{ access_token: string; expires_at: number }>('/auth/refresh')
  setAccessToken(res.data.access_token, res.data.expires_at)
  return res.data.access_token
}

export async function getSetupStatus() {
  const res = await api.get<{ initialized: boolean }>('/setup/status')
  return res.data
}

export async function setupAdmin(input: {
  email: string
  password: string
  display_name: string
}) {
  const res = await api.post<SetupAdminResponse>('/setup/admin', input)
  // The backend sets refresh_token cookie and returns access_token in body.
  setAccessToken(res.data.access_token, Date.now() + 30 * 60 * 1000)
  setCurrentUser(res.data.user)
  return res.data.user
}

export async function logout() {
  try {
    await api.post('/auth/logout')
  } finally {
    clearAccessToken()
    clearCurrentUser()
  }
}

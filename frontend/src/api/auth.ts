import { api } from './client'
import type { User } from './types'

export async function login(email: string, password: string) {
  return api.post('/auth/login', { email, password })
}

export async function refreshSession() {
  const res = await api.post<{ ok: boolean, expires_at: number }>('/auth/session/refresh')
  return res.data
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
  const res = await api.post<{ user: User }>('/setup/admin', input)
  return res.data.user
}

export async function logout() {
  return api.post('/auth/logout')
}

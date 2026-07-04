import { api } from './client'
import type { User } from './types'

export async function getMe() {
  const res = await api.get<User>('/users/me')
  return res.data
}

export async function updateMe(input: {
  email?: string
  display_name?: string
}) {
  const res = await api.patch<User>('/users/me', input)
  return res.data
}

export async function changeMyPassword(input: {
  current_password: string
  new_password: string
}) {
  return api.post('/users/me/password', input)
}

export async function listUsers() {
  const res = await api.get<{ items: User[] | null }>('/admin/users')
  return res.data.items ?? []
}

export async function createProjectLeader(input: {
  email: string
  password: string
  display_name: string
}) {
  const res = await api.post<User>('/admin/users', input)
  return res.data
}

export async function updateUserStatus(userId: string, status: 'active' | 'disabled') {
  return api.patch(`/admin/users/${userId}`, { status })
}

export async function resetUserPassword(userId: string, password: string) {
  return api.post(`/admin/users/${userId}/password`, { password })
}

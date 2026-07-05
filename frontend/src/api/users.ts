import { api } from './client'
import type { Page, PageParams, User, UserSummary } from './types'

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

// Upload a new avatar image; returns the refreshed current user (with a
// freshly cache-busted avatar_url).
export async function uploadMyAvatar(file: File | Blob, filename?: string): Promise<User> {
  const form = new FormData()
  form.append('file', file, filename)
  const res = await api.post<User>('/users/me/avatar', form)
  return res.data
}

export async function deleteMyAvatar() {
  return api.delete('/users/me/avatar')
}

export async function listUsers(params?: PageParams): Promise<Page<User>> {
  const query: Record<string, string | number> = {}
  if (params?.limit) query.limit = params.limit
  if (params?.cursor) query.cursor = params.cursor
  const res = Object.keys(query).length
    ? await api.get<Partial<Page<User>> & { items?: User[] | null }>('/admin/users', { params: query })
    : await api.get<Partial<Page<User>> & { items?: User[] | null }>('/admin/users')
  return {
    items: res.data.items ?? [],
    has_next: Boolean(res.data.has_next),
    next_cursor: res.data.next_cursor ?? '',
    page_size: res.data.page_size ?? params?.limit ?? 20,
  }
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

// Lightweight directory lookup used by the share picker and the owner-transfer
// dialog. Empty queries short-circuit to avoid dumping the whole tenant.
export async function searchUsers(query: string): Promise<UserSummary[]> {
  const q = query.trim()
  if (!q) return []
  const res = await api.get<{ items: UserSummary[] | null }>('/users/search', {
    params: { q },
  })
  return res.data.items ?? []
}

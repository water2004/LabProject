import axios, { type InternalAxiosRequestConfig } from 'axios'

export interface User {
  id: string
  email: string
  display_name: string
  status: string
  roles: string[]
  permissions: string[]
  created_at?: number
  updated_at?: number
}

export interface Project {
  id: string
  name: string
  description: string
  owner_user_id: string
  owner_display_name: string
  status: string
  my_access_level: string
  head_commit_id: string
  head_commit_no: number
  file_count: number
  member_count: number
  created_at: number
  updated_at: number
}

export interface Commit {
  id: string
  commit_no: number
  parent_commit_id: string
  content_hash: string
  content_markdown?: string
  message: string
  author_user_id: string
  created_at: number
}

export interface Draft {
  base_commit_id: string
  content_markdown: string
  content_hash: string
  autosaved_at: number
  dirty: boolean
}

export interface ProjectFile {
  id: string
  original_name: string
  size_bytes: number
  sha256: string
  mime_type: string
  created_at: number
}

export interface ProjectMember {
  subject_id: string
  user_id: string
  display_name: string
  access_level: 'viewer' | 'editor'
  created_at: number
}

export interface SearchResult {
  project_id: string
  project_name: string
  owner_display_name: string
  head_commit_id: string
  snippet: string
  rank: number
  updated_at: number
}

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
  const res = await api.get<{ items: User[] }>('/admin/users')
  return res.data.items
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

export async function listProjects() {
  const res = await api.get<{ items: Project[] }>('/projects')
  return res.data.items
}

export async function createProject(input: {
  name: string
  description: string
  initial_markdown: string
}) {
  const res = await api.post<Project>('/projects', input)
  return res.data
}

export async function getProject(projectId: string) {
  const res = await api.get<Project>(`/projects/${projectId}`)
  return res.data
}

export async function getDocument(projectId: string) {
  const res = await api.get<Commit>(`/projects/${projectId}/document`)
  return res.data
}

export async function getDraft(projectId: string) {
  const res = await api.get<Draft | { draft: null }>(`/projects/${projectId}/draft`)
  return res.data
}

export async function saveDraft(projectId: string, input: {
  base_commit_id: string
  content_markdown: string
}) {
  const res = await api.put<Draft>(`/projects/${projectId}/draft`, input)
  return res.data
}

export async function commitDocument(projectId: string, input: {
  base_commit_id: string
  content_markdown: string
  message: string
}) {
  const res = await api.post<Commit>(`/projects/${projectId}/commits`, input)
  return res.data
}

export async function listCommits(projectId: string) {
  const res = await api.get<{ items: Commit[] }>(`/projects/${projectId}/commits`)
  return res.data.items
}

export async function rollbackCommit(projectId: string, commitId: string, baseCommitId: string) {
  const res = await api.post<Commit>(`/projects/${projectId}/commits/${commitId}/rollback`, {
    base_commit_id: baseCommitId,
    message: `回滚到 ${commitId}`,
  })
  return res.data
}

export async function listFiles(projectId: string) {
  const res = await api.get<{ items: ProjectFile[] }>(`/projects/${projectId}/files`)
  return res.data.items
}

export async function uploadFile(projectId: string, file: File) {
  const form = new FormData()
  form.append('file', file)
  const res = await api.post<ProjectFile>(`/projects/${projectId}/files`, form)
  return res.data
}

export async function listMembers(projectId: string) {
  const res = await api.get<{ items: ProjectMember[] }>(`/projects/${projectId}/members`)
  return res.data.items
}

export async function addMember(projectId: string, userId: string, accessLevel: string) {
  return api.post(`/projects/${projectId}/members`, {
    user_id: userId,
    access_level: accessLevel,
  })
}

export async function searchProjects(q: string) {
  const res = await api.get<{ items: SearchResult[] }>('/search', { params: { q } })
  return res.data.items
}

export async function exportFullBackup() {
  const res = await api.post('/admin/backups/export', undefined, { responseType: 'blob' })
  return res.data as Blob
}

export async function importBackup(file: File) {
  const form = new FormData()
  form.append('file', file)
  const res = await api.post<{ imported_projects: number }>('/admin/backups/import', form)
  return res.data
}

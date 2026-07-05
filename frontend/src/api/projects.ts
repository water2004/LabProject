import { api } from './client'
import type { Commit, Draft, Page, PageParams, Project, ProjectFile, ProjectMember } from './types'

function pageQuery(p?: PageParams): Record<string, string | number> | undefined {
  if (!p || (!p.limit && !p.cursor)) return undefined
  const params: Record<string, string | number> = {}
  if (p.limit) params.limit = p.limit
  if (p.cursor) params.cursor = p.cursor
  return params
}

async function getPage<T>(url: string, params?: PageParams, fallbackSize?: number): Promise<Page<T>> {
  const query = pageQuery(params)
  const res = query
    ? await api.get<Partial<Page<T>> & { items?: T[] | null }>(url, { params: query })
    : await api.get<Partial<Page<T>> & { items?: T[] | null }>(url)
  return {
    items: res.data.items ?? [],
    has_next: Boolean(res.data.has_next),
    next_cursor: res.data.next_cursor ?? '',
    page_size: res.data.page_size ?? fallbackSize ?? 20,
  }
}

export async function listProjects(params?: PageParams): Promise<Page<Project>> {
  return getPage<Project>('/projects', params, params?.limit)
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

export async function updateProjectStatus(projectId: string, status: 'active' | 'archived') {
  return api.patch(`/projects/${projectId}/status`, { status })
}

export async function updateProjectColor(projectId: string, color: string): Promise<Project> {
  const res = await api.patch<Project>(`/projects/${projectId}`, { color })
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

export async function discardDraft(projectId: string) {
  return api.delete(`/projects/${projectId}/draft`)
}

export async function commitDocument(projectId: string, input: {
  base_commit_id: string
  content_markdown: string
  message: string
}) {
  const res = await api.post<Commit>(`/projects/${projectId}/commits`, input)
  return res.data
}

export async function listCommits(projectId: string, params?: PageParams): Promise<Page<Commit>> {
  return getPage<Commit>(`/projects/${projectId}/commits`, params, params?.limit)
}

export async function rollbackCommit(projectId: string, commitId: string, baseCommitId: string) {
  const res = await api.post<Commit>(`/projects/${projectId}/commits/${commitId}/rollback`, {
    base_commit_id: baseCommitId,
    message: `回滚到 ${commitId}`,
  })
  return res.data
}

export async function listFiles(projectId: string, params?: PageParams): Promise<Page<ProjectFile>> {
  return getPage<ProjectFile>(`/projects/${projectId}/files`, params, params?.limit)
}

export async function uploadFile(projectId: string, file: File | Blob, filename?: string) {
  const form = new FormData()
  form.append('file', file, filename)
  const res = await api.post<ProjectFile>(`/projects/${projectId}/files`, form)
  return res.data
}

export async function getCommitDiff(projectId: string, commitId: string, against?: string) {
  const params = against ? { against } : undefined
  const res = await api.get<{ diff_unified: string; target_commit_id: string; base_commit_id: string }>(
    `/projects/${projectId}/commits/${commitId}/diff`,
    { params },
  )
  return res.data
}

export async function listMembers(projectId: string) {
  const res = await api.get<{ items: ProjectMember[] | null }>(`/projects/${projectId}/members`)
  return res.data.items ?? []
}

export async function addMember(projectId: string, userId: string, accessLevel: 'viewer' | 'editor') {
  return api.post(`/projects/${projectId}/members`, {
    user_id: userId,
    access_level: accessLevel,
  })
}

export async function updateMember(projectId: string, subjectId: string, accessLevel: 'viewer' | 'editor') {
  return api.patch(`/projects/${projectId}/members/${subjectId}`, {
    access_level: accessLevel,
  })
}

export async function revokeMember(projectId: string, subjectId: string) {
  return api.delete(`/projects/${projectId}/members/${subjectId}`)
}

export async function transferProjectOwner(projectId: string, newOwnerUserId: string, keepOldOwnerAsEditor: boolean) {
  return api.post(`/projects/${projectId}/transfer`, {
    new_owner_user_id: newOwnerUserId,
    keep_old_owner_as_editor: keepOldOwnerAsEditor,
  })
}

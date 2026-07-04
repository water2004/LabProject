import { api } from './client'
import type { Commit, Draft, Project, ProjectFile, ProjectMember } from './types'

export async function listProjects() {
  const res = await api.get<{ items: Project[] | null }>('/projects')
  return res.data.items ?? []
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

export async function listCommits(projectId: string) {
  const res = await api.get<{ items: Commit[] | null }>(`/projects/${projectId}/commits`)
  return res.data.items ?? []
}

export async function rollbackCommit(projectId: string, commitId: string, baseCommitId: string) {
  const res = await api.post<Commit>(`/projects/${projectId}/commits/${commitId}/rollback`, {
    base_commit_id: baseCommitId,
    message: `回滚到 ${commitId}`,
  })
  return res.data
}

export async function listFiles(projectId: string) {
  const res = await api.get<{ items: ProjectFile[] | null }>(`/projects/${projectId}/files`)
  return res.data.items ?? []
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

export async function addMember(projectId: string, userId: string, accessLevel: string) {
  return api.post(`/projects/${projectId}/members`, {
    user_id: userId,
    access_level: accessLevel,
  })
}

import { api } from './client'

export async function exportFullBackup() {
  const res = await api.post('/admin/backups/export', undefined, { responseType: 'blob' })
  return res.data as Blob
}

export async function exportProject(projectId: string) {
  const res = await api.get(`/projects/${projectId}/export`, { responseType: 'blob' })
  return res.data as Blob
}

export async function importBackup(file: File) {
  const form = new FormData()
  form.append('file', file)
  const res = await api.post<{ imported_projects: number }>('/admin/backups/import', form)
  return res.data
}

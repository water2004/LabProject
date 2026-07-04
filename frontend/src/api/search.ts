import { api } from './client'
import type { SearchResult } from './types'

export async function searchProjects(q: string) {
  const res = await api.get<{ items: SearchResult[] | null }>('/search', { params: { q } })
  return res.data.items ?? []
}

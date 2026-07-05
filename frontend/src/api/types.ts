export interface User {
  id: string
  email: string
  display_name: string
  status: string
  roles: string[]
  permissions: string[]
  avatar_url?: string
  created_at?: number
  updated_at?: number
}

export interface Project {
  id: string
  name: string
  description: string
  owner_user_id: string
  owner_subject_id: string
  owner_display_name: string
  owner_avatar_url?: string
  color?: string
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
  download_url?: string
}

export interface ProjectMember {
  subject_id: string
  user_id: string
  display_name: string
  avatar_url?: string
  access_level: 'viewer' | 'editor'
  created_at: number
}

export interface UserSummary {
  id: string
  email: string
  display_name: string
  avatar_url?: string
}

export interface PageParams {
  cursor?: string
  limit?: number
}

export interface Page<T> {
  items: T[]
  has_next: boolean
  next_cursor: string
  page_size: number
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

import { expect } from 'vitest'

import {
  addMember,
  commitDocument,
  createProject,
  getDocument,
  getDraft,
  getProject,
  listCommits,
  listFiles,
  listMembers,
  listProjects,
  rollbackCommit,
  saveDraft,
  uploadFile,
} from '../../projects'
import { exportFullBackup, importBackup } from '../../backup'
import {
  changeMyPassword,
  createProjectLeader,
  getMe,
  listUsers,
  resetUserPassword,
  updateMe,
  updateUserStatus,
} from '../../users'
import { getSetupStatus, login, logout, refreshAuth, setupAdmin } from '../../auth'
import { searchProjects } from '../../search'
import type { ApiCase, MockedApiClient } from './types'

const user = {
  id: 'usr_1',
  email: 'leader@example.com',
  display_name: 'Leader',
  status: 'active',
  roles: ['project_leader'],
  permissions: ['project.read.owned'],
  created_at: 11,
  updated_at: 12,
}

const project = {
  id: 'prj_1',
  name: '细胞培养',
  description: 'demo',
  owner_user_id: 'usr_1',
  owner_subject_id: 'user:usr_1',
  owner_display_name: 'Leader',
  status: 'active',
  head_commit_id: 'cmt_1',
  head_commit_no: 1,
  file_count: 0,
  member_count: 0,
  my_access_level: 'owner',
  created_at: 11,
  updated_at: 12,
}

const commit = {
  id: 'cmt_1',
  commit_no: 1,
  parent_commit_id: '',
  content_hash: 'hash',
  content_markdown: '# 项目',
  message: 'initial document',
  author_subject_id: 'user:usr_1',
  author_user_id: 'usr_1',
  created_at: 11,
}

const draft = {
  subject_id: 'user:usr_1',
  base_commit_id: 'cmt_1',
  content_markdown: '# 草稿',
  content_hash: 'hash2',
  autosaved_at: 12,
  dirty: true,
}

const projectFile = {
  id: 'fil_1',
  original_name: 'report.pdf',
  stored_name: 'fil_1-report.pdf',
  relative_path: 'files/fil_1-report.pdf',
  size_bytes: 3,
  sha256: 'abc',
  mime_type: 'application/pdf',
  uploader_subject_id: 'user:usr_1',
  uploader_user_id: 'usr_1',
  created_at: 11,
}

const member = {
  project_id: 'prj_1',
  subject_id: 'user:usr_2',
  user_id: 'usr_2',
  display_name: 'Viewer',
  access_level: 'viewer',
  status: 'active',
  granted_by_subject_id: 'user:usr_1',
  granted_by_display_name: 'Leader',
  created_at: 11,
  updated_at: 12,
}

const searchResult = {
  project_id: 'prj_1',
  project_name: '细胞培养',
  owner_user_id: 'usr_1',
  owner_display_name: 'Leader',
  head_commit_id: 'cmt_1',
  head_commit_no: 1,
  title: '细胞培养',
  fragment: 'mitochondria token',
  score: 0.8,
  updated_at: 12,
}

const blob = new Blob(['zip'], { type: 'application/zip' })
const upload = new File(['abc'], 'report.pdf', { type: 'application/pdf' })
const backupFile = new File(['zip'], 'backup.zip', { type: 'application/zip' })

function expectFormField(form: FormData, key: string, value: File) {
  const got = form.get(key)
  expect(got).toBe(value)
}

export function createApiCases(): ApiCase[] {
  return [
    {
      name: 'login posts exact credentials',
      method: 'post',
      call: () => login('leader@example.com', 'Password123!'),
      responseData: { user_id: 'usr_1', permissions: ['project.read.owned'], access_token: 'tok', expires_at: 999 },
      assertRequest: (api) => expect(api.post).toHaveBeenCalledWith('/auth/login', {
        email: 'leader@example.com',
        password: 'Password123!',
      }),
      assertResult: (result) => expect(result).toEqual({ user_id: 'usr_1', permissions: ['project.read.owned'], access_token: 'tok', expires_at: 999 }),
    },
    {
      name: 'refreshAuth posts exact path and returns data',
      method: 'post',
      call: refreshAuth,
      responseData: { ok: true, access_token: 'token', expires_at: 123 },
      assertRequest: (api) => expect(api.post).toHaveBeenCalledWith('/auth/refresh'),
      assertResult: (result) => expect(result).toEqual('token'),
    },
    {
      name: 'getSetupStatus gets exact path',
      method: 'get',
      call: getSetupStatus,
      responseData: { initialized: true },
      assertRequest: (api) => expect(api.get).toHaveBeenCalledWith('/setup/status'),
      assertResult: (result) => expect(result).toEqual({ initialized: true }),
    },
    {
      name: 'setupAdmin posts exact admin payload',
      method: 'post',
      call: () => setupAdmin({ email: 'admin@example.com', password: 'Admin123!', display_name: 'Admin' }),
      responseData: { user },
      assertRequest: (api) => expect(api.post).toHaveBeenCalledWith('/setup/admin', {
        email: 'admin@example.com',
        password: 'Admin123!',
        display_name: 'Admin',
      }),
      assertResult: (result) => expect(result).toEqual(user),
    },
    {
      name: 'logout posts exact path',
      method: 'post',
      call: logout,
      responseData: { ok: true },
      assertRequest: (api) => expect(api.post).toHaveBeenCalledWith('/auth/logout'),
      assertResult: (result) => expect(result).toBeUndefined(),
    },
    {
      name: 'getMe gets exact profile path',
      method: 'get',
      call: getMe,
      responseData: user,
      assertRequest: (api) => expect(api.get).toHaveBeenCalledWith('/users/me'),
      assertResult: (result) => expect(result).toEqual(user),
    },
    {
      name: 'updateMe patches exact account payload',
      method: 'patch',
      call: () => updateMe({ email: 'renamed@example.com', display_name: 'Renamed' }),
      responseData: { ...user, email: 'renamed@example.com', display_name: 'Renamed' },
      assertRequest: (api) => expect(api.patch).toHaveBeenCalledWith('/users/me', {
        email: 'renamed@example.com',
        display_name: 'Renamed',
      }),
      assertResult: (result) => expect(result).toEqual({ ...user, email: 'renamed@example.com', display_name: 'Renamed' }),
    },
    {
      name: 'changeMyPassword posts exact password payload',
      method: 'post',
      call: () => changeMyPassword({ current_password: 'Old12345', new_password: 'New12345' }),
      responseData: { ok: true },
      assertRequest: (api) => expect(api.post).toHaveBeenCalledWith('/users/me/password', {
        current_password: 'Old12345',
        new_password: 'New12345',
      }),
      assertResult: (result) => expect(result).toEqual({ data: { ok: true } }),
    },
    {
      name: 'listUsers gets exact admin users path',
      method: 'get',
      call: listUsers,
      responseData: { items: [user], has_next: false, next_cursor: '', page_size: 20 },
      assertRequest: (api) => expect(api.get).toHaveBeenCalledWith('/admin/users'),
      assertResult: (result) => expect(result).toEqual({
        items: [user], has_next: false, next_cursor: '', page_size: 20,
      }),
    },
    {
      name: 'createProjectLeader posts exact leader payload',
      method: 'post',
      call: () => createProjectLeader({ email: 'leader@example.com', password: 'Leader123!', display_name: 'Leader' }),
      responseData: user,
      assertRequest: (api) => expect(api.post).toHaveBeenCalledWith('/admin/users', {
        email: 'leader@example.com',
        password: 'Leader123!',
        display_name: 'Leader',
      }),
      assertResult: (result) => expect(result).toEqual(user),
    },
    {
      name: 'updateUserStatus patches exact status payload',
      method: 'patch',
      call: () => updateUserStatus('usr_1', 'disabled'),
      responseData: { ok: true },
      assertRequest: (api) => expect(api.patch).toHaveBeenCalledWith('/admin/users/usr_1', { status: 'disabled' }),
      assertResult: (result) => expect(result).toEqual({ data: { ok: true } }),
    },
    {
      name: 'resetUserPassword posts exact password payload',
      method: 'post',
      call: () => resetUserPassword('usr_1', 'Reset123!'),
      responseData: { ok: true },
      assertRequest: (api) => expect(api.post).toHaveBeenCalledWith('/admin/users/usr_1/password', { password: 'Reset123!' }),
      assertResult: (result) => expect(result).toEqual({ data: { ok: true } }),
    },
    {
      name: 'listProjects gets exact projects path',
      method: 'get',
      call: listProjects,
      responseData: { items: [project], has_next: false, next_cursor: '', page_size: 20 },
      assertRequest: (api) => expect(api.get).toHaveBeenCalledWith('/projects'),
      assertResult: (result) => expect(result).toEqual({
        items: [project], has_next: false, next_cursor: '', page_size: 20,
      }),
    },
    {
      name: 'createProject posts exact project payload',
      method: 'post',
      call: () => createProject({ name: '细胞培养', description: 'demo', initial_markdown: '# 初始' }),
      responseData: project,
      assertRequest: (api) => expect(api.post).toHaveBeenCalledWith('/projects', {
        name: '细胞培养',
        description: 'demo',
        initial_markdown: '# 初始',
      }),
      assertResult: (result) => expect(result).toEqual(project),
    },
    {
      name: 'getProject gets exact project path',
      method: 'get',
      call: () => getProject('prj_1'),
      responseData: project,
      assertRequest: (api) => expect(api.get).toHaveBeenCalledWith('/projects/prj_1'),
      assertResult: (result) => expect(result).toEqual(project),
    },
    {
      name: 'getDocument gets exact document path',
      method: 'get',
      call: () => getDocument('prj_1'),
      responseData: commit,
      assertRequest: (api) => expect(api.get).toHaveBeenCalledWith('/projects/prj_1/document'),
      assertResult: (result) => expect(result).toEqual(commit),
    },
    {
      name: 'getDraft gets exact draft path',
      method: 'get',
      call: () => getDraft('prj_1'),
      responseData: draft,
      assertRequest: (api) => expect(api.get).toHaveBeenCalledWith('/projects/prj_1/draft'),
      assertResult: (result) => expect(result).toEqual(draft),
    },
    {
      name: 'saveDraft puts exact draft payload',
      method: 'put',
      call: () => saveDraft('prj_1', { base_commit_id: 'cmt_1', content_markdown: '# 草稿' }),
      responseData: draft,
      assertRequest: (api) => expect(api.put).toHaveBeenCalledWith('/projects/prj_1/draft', {
        base_commit_id: 'cmt_1',
        content_markdown: '# 草稿',
      }),
      assertResult: (result) => expect(result).toEqual(draft),
    },
    {
      name: 'commitDocument posts exact commit payload',
      method: 'post',
      call: () => commitDocument('prj_1', { base_commit_id: 'cmt_1', content_markdown: '# 二版', message: 'update' }),
      responseData: { ...commit, id: 'cmt_2', commit_no: 2 },
      assertRequest: (api) => expect(api.post).toHaveBeenCalledWith('/projects/prj_1/commits', {
        base_commit_id: 'cmt_1',
        content_markdown: '# 二版',
        message: 'update',
      }),
      assertResult: (result) => expect(result).toEqual({ ...commit, id: 'cmt_2', commit_no: 2 }),
    },
    {
      name: 'listCommits gets exact commits path',
      method: 'get',
      call: () => listCommits('prj_1'),
      responseData: { items: [commit], has_next: false, next_cursor: '', page_size: 20 },
      assertRequest: (api) => expect(api.get).toHaveBeenCalledWith('/projects/prj_1/commits'),
      assertResult: (result) => expect(result).toEqual({
        items: [commit], has_next: false, next_cursor: '', page_size: 20,
      }),
    },
    {
      name: 'rollbackCommit posts exact rollback payload',
      method: 'post',
      call: () => rollbackCommit('prj_1', 'cmt_1', 'cmt_2'),
      responseData: { ...commit, id: 'cmt_3', commit_no: 3 },
      assertRequest: (api) => expect(api.post).toHaveBeenCalledWith('/projects/prj_1/commits/cmt_1/rollback', {
        base_commit_id: 'cmt_2',
        message: '回滚到 cmt_1',
      }),
      assertResult: (result) => expect(result).toEqual({ ...commit, id: 'cmt_3', commit_no: 3 }),
    },
    {
      name: 'listFiles gets exact files path',
      method: 'get',
      call: () => listFiles('prj_1'),
      responseData: { items: [projectFile], has_next: false, next_cursor: '', page_size: 20 },
      assertRequest: (api) => expect(api.get).toHaveBeenCalledWith('/projects/prj_1/files'),
      assertResult: (result) => expect(result).toEqual({
        items: [projectFile], has_next: false, next_cursor: '', page_size: 20,
      }),
    },
    {
      name: 'uploadFile posts multipart form with exact file field',
      method: 'post',
      call: () => uploadFile('prj_1', upload),
      responseData: projectFile,
      assertRequest: (api) => {
        expect(api.post).toHaveBeenCalledTimes(1)
        const [path, form] = api.post.mock.calls[0]
        expect(path).toBe('/projects/prj_1/files')
        expect(form).toBeInstanceOf(FormData)
        expectFormField(form, 'file', upload)
      },
      assertResult: (result) => expect(result).toEqual(projectFile),
    },
    {
      name: 'listMembers gets exact members path',
      method: 'get',
      call: () => listMembers('prj_1'),
      responseData: { items: [member] },
      assertRequest: (api) => expect(api.get).toHaveBeenCalledWith('/projects/prj_1/members'),
      assertResult: (result) => expect(result).toEqual([member]),
    },
    {
      name: 'addMember posts exact member payload',
      method: 'post',
      call: () => addMember('prj_1', 'usr_2', 'viewer'),
      responseData: { ok: true },
      assertRequest: (api) => expect(api.post).toHaveBeenCalledWith('/projects/prj_1/members', {
        user_id: 'usr_2',
        access_level: 'viewer',
      }),
      assertResult: (result) => expect(result).toEqual({ data: { ok: true } }),
    },
    {
      name: 'searchProjects gets exact query params',
      method: 'get',
      call: () => searchProjects('mitochondria'),
      responseData: { items: [searchResult] },
      assertRequest: (api) => expect(api.get).toHaveBeenCalledWith('/search', { params: { q: 'mitochondria' } }),
      assertResult: (result) => expect(result).toEqual([searchResult]),
    },
    {
      name: 'exportFullBackup posts exact export path and blob response type',
      method: 'post',
      call: exportFullBackup,
      responseData: blob,
      assertRequest: (api) => expect(api.post).toHaveBeenCalledWith('/admin/backups/export', undefined, { responseType: 'blob' }),
      assertResult: (result) => expect(result).toBe(blob),
    },
    {
      name: 'importBackup posts multipart form with exact file field',
      method: 'post',
      call: () => importBackup(backupFile),
      responseData: { imported_projects: 2 },
      assertRequest: (api) => {
        expect(api.post).toHaveBeenCalledTimes(1)
        const [path, form] = api.post.mock.calls[0]
        expect(path).toBe('/admin/backups/import')
        expect(form).toBeInstanceOf(FormData)
        expectFormField(form, 'file', backupFile)
      },
      assertResult: (result) => expect(result).toEqual({ imported_projects: 2 }),
    },
  ]
}

export type { ApiCase, ApiMethod, MockedApiClient } from './types'

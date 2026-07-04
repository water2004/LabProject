<template>
  <AppShell>
    <!-- Draft status bar -->
    <div
      v-if="draftState"
      class="sticky top-0 z-10 -mx-6 -mt-6 mb-4 px-6 py-2 text-sm font-medium text-center"
      :class="draftState === '已保存' ? 'bg-green-50 text-green-700 dark:bg-green-900 dark:text-green-200' : 'bg-amber-50 text-amber-700 dark:bg-amber-900 dark:text-amber-200'"
    >
      {{ draftState }}
    </div>

    <div class="flex items-center justify-between mb-5">
      <div>
        <h1 class="text-xl font-semibold m-0">{{ project?.name || '项目' }}</h1>
        <p class="text-sm text-[var(--color-text-secondary)] m-0 mt-1">
          版本 {{ head?.commit_no || '-' }} · {{ accessLabel(project?.my_access_level) }}
        </p>
      </div>
      <div class="flex items-center gap-2">
        <el-button type="primary" :loading="committing" :disabled="!head" @click="submitCommit">
          提交更改
        </el-button>
      </div>
    </div>

    <el-tabs v-model="tab" class="bg-[var(--color-surface)] border border-[var(--color-border)] rounded-lg">
      <!-- Document tab -->
      <el-tab-pane label="文档" name="document">
        <div class="p-4">
          <div class="mb-3">
            <el-input v-model="commitMessage" placeholder="提交说明（可选）" size="small" class="!w-64" />
          </div>
          <div class="grid grid-cols-2 gap-4 min-h-[580px]">
            <div class="flex flex-col">
              <div class="flex items-center gap-0.5 mb-2 pb-2 border-b border-[var(--color-border)]">
                <el-button size="small" @click="insertMarkdown('**', '**')" title="粗体">
                  <strong>B</strong>
                </el-button>
                <el-button size="small" @click="insertMarkdown('*', '*')" title="斜体">
                  <em>I</em>
                </el-button>
                <el-button size="small" @click="insertMarkdown('### ', '')" title="标题">H</el-button>
                <el-button size="small" @click="insertMarkdown('- ', '')" title="无序列表">•</el-button>
                <el-button size="small" @click="insertMarkdown('1. ', '')" title="有序列表">1.</el-button>
                <el-button size="small" @click="insertMarkdown('> ', '')" title="引用">"</el-button>
                <el-button size="small" @click="insertMarkdown('`', '`')" title="行内代码">&lt;/&gt;</el-button>
                <el-button size="small" @click="insertMarkdown('\n```\n', '\n```\n')" title="代码块">{ }</el-button>
                <el-button size="small" @click="insertMarkdown('[', '](url)')" title="链接">🔗</el-button>
              </div>
              <textarea
                ref="editorRef"
                v-model="markdown"
                class="flex-1 w-full resize-none rounded border border-[var(--color-border)] p-3 font-mono text-sm focus:outline-none focus:border-[var(--color-primary)] bg-[var(--color-bg)] text-[var(--color-text)]"
                @input="queueSave"
              />
            </div>
            <article class="markdown-preview overflow-auto rounded border border-[var(--color-border)] p-4 bg-[var(--color-bg)]" v-html="renderedMarkdown" />
          </div>
        </div>
      </el-tab-pane>

      <!-- History tab -->
      <el-tab-pane label="历史" name="commits">
        <div class="p-4">
          <el-timeline v-if="commits.length">
            <el-timeline-item
              v-for="commit in commits"
              :key="commit.id"
              :timestamp="formatTime(commit.created_at)"
              placement="top"
              :color="commit.commit_no === head?.commit_no ? '#409eff' : '#909399'"
            >
              <div class="flex items-start justify-between gap-4">
                <div>
                  <div class="flex items-center gap-2 mb-1">
                    <el-tag size="small" :type="commit.commit_no === head?.commit_no ? 'primary' : 'info'">
                      v{{ commit.commit_no }}
                    </el-tag>
                    <span class="text-sm font-medium">{{ commit.message || '无提交说明' }}</span>
                  </div>
                  <p class="text-xs text-[var(--color-text-secondary)] m-0">
                    {{ commit.author_user_id === head?.author_user_id ? '提交者' : '作者' }} · {{ commit.created_at ? formatTime(commit.created_at) : '' }}
                  </p>
                </div>
                <div class="flex gap-2 flex-shrink-0">
                  <el-button size="small" @click="viewDiff(commit)">查看差异</el-button>
                  <el-button size="small" type="warning" @click="confirmRollback(commit.id)">回滚</el-button>
                </div>
              </div>
            </el-timeline-item>
          </el-timeline>
          <el-empty v-else description="暂无提交历史" />
        </div>
      </el-tab-pane>

      <!-- Files tab -->
      <el-tab-pane label="文件" name="files">
        <div class="p-4">
          <div class="mb-4">
            <el-upload :auto-upload="false" :on-change="handleFile">
              <el-button type="primary">上传文件</el-button>
            </el-upload>
          </div>
          <el-table :data="files" v-if="files.length">
            <el-table-column label="文件名" min-width="260">
              <template #default="{ row }">
                <div class="flex items-center gap-2">
                  <span class="text-lg">{{ fileIcon(row.mime_type) }}</span>
                  <span>{{ row.original_name }}</span>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="大小" width="120">
              <template #default="{ row }">{{ formatSize(row.size_bytes) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="120">
              <template #default="{ row }">
                <a :href="`/v1/projects/${projectId}/files/${row.id}/download`" class="text-[var(--color-primary)] no-underline">下载</a>
              </template>
            </el-table-column>
          </el-table>
          <el-empty v-else description="暂无文件" />
        </div>
      </el-tab-pane>

      <!-- Sharing tab -->
      <el-tab-pane label="共享" name="members">
        <div class="p-4 space-y-5">
          <div class="flex items-end gap-3 flex-wrap">
            <el-form-item label="用户 ID" class="!mb-0">
              <el-input v-model="memberUserId" placeholder="usr_xxx" />
            </el-form-item>
            <el-form-item label="权限" class="!mb-0">
              <el-select v-model="memberAccess" class="!w-28">
                <el-option label="只读" value="viewer" />
                <el-option label="可编辑" value="editor" />
              </el-select>
            </el-form-item>
            <el-button type="primary" @click="submitMember">添加</el-button>
          </div>
          <el-table :data="members" v-if="members.length">
            <el-table-column prop="display_name" label="用户" min-width="200" />
            <el-table-column label="权限" width="120">
              <template #default="{ row }">
                <el-tag :type="row.access_level === 'editor' ? 'success' : 'info'">
                  {{ row.access_level === 'editor' ? '可编辑' : '只读' }}
                </el-tag>
              </template>
            </el-table-column>
          </el-table>
          <el-empty v-else description="暂无共享成员" />
        </div>
      </el-tab-pane>
    </el-tabs>

    <!-- Rollback confirmation -->
    <el-dialog v-model="rollbackDialog" title="确认回滚" width="420px">
      <p>确定要回滚到版本 {{ rollbackTarget?.commit_no }} 吗？回滚会创建一个新的提交，不会删除历史记录。</p>
      <template #footer>
        <el-button @click="rollbackDialog = false">取消</el-button>
        <el-button type="warning" :loading="rolling" @click="doRollback">确认回滚</el-button>
      </template>
    </el-dialog>

    <!-- Diff viewer dialog -->
    <el-dialog v-model="diffDialog" title="版本差异" width="80%" top="5vh">
      <div v-if="diffLoading" class="text-center py-8 text-[var(--color-text-secondary)]">加载差异中...</div>
      <div v-else-if="diffError" class="text-center py-8 text-red-500">{{ diffError }}</div>
      <pre v-else-if="diffText" class="text-sm font-mono bg-gray-900 text-gray-100 p-4 rounded-lg overflow-auto max-h-[70vh]" v-text="diffText" />
      <template #footer>
        <el-button @click="diffDialog = false">关闭</el-button>
      </template>
    </el-dialog>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage, type UploadFile } from 'element-plus'
import AppShell from '@/components/AppShell.vue'
import { renderMarkdown } from '@/markdown'
import {
  addMember, commitDocument, getCommitDiff, getDocument, getDraft, getProject,
  listCommits, listFiles, listMembers, rollbackCommit, saveDraft, uploadFile,
  type Commit, type Project, type ProjectFile, type ProjectMember,
} from '@/api'

const route = useRoute()
const projectId = computed(() => route.params.projectId as string)
const project = ref<Project | null>(null)
const head = ref<Commit | null>(null)
const markdown = ref('')
const commitMessage = ref('')
const commits = ref<Commit[]>([])
const files = ref<ProjectFile[]>([])
const members = ref<ProjectMember[]>([])
const tab = ref('document')
const draftState = ref('')
const saveTimer = ref<number | undefined>()
const committing = ref(false)
const memberUserId = ref('')
const memberAccess = ref('viewer')
const editorRef = ref<HTMLTextAreaElement | null>(null)
const rollbackDialog = ref(false)
const rollbackTarget = ref<Commit | null>(null)
const rolling = ref(false)
const diffDialog = ref(false)
const diffText = ref('')
const diffLoading = ref(false)
const diffError = ref('')
const renderedMarkdown = computed(() => renderMarkdown(markdown.value))

onMounted(load)

async function load() {
  project.value = await getProject(projectId.value)
  head.value = await getDocument(projectId.value)
  markdown.value = head.value.content_markdown || ''
  const draft = await getDraft(projectId.value)
  if ('dirty' in draft && draft.dirty && draft.base_commit_id === head.value.id) {
    markdown.value = draft.content_markdown
    draftState.value = '已恢复未保存的草稿'
  }
  await loadSecondary()
}

async function loadSecondary() {
  commits.value = await listCommits(projectId.value)
  files.value = await listFiles(projectId.value)
  try { members.value = await listMembers(projectId.value) } catch { members.value = [] }
}

function accessLabel(level?: string) {
  if (level === 'owner') return '负责人'
  if (level === 'editor') return '编辑'
  if (level === 'viewer') return '只读'
  return level || ''
}

// ---- Toolbar helpers ----
function insertMarkdown(before: string, after: string) {
  const el = editorRef.value
  if (!el) return
  const start = el.selectionStart
  const end = el.selectionEnd
  const selected = markdown.value.substring(start, end)
  markdown.value = markdown.value.substring(0, start) + before + selected + after + markdown.value.substring(end)
  queueSave()
  // Restore cursor position
  requestAnimationFrame(() => {
    el.focus()
    el.selectionStart = start + before.length
    el.selectionEnd = start + before.length + selected.length
  })
}

// ---- Draft ----
function queueSave() {
  draftState.value = '保存中…'
  window.clearTimeout(saveTimer.value)
  saveTimer.value = window.setTimeout(async () => {
    if (!head.value) return
    await saveDraft(projectId.value, { base_commit_id: head.value.id, content_markdown: markdown.value })
    draftState.value = '已保存'
    setTimeout(() => { if (draftState.value === '已保存') draftState.value = '' }, 3000)
  }, 700)
}

// ---- Commit ----
async function submitCommit() {
  if (!head.value) return
  committing.value = true
  try {
    head.value = await commitDocument(projectId.value, {
      base_commit_id: head.value.id,
      content_markdown: markdown.value,
      message: commitMessage.value || '更新文档',
    })
    commitMessage.value = ''
    draftState.value = ''
    ElMessage.success('已提交')
    await loadSecondary()
  } catch { ElMessage.error('提交失败，可能存在版本冲突') } finally { committing.value = false }
}

// ---- Rollback ----
function confirmRollback(commitId: string) {
  rollbackTarget.value = commits.value.find(c => c.id === commitId) || null
  rollbackDialog.value = true
}

async function doRollback() {
  if (!head.value || !rollbackTarget.value) return
  rolling.value = true
  try {
    head.value = await rollbackCommit(projectId.value, rollbackTarget.value.id, head.value.id)
    markdown.value = head.value.content_markdown || markdown.value
    ElMessage.success('已回滚为新版本')
    rollbackDialog.value = false
    await loadSecondary()
  } catch { ElMessage.error('回滚失败') } finally { rolling.value = false }
}

// ---- Diff ----
async function viewDiff(commit: Commit) {
  diffDialog.value = true
  diffLoading.value = true
  diffError.value = ''
  diffText.value = ''
  try {
    const result = await getCommitDiff(projectId.value, commit.id, commit.parent_commit_id || undefined)
    diffText.value = result.diff_unified || '无差异'
  } catch {
    diffError.value = '加载差异失败'
  } finally { diffLoading.value = false }
}

// ---- Files ----
async function handleFile(upload: UploadFile) {
  if (!upload.raw) return
  await uploadFile(projectId.value, upload.raw)
  ElMessage.success('文件已上传')
  files.value = await listFiles(projectId.value)
}

function fileIcon(mime: string) {
  if (mime.startsWith('image/')) return '🖼️'
  if (mime.includes('pdf')) return '📄'
  if (mime.includes('word') || mime.includes('document')) return '📝'
  if (mime.includes('sheet') || mime.includes('excel')) return '📊'
  if (mime.includes('zip') || mime.includes('gzip') || mime.includes('rar')) return '📦'
  if (mime.startsWith('text/')) return '📃'
  return '📎'
}

function formatSize(bytes: number) {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / (1024 * 1024)).toFixed(1) + ' MB'
}

function formatTime(ms: number) {
  if (!ms) return ''
  const d = new Date(ms)
  return d.toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
}

// ---- Members ----
async function submitMember() {
  if (!memberUserId.value) return
  await addMember(projectId.value, memberUserId.value, memberAccess.value)
  ElMessage.success('已添加共享')
  memberUserId.value = ''
  members.value = await listMembers(projectId.value)
}
</script>

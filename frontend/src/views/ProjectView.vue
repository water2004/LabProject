<template>
  <AppShell>
    <div class="toolbar">
      <div>
        <h1>{{ project?.name || '项目' }}</h1>
        <p>当前版本 {{ head?.commit_no || '-' }} · {{ project?.my_access_level }}</p>
      </div>
      <div>
        <el-tag v-if="draftState" :type="draftState === '已保存' ? 'success' : 'warning'">
          {{ draftState }}
        </el-tag>
        <el-button type="primary" :loading="committing" @click="submitCommit">提交更改</el-button>
      </div>
    </div>

    <el-tabs v-model="tab">
      <el-tab-pane label="文档" name="document">
        <div class="editor-grid">
          <textarea v-model="markdown" class="markdown-editor" @input="queueSave" />
          <article class="markdown-preview" v-html="renderedMarkdown" />
        </div>
      </el-tab-pane>

      <el-tab-pane label="历史" name="commits">
        <div class="panel">
          <el-table :data="commits">
            <el-table-column prop="commit_no" label="版本" width="90" />
            <el-table-column prop="message" label="提交说明" />
            <el-table-column prop="created_at" label="时间" width="180" />
            <el-table-column label="操作" width="120">
              <template #default="{ row }">
                <el-button link type="warning" @click="rollback(row.id)">回滚</el-button>
              </template>
            </el-table-column>
          </el-table>
        </div>
      </el-tab-pane>

      <el-tab-pane label="文件" name="files">
        <div class="panel">
          <el-upload :auto-upload="false" :on-change="handleFile">
            <el-button type="primary">上传文件</el-button>
          </el-upload>
          <el-table :data="files">
            <el-table-column prop="original_name" label="文件名" />
            <el-table-column prop="size_bytes" label="大小" width="120" />
            <el-table-column label="操作" width="120">
              <template #default="{ row }">
                <a :href="`/v1/projects/${projectId}/files/${row.id}/download`">下载</a>
              </template>
            </el-table-column>
          </el-table>
        </div>
      </el-tab-pane>

      <el-tab-pane label="共享" name="members">
        <div class="panel">
          <el-form inline @submit.prevent="submitMember">
            <el-form-item label="用户 ID">
              <el-input v-model="memberUserId" placeholder="usr_xxx" />
            </el-form-item>
            <el-form-item label="权限">
              <el-select v-model="memberAccess" style="width: 120px">
                <el-option label="只读" value="viewer" />
                <el-option label="可编辑" value="editor" />
              </el-select>
            </el-form-item>
            <el-button type="primary" @click="submitMember">添加</el-button>
          </el-form>
          <el-table :data="members">
            <el-table-column prop="display_name" label="用户" />
            <el-table-column prop="access_level" label="权限" width="120" />
          </el-table>
        </div>
      </el-tab-pane>
    </el-tabs>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage, type UploadFile } from 'element-plus'
import AppShell from '@/components/AppShell.vue'
import { renderMarkdown } from '@/markdown'
import {
  addMember,
  commitDocument,
  getDocument,
  getDraft,
  getProject,
  listCommits,
  listFiles,
  listMembers,
  rollbackCommit,
  saveDraft,
  uploadFile,
  type Commit,
  type Project,
  type ProjectFile,
  type ProjectMember,
} from '@/api'

const route = useRoute()
const projectId = computed(() => route.params.projectId as string)
const project = ref<Project | null>(null)
const head = ref<Commit | null>(null)
const markdown = ref('')
const commits = ref<Commit[]>([])
const files = ref<ProjectFile[]>([])
const members = ref<ProjectMember[]>([])
const tab = ref('document')
const draftState = ref('')
const saveTimer = ref<number | undefined>()
const committing = ref(false)
const memberUserId = ref('')
const memberAccess = ref('viewer')
const renderedMarkdown = computed(() => renderMarkdown(markdown.value))

onMounted(load)

async function load() {
  project.value = await getProject(projectId.value)
  head.value = await getDocument(projectId.value)
  markdown.value = head.value.content_markdown || ''
  const draft = await getDraft(projectId.value)
  if ('dirty' in draft && draft.dirty && draft.base_commit_id === head.value.id) {
    markdown.value = draft.content_markdown
    draftState.value = '已恢复草稿'
  }
  await loadSecondary()
}

async function loadSecondary() {
  commits.value = await listCommits(projectId.value)
  files.value = await listFiles(projectId.value)
  try {
    members.value = await listMembers(projectId.value)
  } catch {
    members.value = []
  }
}

function queueSave() {
  draftState.value = '保存中'
  window.clearTimeout(saveTimer.value)
  saveTimer.value = window.setTimeout(async () => {
    if (!head.value) return
    await saveDraft(projectId.value, {
      base_commit_id: head.value.id,
      content_markdown: markdown.value,
    })
    draftState.value = '已保存'
  }, 700)
}

async function submitCommit() {
  if (!head.value) return
  committing.value = true
  try {
    head.value = await commitDocument(projectId.value, {
      base_commit_id: head.value.id,
      content_markdown: markdown.value,
      message: '更新文档',
    })
    ElMessage.success('已提交')
    await loadSecondary()
  } catch {
    ElMessage.error('提交失败，可能存在版本冲突')
  } finally {
    committing.value = false
  }
}

async function rollback(commitId: string) {
  if (!head.value) return
  head.value = await rollbackCommit(projectId.value, commitId, head.value.id)
  markdown.value = head.value.content_markdown || markdown.value
  ElMessage.success('已回滚为新版本')
  await loadSecondary()
}

async function handleFile(upload: UploadFile) {
  if (!upload.raw) return
  await uploadFile(projectId.value, upload.raw)
  ElMessage.success('文件已上传')
  files.value = await listFiles(projectId.value)
}

async function submitMember() {
  await addMember(projectId.value, memberUserId.value, memberAccess.value)
  ElMessage.success('已更新共享')
  members.value = await listMembers(projectId.value)
}
</script>

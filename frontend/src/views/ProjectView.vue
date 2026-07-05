<template>
  <AppShell>
    <!-- Header -->
    <div class="mb-5">
      <button
        type="button"
        class="inline-flex items-center gap-1 text-xs text-[var(--color-text-secondary)] hover:text-[var(--color-text)] mb-3 transition-colors"
        @click="$router.push('/dashboard/projects')"
      >
        <el-icon :size="12"><ArrowLeft /></el-icon>返回项目列表
      </button>
      <div class="flex flex-col sm:flex-row sm:items-start sm:justify-between gap-3">
        <div class="min-w-0">
          <h1 class="text-2xl font-semibold tracking-tight text-[var(--color-text)] truncate">
            {{ project?.name || '项目' }}
          </h1>
          <div class="mt-1 flex items-center gap-2 flex-wrap">
            <span class="badge badge-neutral font-mono text-[11px]">v{{ head?.commit_no || '-' }}</span>
            <span class="badge badge-accent">{{ accessLabel(project?.my_access_level) }}</span>
            <span v-if="project?.status === 'archived'" class="badge badge-warning">
              <el-icon :size="10" class="mr-0.5"><Box /></el-icon>已归档
            </span>
            <span v-if="draftState" class="badge" :class="draftBadgeClass" :title="draftTooltip">
              <span class="w-1.5 h-1.5 rounded-full" :class="draftDotClass" />
              {{ draftState }}
            </span>
          </div>
          <p v-if="project?.description" class="mt-2 text-sm text-[var(--color-text-secondary)]">{{ project.description }}</p>
        </div>
        <div v-if="tab === 'document'" class="flex items-center gap-2 shrink-0">
          <el-dropdown v-if="canEditProjectMeta || canArchiveProject || canTransferOwner" trigger="click" @command="onProjectCommand">
            <el-button plain>
              <el-icon><More /></el-icon>
            </el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item
                  v-if="canEditProjectMeta"
                  command="color"
                >
                  <el-icon><Brush /></el-icon>
                  <span>更换颜色</span>
                </el-dropdown-item>
                <el-dropdown-item
                  v-if="canTransferOwner"
                  command="transfer"
                  :divided="canEditProjectMeta"
                  :disabled="project?.status === 'archived'"
                >
                  <el-icon><Switch /></el-icon>
                  <span>转让负责人</span>
                </el-dropdown-item>
                <el-dropdown-item
                  v-if="canArchiveProject && project?.status !== 'archived'"
                  command="archive"
                  divided
                >
                  <el-icon><Box /></el-icon>
                  <span>归档项目</span>
                </el-dropdown-item>
                <el-dropdown-item
                  v-if="canArchiveProject && project?.status === 'archived'"
                  command="unarchive"
                  divided
                >
                  <el-icon><FolderOpened /></el-icon>
                  <span>取消归档</span>
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
          <template v-if="mode === 'read'">
            <el-button
              :disabled="!head || !canEditDocument || project?.status === 'archived'"
              @click="enterEditMode"
            >
              <el-icon class="mr-1"><EditPen /></el-icon>{{ hasDraftOnLoad ? '继续编辑' : '编辑' }}
            </el-button>
          </template>
          <template v-else>
            <el-button
              v-if="hasChanges"
              type="warning"
              plain
              @click="discardDialog = true"
            >
              <el-icon class="mr-1"><Delete /></el-icon>放弃更改
            </el-button>
            <el-button @click="exitEditMode">
              <el-icon class="mr-1"><View /></el-icon>预览
            </el-button>
            <el-button
              type="primary"
              :loading="committing"
              :disabled="!head || !hasChanges"
              @click="commitDialog = true"
            >
              <el-icon class="mr-1"><Check /></el-icon>提交更改
            </el-button>
          </template>
        </div>
      </div>
    </div>

    <!-- Tabs -->
    <div class="mb-5">
      <PageTabs v-model="tab" :tabs="tabs" />
    </div>

    <!-- Document tab -->
    <div v-show="tab === 'document'">
      <!-- Read mode: full-width rendered preview -->
      <div v-if="mode === 'read'" class="card overflow-hidden">
        <div v-if="hasDraftOnLoad" class="px-4 py-3 border-b border-[var(--color-border)] flex items-center justify-between gap-3 flex-wrap bg-[var(--color-accent-subtle)]">
          <div class="flex items-center gap-2 text-sm text-[var(--color-text)]">
            <el-icon :size="16" class="text-[var(--color-accent)]"><InfoFilled /></el-icon>
            <span>你有一份未提交的草稿</span>
          </div>
          <div class="flex items-center gap-2">
            <el-button size="small" @click="enterEditMode">继续编辑</el-button>
            <el-button size="small" plain type="warning" @click="discardDialog = true">放弃草稿</el-button>
          </div>
        </div>
        <article
          v-if="markdown.trim()"
          class="markdown-preview p-6 sm:p-8 max-w-none"
          v-html="renderedMarkdown"
        />
        <div v-else class="py-20 px-6 text-center">
          <div class="w-14 h-14 rounded-full mx-auto flex items-center justify-center mb-3"
               style="background: var(--color-surface-hover);">
            <el-icon :size="24" class="text-[var(--color-text-tertiary)]"><Document /></el-icon>
          </div>
          <p class="text-sm text-[var(--color-text-secondary)] mb-3">该项目文档还是空的</p>
          <el-button v-if="canEditDocument" type="primary" @click="enterEditMode">开始编辑</el-button>
        </div>
      </div>

      <!-- Edit mode: split editor + preview -->
      <div v-else class="grid grid-cols-1 lg:grid-cols-2 gap-4 min-h-[600px]">
        <div class="card overflow-hidden flex flex-col relative">
          <div class="flex items-center gap-1 px-3 py-2 border-b border-[var(--color-border)] overflow-x-auto scrollbar-none">
            <button v-for="b in toolbarButtons" :key="b.title"
              type="button" :title="b.title"
              class="inline-flex items-center justify-center w-8 h-8 rounded text-[var(--color-text-secondary)] hover:text-[var(--color-text)] hover:bg-[var(--color-surface-hover)] transition-colors"
              @click="insertMarkdown(b.before, b.after)"
            >
              <component :is="b.icon" class="w-4 h-4" />
            </button>
          </div>
          <textarea
            ref="editorRef"
            v-model="markdown"
            class="flex-1 w-full resize-none p-4 font-mono text-sm leading-relaxed focus:outline-none border-0"
            :style="{ background: 'var(--color-bg)', color: 'var(--color-text)', minHeight: '500px' }"
            @input="queueSave"
            @paste="handlePaste"
            @keydown="handleEditorKeydown"
            placeholder="开始编写文档...&#10;&#10;支持拖拽或粘贴图片直接上传，Ctrl+S 立即保存"
          />
          <div v-if="uploadingPaste" class="absolute bottom-3 right-3 flex items-center gap-2 px-3 py-1.5 rounded-md text-xs bg-[var(--color-accent-subtle)] text-[var(--color-accent)]">
            <span class="w-1.5 h-1.5 rounded-full bg-[var(--color-accent)] animate-pulse"></span>
            上传粘贴的图片…
          </div>
        </div>
        <div class="card overflow-hidden flex flex-col">
          <div class="px-4 py-2 border-b border-[var(--color-border)] text-xs font-medium text-[var(--color-text-secondary)] uppercase tracking-wider">
            实时预览
          </div>
          <article
            class="markdown-preview flex-1 overflow-auto p-5"
            :style="{ minHeight: '500px' }"
            v-html="renderedMarkdown"
          />
        </div>
      </div>
    </div>

    <!-- History tab -->
    <div v-show="tab === 'commits'">
      <DiffPane
        :commits="commits"
        :selected-id="selectedCommitId"
        :selected-commit="selectedCommit"
        :head-commit-no="head?.commit_no || 0"
        :diff="currentDiff"
        :diff-loading="diffLoading"
        :has-next="commitsHasNext"
        :loading-more="commitsLoadingMore"
        @select="selectCommit"
        @rollback="confirmRollback"
        @load-more="loadMoreCommits"
      />
    </div>

    <!-- Files tab -->
    <div v-show="tab === 'files'">
      <!-- Drop zone (upload permission required) -->
      <div
        v-if="canUploadFile"
        class="mb-4 relative rounded-lg border-2 border-dashed transition-colors"
        :class="fileDragActive
          ? 'border-[var(--color-accent)] bg-[var(--color-accent-subtle)]'
          : 'border-[var(--color-border)] hover:border-[var(--color-border-strong)]'"
        @dragenter.prevent="fileDragActive = true"
        @dragover.prevent="fileDragActive = true"
        @dragleave.prevent="onFileDragLeave"
        @drop.prevent="onFileDrop"
      >
        <div class="flex flex-col items-center justify-center p-8 text-center pointer-events-none">
          <div class="w-12 h-12 rounded-full flex items-center justify-center mb-3"
               style="background: var(--color-accent-subtle); color: var(--color-accent);">
            <el-icon :size="22"><Upload /></el-icon>
          </div>
          <p class="text-sm text-[var(--color-text)] mb-1">
            {{ fileDragActive ? '松开鼠标上传' : '拖拽文件到此处上传' }}
          </p>
          <p class="text-xs text-[var(--color-text-tertiary)] mb-3">支持批量上传，单个文件最大 64 MB</p>
          <div class="pointer-events-auto">
            <el-upload
              :auto-upload="false"
              :show-file-list="false"
              :on-change="onPickerChange"
              multiple
            >
              <el-button size="small">选择文件</el-button>
            </el-upload>
          </div>
        </div>
      </div>

      <!-- In-progress uploads -->
      <div v-if="uploadQueue.length" class="mb-4 space-y-1.5">
        <div
          v-for="job in uploadQueue" :key="job.id"
          class="flex items-center gap-3 px-3 py-2 rounded-md border border-[var(--color-border)] bg-[var(--color-surface)] text-sm"
        >
          <div class="shrink-0">
            <el-icon v-if="job.status === 'done'" :size="14" class="text-[var(--color-success)]"><Check /></el-icon>
            <el-icon v-else-if="job.status === 'error'" :size="14" class="text-[var(--color-danger)]"><Close /></el-icon>
            <span v-else class="w-2 h-2 rounded-full inline-block bg-[var(--color-accent)] animate-pulse" />
          </div>
          <span class="flex-1 min-w-0 truncate text-[var(--color-text)]">{{ job.name }}</span>
          <span class="text-xs text-[var(--color-text-tertiary)] shrink-0">
            <template v-if="job.status === 'done'">已完成</template>
            <template v-else-if="job.status === 'error'">失败</template>
            <template v-else>上传中…</template>
          </span>
        </div>
      </div>

      <div v-if="files.length" class="grid gap-3 grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
        <button
          v-for="f in files" :key="f.id"
          type="button"
          class="card p-4 flex items-start gap-3 text-left hover:shadow-md hover:border-[var(--color-border-strong)] transition-all focus:outline-none focus-visible:ring-2 focus-visible:ring-[var(--color-accent)]"
          @click="previewFileRecord = f"
        >
          <div class="shrink-0 w-10 h-10 rounded-md flex items-center justify-center text-lg"
               :style="{ background: fileIconBg(f.mime_type), color: fileIconColor(f.mime_type) }">
            <el-icon :size="20">
              <component :is="fileIconComp(f.mime_type)" />
            </el-icon>
          </div>
          <div class="min-w-0 flex-1">
            <div class="text-sm font-medium text-[var(--color-text)] truncate">{{ f.original_name }}</div>
            <div class="text-xs text-[var(--color-text-tertiary)] mt-1">
              {{ formatSize(f.size_bytes) }} · {{ relativeTime(f.created_at) }}
            </div>
          </div>
        </button>
      </div>
      <div v-else-if="!uploadQueue.length" class="text-center text-sm text-[var(--color-text-tertiary)] py-8">
        暂无文件
      </div>

      <LoadMore
        v-if="files.length > 0"
        :has-next="filesHasNext"
        :loading="filesLoadingMore"
        @load="loadMoreFiles"
      />
    </div>

    <!-- Members tab -->
    <div v-show="tab === 'members'">
      <div v-if="canManageMembers" class="card p-4 mb-4">
        <div class="flex items-end gap-3 flex-wrap">
          <div class="flex-1 min-w-[240px]">
            <label class="text-xs text-[var(--color-text-secondary)] mb-1 block">添加成员</label>
            <UserSearchSelect
              v-model="pickedNewMember"
              :exclude-user-ids="excludedForMemberSearch"
              placeholder="输入姓名或邮箱搜索用户"
              class="w-full"
              @select="onPickNewMember"
            />
          </div>
          <div>
            <label class="text-xs text-[var(--color-text-secondary)] mb-1 block">权限</label>
            <el-select v-model="memberAccess" class="!w-32">
              <el-option label="只读" value="viewer" />
              <el-option label="可编辑" value="editor" />
            </el-select>
          </div>
          <el-button type="primary" :disabled="!pickedNewMember" @click="submitMember">
            <el-icon class="mr-1"><Plus /></el-icon>添加
          </el-button>
        </div>
      </div>
      <div v-else class="card p-4 mb-4 text-sm text-[var(--color-text-secondary)]">
        仅负责人和管理员可以管理成员。
      </div>

      <!-- Owner row is shown separately so the transfer action lives close
           to them and their role is obvious in the list. -->
      <div v-if="project" class="space-y-2">
        <div class="card p-4 flex items-center gap-3">
          <Avatar :name="project.owner_display_name" :seed="project.owner_subject_id || project.owner_user_id" :src="project.owner_avatar_url" :size="36" />
          <div class="flex-1 min-w-0">
            <div class="text-sm font-medium text-[var(--color-text)] truncate">
              {{ project.owner_display_name }}
              <span v-if="project.owner_user_id === currentUserId" class="text-xs text-[var(--color-text-tertiary)] ml-1">(我)</span>
            </div>
            <div class="text-xs text-[var(--color-text-tertiary)] mt-0.5">负责人</div>
          </div>
          <span class="badge badge-accent">负责人</span>
          <el-button
            v-if="canTransferOwner"
            plain
            size="small"
            @click="openTransferDialog"
          >
            <el-icon class="mr-1"><Switch /></el-icon>转让
          </el-button>
        </div>
        <div v-for="m in members" :key="m.subject_id"
             class="card p-4 flex items-center gap-3">
          <Avatar :name="m.display_name" :seed="m.subject_id" :src="m.avatar_url" :size="36" />
          <div class="flex-1 min-w-0">
            <div class="text-sm font-medium text-[var(--color-text)] truncate">
              {{ m.display_name }}
              <span v-if="m.user_id === currentUserId" class="text-xs text-[var(--color-text-tertiary)] ml-1">(我)</span>
            </div>
            <div class="text-xs text-[var(--color-text-tertiary)] mt-0.5">
              添加于 {{ formatDate(m.created_at) }}
            </div>
          </div>
          <template v-if="canManageMembers">
            <el-select
              :model-value="m.access_level"
              class="!w-28"
              @update:model-value="(v: string) => changeMemberAccess(m, v as 'viewer' | 'editor')"
            >
              <el-option label="只读" value="viewer" />
              <el-option label="可编辑" value="editor" />
            </el-select>
            <el-button
              plain
              size="small"
              type="danger"
              @click="revokeMemberRow(m)"
            >
              <el-icon><Delete /></el-icon>
            </el-button>
          </template>
          <span v-else class="badge" :class="m.access_level === 'editor' ? 'badge-success' : 'badge-neutral'">
            {{ m.access_level === 'editor' ? '可编辑' : '只读' }}
          </span>
        </div>
        <div v-if="!members.length" class="card p-8 text-center text-sm text-[var(--color-text-tertiary)]">
          暂无其他成员
        </div>
      </div>
    </div>

    <!-- Commit dialog -->
    <el-dialog v-model="commitDialog" title="提交更改" width="480px">
      <el-form label-position="top">
        <el-form-item label="提交说明">
          <el-input
            v-model="commitMessage"
            type="textarea" :rows="3"
            placeholder="简要描述本次改动，例如：更新实验条件"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="commitDialog = false">取消</el-button>
        <el-button type="primary" :loading="committing" @click="submitCommit">提交</el-button>
      </template>
    </el-dialog>

    <!-- Discard draft confirmation -->
    <el-dialog v-model="discardDialog" title="放弃未保存的更改" width="440px">
      <div class="text-sm text-[var(--color-text)]">
        <p>确认放弃当前所有未提交的更改？</p>
        <p class="mt-3 text-[var(--color-text-secondary)]">
          文档会恢复到 <span class="badge badge-neutral font-mono text-[11px]">v{{ head?.commit_no || '-' }}</span> 的内容，草稿会从服务器删除，此操作不可撤销。
        </p>
      </div>
      <template #footer>
        <el-button @click="discardDialog = false">取消</el-button>
        <el-button type="warning" :loading="discarding" @click="doDiscardDraft">放弃更改</el-button>
      </template>
    </el-dialog>

    <!-- Rollback confirmation -->
    <el-dialog v-model="rollbackDialog" title="确认回滚" width="440px">
      <div class="text-sm text-[var(--color-text)]">
        <p>确认回滚到 <span class="badge badge-accent font-mono">v{{ rollbackTarget?.commit_no }}</span> ？</p>
        <p class="mt-3 text-[var(--color-text-secondary)]">
          回滚会基于该版本内容创建一个新的提交，不会删除任何历史记录。
        </p>
      </div>
      <template #footer>
        <el-button @click="rollbackDialog = false">取消</el-button>
        <el-button type="warning" :loading="rolling" @click="doRollback">确认回滚</el-button>
      </template>
    </el-dialog>

    <!-- Transfer ownership dialog -->
    <el-dialog v-model="transferDialog" title="转让项目负责人" width="520px" @closed="resetTransferForm">
      <div class="text-sm text-[var(--color-text)] mb-4">
        <p>把负责人身份交给另一位用户。转让后：</p>
        <ul class="list-disc pl-5 mt-2 text-[var(--color-text-secondary)] space-y-1">
          <li>对方将拥有你现有的全部负责人权限（归档、共享、转让、删除）</li>
          <li>你的操作将受你的角色权限限制</li>
        </ul>
      </div>
      <el-form label-position="top">
        <el-form-item label="新负责人">
          <UserSearchSelect
            v-model="transferPickedUser"
            :exclude-user-ids="excludedForTransferSearch"
            placeholder="搜索用户"
            class="w-full"
          />
          <div class="mt-1 text-xs text-[var(--color-text-tertiary)]">
            仅可选择拥有项目负责人角色或管理员的用户
          </div>
        </el-form-item>
        <el-form-item v-if="isCurrentUserOwner">
          <el-checkbox v-model="transferKeepAsEditor">
            保留我作为该项目的编辑
          </el-checkbox>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="transferDialog = false">取消</el-button>
        <el-button
          type="warning"
          :loading="transferring"
          :disabled="!transferPickedUser"
          @click="doTransfer"
        >
          确认转让
        </el-button>
      </template>
    </el-dialog>

    <!-- Color picker dialog -->
    <el-dialog v-model="colorDialog" title="卡片颜色" width="400px">
      <p class="text-sm text-[var(--color-text-secondary)] mb-4">选择项目卡片顶部的强调色条</p>
      <div class="grid grid-cols-4 gap-3">
        <button
          v-for="opt in PROJECT_COLORS"
          :key="opt.key"
          type="button"
          class="group flex flex-col items-center gap-2 rounded-lg p-2 transition-colors"
          :class="pickedColor === opt.key ? 'bg-[var(--color-accent-subtle)]' : 'hover:bg-[var(--color-surface-hover)]'"
          @click="pickedColor = opt.key"
        >
          <span class="h-8 w-full rounded-md" :style="{ background: opt.gradient }" />
          <span class="text-xs" :class="pickedColor === opt.key ? 'text-[var(--color-accent)] font-medium' : 'text-[var(--color-text-secondary)]'">
            {{ opt.label }}
          </span>
        </button>
      </div>
      <button
        type="button"
        class="mt-4 text-xs text-[var(--color-text-tertiary)] hover:text-[var(--color-text)]"
        @click="pickedColor = ''"
      >
        恢复自动配色
      </button>
      <template #footer>
        <el-button @click="colorDialog = false">取消</el-button>
        <el-button type="primary" :loading="savingColor" @click="saveColor">保存</el-button>
      </template>
    </el-dialog>

    <!-- File preview -->
    <FilePreview :file="previewFileRecord" :project-id="projectId" @close="previewFileRecord = null" />
  </AppShell>
</template>

<script setup lang="ts">
import { computed, markRaw, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage, type UploadFile } from 'element-plus'
import {
  ArrowLeft, Check, Close, Upload, Plus, Delete, View, InfoFilled, Box, FolderOpened,
  EditPen, MagicStick, List, ChatDotRound, Link, Picture, More, Files, Document, Switch, Brush,
} from '@element-plus/icons-vue'
import AppShell from '@/components/AppShell.vue'
import PageTabs from '@/components/layout/PageTabs.vue'
import DiffPane from '@/components/project/DiffPane.vue'
import FilePreview from '@/components/project/FilePreview.vue'
import Avatar from '@/components/common/Avatar.vue'
import UserSearchSelect from '@/components/common/UserSearchSelect.vue'
import { renderMarkdown } from '@/markdown'
import {
  addMember, commitDocument, discardDraft, getCommitDiff, getDocument, getDraft, getProject,
  listCommits, listFiles, listMembers, revokeMember, rollbackCommit, saveDraft, transferProjectOwner,
  updateMember, updateProjectColor, updateProjectStatus, uploadFile,
  type Commit, type Project, type ProjectFile, type ProjectMember, type UserSummary,
} from '@/api'
import { useSession } from '@/session'
import { PROJECT_COLORS } from '@/util/projectColor'

const route = useRoute()
const projectId = computed(() => route.params.projectId as string)
const project = ref<Project | null>(null)
const head = ref<Commit | null>(null)
const markdown = ref('')
const originalMarkdown = ref('')
const commitMessage = ref('')
const commits = ref<Commit[]>([])
const commitsCursor = ref('')
const commitsHasNext = ref(false)
const commitsLoadingMore = ref(false)
const COMMITS_PAGE_SIZE = 30

const files = ref<ProjectFile[]>([])
const filesCursor = ref('')
const filesHasNext = ref(false)
const filesLoadingMore = ref(false)
const FILES_PAGE_SIZE = 30
const fileDragActive = ref(false)
const uploadQueue = ref<{ id: number; name: string; status: 'uploading' | 'done' | 'error' }[]>([])
const members = ref<ProjectMember[]>([])
const tab = ref('document')
const mode = ref<'read' | 'edit'>('read')
const hasDraftOnLoad = ref(false) // whether the initial load found a server draft
const discardDialog = ref(false)
const discarding = ref(false)
const draftState = ref('')
const draftSavedAt = ref<number | null>(null)
const saveTimer = ref<number | undefined>()
const savingInFlight = ref(false)
const uploadingPaste = ref(false)
const committing = ref(false)
const commitDialog = ref(false)
const pickedNewMember = ref<UserSummary | null>(null)
const memberAccess = ref<'viewer' | 'editor'>('viewer')

// Transfer-owner dialog state.
const transferDialog = ref(false)
const transferPickedUser = ref<UserSummary | null>(null)
const transferKeepAsEditor = ref(true)
const transferring = ref(false)

// Color-picker dialog state.
const colorDialog = ref(false)
const pickedColor = ref('')
const savingColor = ref(false)

const session = useSession()
const currentUserId = computed(() => session.currentUser.value?.id ?? '')
const editorRef = ref<HTMLTextAreaElement | null>(null)

const rollbackDialog = ref(false)
const rollbackTarget = ref<Commit | null>(null)
const rolling = ref(false)

const previewFileRecord = ref<ProjectFile | null>(null)

const selectedCommitId = ref<string | null>(null)
const currentDiff = ref<any>(null)
const diffLoading = ref(false)

const renderedMarkdown = computed(() => renderMarkdown(markdown.value))
const hasChanges = computed(() => markdown.value !== originalMarkdown.value)
const canEditDocument = computed(() => {
  if (project.value?.status === 'archived') return false
  const level = project.value?.my_access_level
  // Admin sees my_access_level === 'admin' when they have project.read.any,
  // which is granted alongside project_document.update.any on the admin role.
  return level === 'owner' || level === 'editor' || level === 'admin'
})
// Same rule for file uploads — viewers can only download.
const canUploadFile = computed(() => canEditDocument.value)
const canArchiveProject = computed(() => {
  const level = project.value?.my_access_level
  return level === 'owner' || level === 'admin'
})
// Editable metadata (color etc.) — owner or admin, and not while archived.
const canEditProjectMeta = computed(() => {
  if (!project.value || project.value.status === 'archived') return false
  const level = project.value.my_access_level
  return level === 'owner' || level === 'admin'
})
// Owner + admin can grant/revoke/change; editors and viewers can only see the list.
const canManageMembers = computed(() => {
  const level = project.value?.my_access_level
  return level === 'owner' || level === 'admin'
})
// Only the owner themselves or an admin (with .transfer.any) can hand over
// the project. Archived projects can't be transferred without unarchiving first.
const canTransferOwner = computed(() => {
  if (!project.value || project.value.status === 'archived') return false
  const level = project.value.my_access_level
  return level === 'owner' || level === 'admin'
})
const isCurrentUserOwner = computed(() => {
  return project.value?.owner_user_id === currentUserId.value
})

// User-search dropdowns need to hide people who can't sensibly be picked:
// yourself, the current owner, and existing members (for the add-member picker).
const excludedForMemberSearch = computed(() => {
  const ids = new Set<string>()
  if (currentUserId.value) ids.add(currentUserId.value)
  if (project.value?.owner_user_id) ids.add(project.value.owner_user_id)
  for (const m of members.value) if (m.user_id) ids.add(m.user_id)
  return [...ids]
})
// Transfer picker only excludes the current owner. Existing members
// (viewer/editor) are valid transfer targets — they become owner and their
// prior member row is retired server-side.
const excludedForTransferSearch = computed(() => {
  const ids = new Set<string>()
  if (project.value?.owner_user_id) ids.add(project.value.owner_user_id)
  return [...ids]
})

const draftBadgeClass = computed(() => {
  if (draftState.value.startsWith('已保存')) return 'badge-success'
  if (draftState.value.includes('保存中')) return 'badge-accent'
  if (draftState.value.includes('未保存') || draftState.value.includes('失败')) return 'badge-warning'
  return 'badge-neutral'
})
const draftDotClass = computed(() => {
  if (draftState.value.startsWith('已保存')) return 'bg-[var(--color-success)]'
  if (draftState.value.includes('保存中')) return 'bg-[var(--color-accent)] animate-pulse'
  if (draftState.value.includes('失败')) return 'bg-[var(--color-danger)]'
  return 'bg-[var(--color-text-tertiary)]'
})
const draftTooltip = computed(() => {
  if (!draftSavedAt.value) return ''
  return `最近保存：${new Date(draftSavedAt.value).toLocaleString('zh-CN')}`
})

const selectedCommit = computed(() =>
  commits.value.find((c) => c.id === selectedCommitId.value) || null,
)

const tabs = [
  { label: '文档', value: 'document', icon: markRaw(EditPen) },
  { label: '历史', value: 'commits', icon: markRaw(More) },
  { label: '文件', value: 'files', icon: markRaw(Files) },
  { label: '共享', value: 'members', icon: markRaw(Document) },
]

const toolbarButtons = [
  { title: '粗体', before: '**', after: '**', icon: markRaw(EditPen) },
  { title: '斜体', before: '*', after: '*', icon: markRaw(MagicStick) },
  { title: '标题', before: '### ', after: '', icon: markRaw(Document) },
  { title: '列表', before: '- ', after: '', icon: markRaw(List) },
  { title: '引用', before: '> ', after: '', icon: markRaw(ChatDotRound) },
  { title: '链接', before: '[', after: '](url)', icon: markRaw(Link) },
  { title: '图片', before: '![](', after: ')', icon: markRaw(Picture) },
]

onMounted(load)

// Reload diff when selection changes.
watch(selectedCommitId, async (id) => {
  if (!id) { currentDiff.value = null; return }
  await loadDiff(id)
})

async function load() {
  project.value = await getProject(projectId.value)
  head.value = await getDocument(projectId.value)
  const initial = head.value.content_markdown || ''
  markdown.value = initial
  originalMarkdown.value = initial
  hasDraftOnLoad.value = false
  const draft = await getDraft(projectId.value)
  if ('dirty' in draft && draft.base_commit_id === head.value.id && draft.content_hash) {
    // Server-side draft exists.
    if (draft.content_markdown !== initial) {
      markdown.value = draft.content_markdown
      draftState.value = '已恢复远端草稿'
      hasDraftOnLoad.value = true
    } else {
      draftState.value = '已保存'
    }
    draftSavedAt.value = draft.autosaved_at || null
  }
  await loadSecondary()
}

async function loadSecondary() {
  await Promise.all([
    reloadCommits(),
    reloadFiles(),
  ])
  try { members.value = await listMembers(projectId.value) } catch { members.value = [] }
}

async function reloadCommits() {
  const page = await listCommits(projectId.value, { limit: COMMITS_PAGE_SIZE })
  commits.value = page.items
  commitsCursor.value = page.next_cursor
  commitsHasNext.value = page.has_next
  if (commits.value.length && !selectedCommitId.value) {
    selectedCommitId.value = commits.value[0].id
  }
}

async function loadMoreCommits() {
  if (!commitsHasNext.value || commitsLoadingMore.value) return
  commitsLoadingMore.value = true
  try {
    const page = await listCommits(projectId.value, {
      limit: COMMITS_PAGE_SIZE,
      cursor: commitsCursor.value,
    })
    commits.value = [...commits.value, ...page.items]
    commitsCursor.value = page.next_cursor
    commitsHasNext.value = page.has_next
  } finally {
    commitsLoadingMore.value = false
  }
}

async function reloadFiles() {
  const page = await listFiles(projectId.value, { limit: FILES_PAGE_SIZE })
  files.value = page.items
  filesCursor.value = page.next_cursor
  filesHasNext.value = page.has_next
}

async function loadMoreFiles() {
  if (!filesHasNext.value || filesLoadingMore.value) return
  filesLoadingMore.value = true
  try {
    const page = await listFiles(projectId.value, {
      limit: FILES_PAGE_SIZE,
      cursor: filesCursor.value,
    })
    files.value = [...files.value, ...page.items]
    filesCursor.value = page.next_cursor
    filesHasNext.value = page.has_next
  } finally {
    filesLoadingMore.value = false
  }
}

function accessLabel(level?: string) {
  const map: Record<string, string> = {
    owner: '我负责',
    editor: '可编辑',
    viewer: '只读',
    admin: '管理员',
  }
  return map[level || ''] || (level || '')
}

// Insert text at (or replacing) the current textarea selection while keeping
// the browser's native undo history intact. Direct v-model reassignment
// wipes the undo stack — execCommand doesn't. Selection changes on the
// textarea are needed so replaceTargetRange only replaces the intended span.
function insertAtSelection(text: string, selStart?: number, selEnd?: number) {
  const el = editorRef.value
  if (!el) return
  el.focus()
  if (selStart !== undefined) {
    el.selectionStart = selStart
    el.selectionEnd = selEnd ?? selStart
  }
  const ok = document.execCommand('insertText', false, text)
  if (!ok) {
    // Fallback: legacy execCommand is deprecated but still supported in every
    // major browser for textareas. If a future browser drops it we lose undo,
    // but at least the edit still lands.
    const start = el.selectionStart
    const end = el.selectionEnd
    markdown.value = markdown.value.substring(0, start) + text + markdown.value.substring(end)
    requestAnimationFrame(() => {
      el.focus()
      el.selectionStart = el.selectionEnd = start + text.length
    })
  }
  // v-model reacts to the input event dispatched by execCommand, so no manual
  // markdown.value = ... is needed here.
  queueSave()
}

function insertMarkdown(before: string, after: string) {
  const el = editorRef.value
  if (!el) return
  const start = el.selectionStart
  const end = el.selectionEnd
  const selected = markdown.value.substring(start, end)
  const combined = before + selected + after
  insertAtSelection(combined, start, end)
  // Position cursor around the original selection so continued typing feels right.
  requestAnimationFrame(() => {
    el.focus()
    el.selectionStart = start + before.length
    el.selectionEnd = start + before.length + selected.length
  })
}

function queueSave() {
  if (markdown.value === originalMarkdown.value) {
    draftState.value = ''
    return
  }
  draftState.value = '未保存'
  window.clearTimeout(saveTimer.value)
  saveTimer.value = window.setTimeout(() => { void flushSave() }, 700)
}

async function flushSave() {
  window.clearTimeout(saveTimer.value)
  saveTimer.value = undefined
  if (!head.value) return
  if (markdown.value === originalMarkdown.value) {
    draftState.value = ''
    return
  }
  if (savingInFlight.value) {
    // Another save is running; when it finishes, queueSave will retry
    // because content still differs from what was last persisted.
    return
  }
  savingInFlight.value = true
  const snapshot = markdown.value
  draftState.value = '保存中'
  try {
    const res = await saveDraft(projectId.value, {
      base_commit_id: head.value.id,
      content_markdown: snapshot,
    })
    draftSavedAt.value = res.autosaved_at || Date.now()
    // If user typed more while we were saving, kick off another save.
    if (markdown.value !== snapshot) {
      draftState.value = '未保存'
      window.setTimeout(() => { void flushSave() }, 200)
    } else {
      draftState.value = '已保存'
    }
  } catch {
    draftState.value = '保存失败，重试中'
    window.setTimeout(() => { void flushSave() }, 3000)
  } finally {
    savingInFlight.value = false
  }
}

function handleEditorKeydown(e: KeyboardEvent) {
  // Ctrl/Cmd + S — force save now
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
    e.preventDefault()
    void flushSave()
  }
}

async function handlePaste(e: ClipboardEvent) {
  const items = e.clipboardData?.items
  if (!items) return
  for (let i = 0; i < items.length; i++) {
    const item = items[i]
    if (item.kind !== 'file' || !item.type.startsWith('image/')) continue
    e.preventDefault()
    const blob = item.getAsFile()
    if (!blob) return
    await uploadPastedImage(blob)
    return
  }
}

async function uploadPastedImage(blob: File) {
  const el = editorRef.value
  if (!el) return
  const start = el.selectionStart
  const end = el.selectionEnd

  // Guess file extension from mime type.
  const ext = (blob.type.split('/')[1] || 'png').split('+')[0]
  const filename = `paste-${new Date().toISOString().replace(/[:.]/g, '-')}.${ext}`

  // Use a unique placeholder token so we can find it later even if the user
  // types elsewhere while uploading. Insert via execCommand to keep undo intact.
  const token = `⟦paste-${Math.random().toString(36).slice(2, 10)}⟧`
  const placeholder = `![上传中 ${token}](uploading)`
  insertAtSelection(placeholder, start, end)

  uploadingPaste.value = true
  try {
    const record = await uploadFile(projectId.value, blob, filename)
    // Prefer the absolute URL the backend computed (respects PUBLIC_URL config).
    // Fall back to a relative /v1 path if the backend didn't populate it.
    const link = record.download_url || `/v1/projects/${projectId.value}/files/${record.id}/download`
    const alt = record.original_name || filename
    const finalMd = `![${alt}](${link})`

    // Locate the placeholder in the current buffer and replace it via
    // execCommand so this counts as one undoable step too.
    const idx = markdown.value.indexOf(placeholder)
    if (idx >= 0) {
      insertAtSelection(finalMd, idx, idx + placeholder.length)
    } else {
      // The user may have deleted the placeholder while uploading — fall back
      // to appending at the current cursor.
      insertAtSelection(finalMd)
    }
    // Refresh files list so it shows up in the Files tab too.
    await reloadFiles()
    queueSave()
    ElMessage.success('图片已上传')
  } catch {
    const idx = markdown.value.indexOf(placeholder)
    if (idx >= 0) {
      insertAtSelection('', idx, idx + placeholder.length)
    }
    ElMessage.error('图片上传失败')
  } finally {
    uploadingPaste.value = false
  }
}

// Reload draft when user comes back to the tab (multi-device sync).
async function handleVisibility() {
  if (document.visibilityState !== 'visible') return
  if (!head.value) return
  // Don't clobber unsaved local changes.
  if (savingInFlight.value) return
  if (markdown.value !== originalMarkdown.value && draftState.value !== '已保存') return
  try {
    const draft = await getDraft(projectId.value)
    if ('dirty' in draft && draft.base_commit_id === head.value.id && draft.content_hash) {
      if (draft.content_markdown !== markdown.value) {
        markdown.value = draft.content_markdown
        draftSavedAt.value = draft.autosaved_at || null
        draftState.value = '已同步远端草稿'
      }
    }
  } catch { /* ignore transient errors */ }
}

// Warn if there are unsaved changes when the user tries to leave.
function handleBeforeUnload(e: BeforeUnloadEvent) {
  if (savingInFlight.value || draftState.value === '未保存' || draftState.value.includes('失败')) {
    e.preventDefault()
    e.returnValue = ''
  }
}

onMounted(() => {
  document.addEventListener('visibilitychange', handleVisibility)
  window.addEventListener('beforeunload', handleBeforeUnload)
})

onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', handleVisibility)
  window.removeEventListener('beforeunload', handleBeforeUnload)
  // Try one last save synchronously if there are pending changes.
  if (markdown.value !== originalMarkdown.value) {
    void flushSave()
  }
})

async function submitCommit() {
  if (!head.value) return
  // Cancel any pending debounced save — we'll write the final content
  // as part of the commit itself.
  window.clearTimeout(saveTimer.value)
  saveTimer.value = undefined
  committing.value = true
  try {
    head.value = await commitDocument(projectId.value, {
      base_commit_id: head.value.id,
      content_markdown: markdown.value,
      message: commitMessage.value || '更新文档',
    })
    originalMarkdown.value = markdown.value
    commitMessage.value = ''
    commitDialog.value = false
    draftState.value = ''
    draftSavedAt.value = null
    hasDraftOnLoad.value = false
    mode.value = 'read'
    ElMessage.success('已提交')
    await loadSecondary()
  } catch { ElMessage.error('提交失败，可能存在版本冲突') } finally { committing.value = false }
}

function enterEditMode() {
  mode.value = 'edit'
  // Focus the textarea shortly after the DOM shows it.
  requestAnimationFrame(() => editorRef.value?.focus())
}

function exitEditMode() {
  // Make sure any pending draft save has fired before switching away, so
  // read mode reflects what's actually persisted.
  void flushSave()
  mode.value = 'read'
}

async function onProjectCommand(cmd: string) {
  if (!project.value) return
  if (cmd === 'transfer') {
    openTransferDialog()
    return
  }
  if (cmd === 'color') {
    pickedColor.value = project.value.color ?? ''
    colorDialog.value = true
    return
  }
  const nextStatus = cmd === 'archive' ? 'archived' : cmd === 'unarchive' ? 'active' : ''
  if (!nextStatus) return
  try {
    await updateProjectStatus(project.value.id, nextStatus)
    project.value = { ...project.value, status: nextStatus }
    ElMessage.success(nextStatus === 'archived' ? '项目已归档' : '项目已取消归档')
    if (nextStatus === 'archived' && mode.value === 'edit') {
      // Force back to read mode — an archived project shouldn't be edited.
      mode.value = 'read'
    }
  } catch {
    ElMessage.error('操作失败')
  }
}

function openTransferDialog() {
  resetTransferForm()
  transferDialog.value = true
}

async function saveColor() {
  if (!project.value) return
  savingColor.value = true
  try {
    const updated = await updateProjectColor(project.value.id, pickedColor.value)
    project.value = updated
    colorDialog.value = false
    ElMessage.success('颜色已更新')
  } catch {
    ElMessage.error('更新失败')
  } finally {
    savingColor.value = false
  }
}

function resetTransferForm() {
  transferPickedUser.value = null
  transferKeepAsEditor.value = true
}

async function doTransfer() {
  if (!project.value || !transferPickedUser.value) return
  const picked = transferPickedUser.value
  transferring.value = true
  try {
    // Only forward the "keep as editor" flag when the acting user is the
    // outgoing owner — an admin transferring someone else's project isn't
    // the one keeping/losing access.
    const keep = isCurrentUserOwner.value && transferKeepAsEditor.value
    await transferProjectOwner(project.value.id, picked.id, keep)
    ElMessage.success('负责人已转让')
    transferDialog.value = false
    // Reload the project — my_access_level, owner fields and members all shift.
    await load()
  } catch (err: any) {
    const detail = err?.response?.data?.error || err?.message || ''
    ElMessage.error(detail ? `转让失败：${detail}` : '转让失败')
  } finally {
    transferring.value = false
  }
}

async function doDiscardDraft() {
  if (!head.value) return
  discarding.value = true
  try {
    // Cancel any pending autosave so it doesn't re-create the draft after we delete it.
    window.clearTimeout(saveTimer.value)
    saveTimer.value = undefined
    await discardDraft(projectId.value)
    markdown.value = originalMarkdown.value
    draftState.value = ''
    draftSavedAt.value = null
    hasDraftOnLoad.value = false
    discardDialog.value = false
    mode.value = 'read'
    ElMessage.success('已放弃更改')
  } catch {
    ElMessage.error('放弃更改失败')
  } finally {
    discarding.value = false
  }
}

function selectCommit(commit: Commit) {
  selectedCommitId.value = commit.id
}

async function loadDiff(commitId: string) {
  diffLoading.value = true
  try {
    const commit = commits.value.find((c) => c.id === commitId)
    currentDiff.value = await getCommitDiff(projectId.value, commitId, commit?.parent_commit_id || undefined)
  } catch {
    currentDiff.value = null
  } finally {
    diffLoading.value = false
  }
}

function confirmRollback(commit: Commit) {
  rollbackTarget.value = commit
  rollbackDialog.value = true
}

async function doRollback() {
  if (!head.value || !rollbackTarget.value) return
  rolling.value = true
  try {
    head.value = await rollbackCommit(projectId.value, rollbackTarget.value.id, head.value.id)
    const content = head.value.content_markdown || markdown.value
    markdown.value = content
    originalMarkdown.value = content
    draftState.value = ''
    hasDraftOnLoad.value = false
    ElMessage.success('已回滚为新版本')
    rollbackDialog.value = false
    selectedCommitId.value = null
    await loadSecondary()
    tab.value = 'document'
    mode.value = 'read'
  } catch { ElMessage.error('回滚失败') } finally { rolling.value = false }
}

// ---- File upload (drag/drop + picker) ----

// Called by el-upload's picker; upload fires once per selected file.
async function onPickerChange(upload: UploadFile) {
  if (upload.raw) await uploadOne(upload.raw)
}

async function onFileDrop(e: DragEvent) {
  fileDragActive.value = false
  const list = e.dataTransfer?.files
  if (!list || list.length === 0) return
  // Sequential uploads keep progress readable and avoid slamming the server.
  for (const file of Array.from(list)) {
    await uploadOne(file)
  }
}

function onFileDragLeave(e: DragEvent) {
  // dragleave fires when moving between children too; only clear the state
  // when we've truly left the drop zone.
  const related = e.relatedTarget as Node | null
  if (!related || !(e.currentTarget as Node).contains(related)) {
    fileDragActive.value = false
  }
}

interface UploadJob {
  id: number
  name: string
  status: 'uploading' | 'done' | 'error'
}
let uploadJobId = 0

async function uploadOne(file: File) {
  const job: UploadJob = {
    id: ++uploadJobId,
    name: file.name,
    status: 'uploading',
  }
  uploadQueue.value.push(job)
  try {
    await uploadFile(projectId.value, file)
    job.status = 'done'
  } catch {
    job.status = 'error'
    ElMessage.error(`${file.name} 上传失败`)
    // Leave failed jobs visible longer so the user actually notices.
    setTimeout(() => removeJob(job.id), 6000)
    return
  }
  // Refresh the grid so the newly uploaded file appears immediately.
  await reloadFiles()
  setTimeout(() => removeJob(job.id), 2000)
}

function removeJob(id: number) {
  uploadQueue.value = uploadQueue.value.filter((j) => j.id !== id)
}

function onPickNewMember(_user: UserSummary) {
  // Reserved for future default-access nudges; today just a hook so callers
  // can react to the selection if we want to auto-focus the Add button.
}

async function submitMember() {
  const picked = pickedNewMember.value
  if (!picked) return
  try {
    await addMember(projectId.value, picked.id, memberAccess.value)
    ElMessage.success(`已添加 ${picked.display_name}`)
    pickedNewMember.value = null
    members.value = await listMembers(projectId.value)
  } catch (err: any) {
    const detail = err?.response?.data?.error || ''
    ElMessage.error(detail ? `添加失败：${detail}` : '添加失败')
  }
}

async function changeMemberAccess(m: ProjectMember, level: 'viewer' | 'editor') {
  if (m.access_level === level) return
  try {
    await updateMember(projectId.value, m.subject_id, level)
    // Optimistic local update — cheaper than a round-trip refetch just for
    // one row, and the badge/select need the new value immediately.
    m.access_level = level
    ElMessage.success(`已更新为${level === 'editor' ? '可编辑' : '只读'}`)
  } catch {
    ElMessage.error('更新失败')
    // Refetch to resync the row that just flickered.
    members.value = await listMembers(projectId.value)
  }
}

async function revokeMemberRow(m: ProjectMember) {
  try {
    await revokeMember(projectId.value, m.subject_id)
    members.value = members.value.filter((x) => x.subject_id !== m.subject_id)
    ElMessage.success(`已移除 ${m.display_name}`)
  } catch {
    ElMessage.error('移除失败')
  }
}

function formatDate(ms: number) {
  if (!ms) return ''
  return new Date(ms).toLocaleDateString('zh-CN')
}

function fileIconComp(mime: string) {
  if (mime.startsWith('image/')) return Picture
  return Document
}
function fileIconBg(mime: string) {
  if (mime.startsWith('image/')) return 'var(--color-success-subtle)'
  if (mime.includes('pdf')) return 'var(--color-danger-subtle)'
  if (mime.includes('zip') || mime.includes('gzip')) return 'var(--color-warning-subtle)'
  return 'var(--color-accent-subtle)'
}
function fileIconColor(mime: string) {
  if (mime.startsWith('image/')) return 'var(--color-success)'
  if (mime.includes('pdf')) return 'var(--color-danger)'
  if (mime.includes('zip') || mime.includes('gzip')) return 'var(--color-warning)'
  return 'var(--color-accent)'
}

function formatSize(bytes: number) {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / (1024 * 1024)).toFixed(1) + ' MB'
}

function relativeTime(ms: number) {
  if (!ms) return ''
  const diff = Date.now() - ms
  const sec = Math.floor(diff / 1000)
  if (sec < 60) return '刚刚'
  const min = Math.floor(sec / 60)
  if (min < 60) return `${min} 分钟前`
  const hour = Math.floor(min / 60)
  if (hour < 24) return `${hour} 小时前`
  return `${Math.floor(hour / 24)} 天前`
}
</script>

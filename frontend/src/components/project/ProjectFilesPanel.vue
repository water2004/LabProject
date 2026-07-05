<template>
  <div>
    <div
      v-if="canUpload"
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
        <div
          class="w-12 h-12 rounded-full flex items-center justify-center mb-3"
          style="background: var(--color-accent-subtle); color: var(--color-accent);"
        >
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

    <div v-if="uploadQueue.length" class="mb-4 space-y-1.5">
      <div
        v-for="job in uploadQueue"
        :key="job.id"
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
          <template v-else>上传中...</template>
        </span>
      </div>
    </div>

    <div v-if="files.length" class="grid gap-3 grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
      <button
        v-for="file in files"
        :key="file.id"
        type="button"
        class="card p-4 flex items-start gap-3 text-left hover:shadow-md hover:border-[var(--color-border-strong)] transition-all focus:outline-none focus-visible:ring-2 focus-visible:ring-[var(--color-accent)]"
        @click="emit('preview', file)"
      >
        <div
          class="shrink-0 w-10 h-10 rounded-md flex items-center justify-center text-lg"
          :style="{ background: fileIconBg(file.mime_type), color: fileIconColor(file.mime_type) }"
        >
          <el-icon :size="20">
            <component :is="fileIconComp(file.mime_type)" />
          </el-icon>
        </div>
        <div class="min-w-0 flex-1">
          <div class="text-sm font-medium text-[var(--color-text)] truncate">{{ file.original_name }}</div>
          <div class="text-xs text-[var(--color-text-tertiary)] mt-1">
            {{ formatSize(file.size_bytes) }} · {{ relativeTime(file.created_at) }}
          </div>
        </div>
      </button>
    </div>

    <div v-else-if="!uploadQueue.length" class="text-center text-sm text-[var(--color-text-tertiary)] py-8">
      暂无文件
    </div>

    <LoadMore
      v-if="files.length > 0"
      :has-next="hasNext"
      :loading="loadingMore"
      @load="emit('load-more')"
    />
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import type { UploadFile } from 'element-plus'
import { Check, Close, Document, Picture, Upload } from '@element-plus/icons-vue'
import LoadMore from '@/components/common/LoadMore.vue'
import type { ProjectFile } from '@/api'

interface UploadJob {
  id: number
  name: string
  status: 'uploading' | 'done' | 'error'
}

defineProps<{
  canUpload: boolean
  files: ProjectFile[]
  uploadQueue: UploadJob[]
  hasNext: boolean
  loadingMore: boolean
}>()

const emit = defineEmits<{
  (event: 'upload-files', files: File[]): void
  (event: 'preview', file: ProjectFile): void
  (event: 'load-more'): void
}>()

const fileDragActive = ref(false)

function onPickerChange(upload: UploadFile) {
  if (upload.raw) emit('upload-files', [upload.raw])
}

function onFileDrop(e: DragEvent) {
  fileDragActive.value = false
  const list = e.dataTransfer?.files
  if (!list || list.length === 0) return
  emit('upload-files', Array.from(list))
}

function onFileDragLeave(e: DragEvent) {
  const related = e.relatedTarget as Node | null
  if (!related || !(e.currentTarget as Node).contains(related)) {
    fileDragActive.value = false
  }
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
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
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

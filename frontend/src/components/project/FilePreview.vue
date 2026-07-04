<template>
  <el-dialog
    v-model="visible"
    :title="file?.original_name || '文件预览'"
    :width="dialogWidth"
    top="5vh"
    destroy-on-close
    align-center
  >
    <div v-if="file" class="space-y-4">
      <!-- Meta bar -->
      <div class="flex items-center gap-2 text-xs text-[var(--color-text-secondary)] flex-wrap">
        <span class="badge badge-neutral">{{ file.mime_type || '未知类型' }}</span>
        <span>{{ formatSize(file.size_bytes) }}</span>
        <span>·</span>
        <span>{{ formatTime(file.created_at) }}</span>
      </div>

      <!-- Preview body -->
      <div class="border border-[var(--color-border)] rounded-lg overflow-hidden bg-[var(--color-bg-subtle)]">
        <div v-if="previewKind === 'image'" class="flex items-center justify-center p-4 min-h-[240px]">
          <img
            :src="downloadUrl"
            :alt="file.original_name"
            class="max-w-full max-h-[60vh] object-contain rounded"
            @error="imageError = true"
          />
          <div v-if="imageError" class="absolute text-sm text-[var(--color-danger)]">图片加载失败</div>
        </div>

        <video
          v-else-if="previewKind === 'video'"
          :src="downloadUrl"
          controls
          class="w-full max-h-[60vh] bg-black"
        />

        <div v-else-if="previewKind === 'audio'" class="p-6 flex items-center justify-center">
          <audio :src="downloadUrl" controls class="w-full max-w-lg" />
        </div>

        <iframe
          v-else-if="previewKind === 'pdf'"
          :src="downloadUrl"
          class="w-full h-[60vh] border-0"
        />

        <div v-else-if="previewKind === 'text'" class="max-h-[60vh] overflow-auto">
          <div v-if="textLoading" class="p-6 text-center text-sm text-[var(--color-text-secondary)]">
            加载中…
          </div>
          <div v-else-if="textError" class="p-6 text-center text-sm text-[var(--color-danger)]">
            {{ textError }}
          </div>
          <pre v-else class="p-4 text-xs whitespace-pre-wrap font-mono text-[var(--color-text)]"
               style="word-break: break-word;">{{ textContent || '(空文件)' }}</pre>
        </div>

        <div v-else class="py-16 px-6 text-center">
          <div class="w-16 h-16 rounded-full mx-auto flex items-center justify-center mb-3"
               style="background: var(--color-surface-hover);">
            <el-icon :size="28" class="text-[var(--color-text-tertiary)]">
              <component :is="fallbackIcon" />
            </el-icon>
          </div>
          <p class="text-sm text-[var(--color-text)] mb-1">该文件类型不支持在线预览</p>
          <p class="text-xs text-[var(--color-text-tertiary)]">你可以下载到本地后查看</p>
        </div>
      </div>

      <!-- URL display -->
      <div class="flex items-center gap-2 p-3 rounded-md bg-[var(--color-bg-subtle)] border border-[var(--color-border)]">
        <el-icon :size="14" class="text-[var(--color-text-tertiary)] shrink-0"><Link /></el-icon>
        <code class="flex-1 text-xs text-[var(--color-text-secondary)] font-mono truncate" :title="downloadUrl">{{ downloadUrl }}</code>
      </div>
    </div>

    <template #footer>
      <div class="flex flex-wrap justify-end gap-2">
        <el-button @click="copyText(downloadUrl, '链接')">
          <el-icon class="mr-1"><Link /></el-icon>复制链接
        </el-button>
        <el-button @click="copyText(markdownSnippet, 'Markdown')">
          <el-icon class="mr-1"><Document /></el-icon>复制 Markdown
        </el-button>
        <el-button type="primary" @click="download">
          <el-icon class="mr-1"><Download /></el-icon>下载
        </el-button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Link, Document, Download, Picture, VideoCamera, Headset, Files } from '@element-plus/icons-vue'
import type { ProjectFile } from '@/api'

type PreviewKind = 'image' | 'video' | 'audio' | 'pdf' | 'text' | 'unknown'

const props = defineProps<{
  file: ProjectFile | null
  projectId: string
}>()
const emit = defineEmits<{ close: [] }>()

const visible = computed({
  get: () => props.file !== null,
  set: (v) => { if (!v) emit('close') },
})

const dialogWidth = computed(() => {
  const kind = previewKind.value
  if (kind === 'video' || kind === 'pdf') return '80%'
  if (kind === 'image') return '70%'
  return '600px'
})

const downloadUrl = computed(() => {
  if (!props.file) return ''
  return props.file.download_url
    || `/v1/projects/${props.projectId}/files/${props.file.id}/download`
})

const markdownSnippet = computed(() => {
  if (!props.file) return ''
  const name = props.file.original_name || 'file'
  const isImage = props.file.mime_type?.startsWith('image/')
  return isImage ? `![${name}](${downloadUrl.value})` : `[${name}](${downloadUrl.value})`
})

const previewKind = computed<PreviewKind>(() => {
  const mime = props.file?.mime_type || ''
  if (mime.startsWith('image/')) return 'image'
  if (mime.startsWith('video/')) return 'video'
  if (mime.startsWith('audio/')) return 'audio'
  if (mime === 'application/pdf') return 'pdf'
  if (isTextLike(mime, props.file?.original_name || '')) return 'text'
  return 'unknown'
})

const fallbackIcon = computed(() => {
  const mime = props.file?.mime_type || ''
  if (mime.startsWith('image/')) return Picture
  if (mime.startsWith('video/')) return VideoCamera
  if (mime.startsWith('audio/')) return Headset
  return Files
})

const imageError = ref(false)
const textContent = ref('')
const textLoading = ref(false)
const textError = ref('')

watch(
  () => props.file,
  async (f) => {
    imageError.value = false
    textContent.value = ''
    textError.value = ''
    if (!f) return
    if (previewKind.value !== 'text') return
    textLoading.value = true
    try {
      // Cap fetched size at 1 MB for safety.
      const MAX = 1024 * 1024
      const res = await fetch(downloadUrl.value, { credentials: 'same-origin' })
      if (!res.ok) throw new Error('HTTP ' + res.status)
      const size = Number(res.headers.get('content-length') || 0)
      if (size > MAX) {
        textError.value = `文件超过 ${(MAX / 1024).toFixed(0)}KB，无法在线预览完整内容`
        return
      }
      const text = await res.text()
      textContent.value = text.length > MAX ? text.slice(0, MAX) + '\n\n... (已截断)' : text
    } catch (e) {
      textError.value = '加载失败: ' + (e instanceof Error ? e.message : '未知错误')
    } finally {
      textLoading.value = false
    }
  },
  { immediate: true },
)

async function copyText(text: string, label: string) {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
    } else {
      const ta = document.createElement('textarea')
      ta.value = text
      ta.style.position = 'fixed'
      ta.style.opacity = '0'
      document.body.appendChild(ta)
      ta.focus()
      ta.select()
      document.execCommand('copy')
      document.body.removeChild(ta)
    }
    ElMessage.success(`${label}已复制`)
  } catch {
    ElMessage.error('复制失败，请手动选取')
  }
}

function download() {
  if (!props.file) return
  const link = document.createElement('a')
  link.href = downloadUrl.value
  link.download = props.file.original_name || 'download'
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
}

// A rough allowlist of "probably-safe-to-render-as-text" mime types and file
// extensions. Anything outside falls through to the unknown branch.
function isTextLike(mime: string, name: string): boolean {
  if (mime.startsWith('text/')) return true
  const textLike = [
    'application/json', 'application/xml', 'application/x-yaml',
    'application/javascript', 'application/typescript', 'application/x-sh',
    'application/x-shellscript',
  ]
  if (textLike.includes(mime)) return true
  const ext = (name.split('.').pop() || '').toLowerCase()
  const textExts = [
    'txt', 'md', 'markdown', 'json', 'yaml', 'yml', 'xml', 'csv', 'tsv', 'log',
    'js', 'ts', 'tsx', 'jsx', 'go', 'py', 'rb', 'rs', 'java', 'c', 'cpp', 'h',
    'css', 'scss', 'less', 'html', 'htm', 'vue', 'sh', 'bat', 'ps1', 'toml', 'ini', 'conf',
  ]
  return textExts.includes(ext)
}

function formatSize(bytes: number) {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / (1024 * 1024)).toFixed(1) + ' MB'
}

function formatTime(ms: number) {
  if (!ms) return ''
  return new Date(ms).toLocaleString('zh-CN', {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit',
  })
}
</script>

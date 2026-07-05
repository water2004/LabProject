<template>
  <!-- Readonly (read mode): chrome-less document; the caller supplies the card.
       Grows naturally with content. -->
  <div v-if="readonly" class="milkdown-readonly">
    <MilkdownProvider>
      <MilkdownHost :model-value="modelValue" :project-id="projectId" readonly />
    </MilkdownProvider>
  </div>

  <!-- Editable: bounded height + internal scroll so the pinned header/toolbar
       never scrolls out of reach as the document grows. -->
  <div
    v-else
    class="card overflow-hidden flex flex-col relative"
    :style="{ height: 'calc(100vh - 220px)', minHeight: '480px' }"
  >
    <!-- WYSIWYG mode -->
    <template v-if="mode === 'wysiwyg'">
      <MilkdownProvider>
        <!-- key forces a fresh editor when the base content is swapped
             wholesale (commit / discard) so ProseMirror re-seeds cleanly. -->
        <MilkdownHost
          :key="hostKey"
          :model-value="modelValue"
          :project-id="projectId"
          @update:model-value="onEditorInput"
          @toggle-source="mode = 'source'"
          @save="emit('save')"
          @uploading="uploadingImage = $event"
        />
      </MilkdownProvider>
    </template>

    <!-- Source (raw markdown) mode -->
    <template v-else>
      <div class="flex items-center gap-1 px-3 py-2 border-b border-[var(--color-border)]">
        <span class="text-xs font-medium text-[var(--color-text-secondary)] uppercase tracking-wider">Markdown 源码</span>
        <div class="flex-1" />
        <button
          type="button"
          title="切换到所见即所得"
          class="inline-flex items-center gap-1 h-8 px-2 rounded text-xs text-[var(--color-text-secondary)] hover:text-[var(--color-text)] hover:bg-[var(--color-surface-hover)] transition-colors"
          @click="mode = 'wysiwyg'"
        >
          <el-icon class="w-3.5 h-3.5"><View /></el-icon>
          所见即所得
        </button>
      </div>
      <textarea
        ref="sourceRef"
        :value="modelValue"
        class="flex-1 w-full resize-none p-4 font-mono text-sm leading-relaxed focus:outline-none border-0"
        :style="{ background: 'var(--color-bg)', color: 'var(--color-text)', minHeight: '460px' }"
        placeholder="开始编写文档..."
        @input="onSourceInput"
        @keydown="onSourceKeydown"
      />
    </template>

    <!-- Upload indicator -->
    <div v-if="uploadingImage" class="absolute bottom-3 right-3 flex items-center gap-2 px-3 py-1.5 rounded-md text-xs bg-[var(--color-accent-subtle)] text-[var(--color-accent)]">
      <span class="w-1.5 h-1.5 rounded-full bg-[var(--color-accent)] animate-pulse"></span>
      上传图片…
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { MilkdownProvider } from '@milkdown/vue'
import { View } from '@element-plus/icons-vue'
import MilkdownHost from './MilkdownHost.vue'
import '@/styles/crepe-editor.css'

const props = defineProps<{
  modelValue: string
  projectId: string
  readonly?: boolean
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'save'): void
}>()

const mode = ref<'wysiwyg' | 'source'>('wysiwyg')
const uploadingImage = ref(false)
const sourceRef = ref<HTMLTextAreaElement | null>(null)

// hostKey lets the parent force a full editor re-seed (see defineExpose). We
// bump it when the document is replaced by something the editor shouldn't try
// to reconcile as an incremental edit (initial load, commit reset, discard).
const hostKey = ref(0)

function onEditorInput(value: string) {
  emit('update:modelValue', value)
}

function onSourceInput(e: Event) {
  emit('update:modelValue', (e.target as HTMLTextAreaElement).value)
}

function onSourceKeydown(e: KeyboardEvent) {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
    e.preventDefault()
    emit('save')
  }
}

// Called by the parent after it swaps modelValue to a new baseline (load,
// commit, discard) so the WYSIWYG editor reinitializes from it rather than
// diffing against stale content.
function reseed() {
  hostKey.value++
}

defineExpose({ reseed })
</script>

<template>
  <div :class="readonly ? '' : 'flex flex-col h-full min-h-0'">
    <!-- Slim pinned header: table insert + source toggle. Formatting lives in
         Crepe's floating selection toolbar and slash (/) menu, so nothing here
         scrolls away with the document. -->
    <div v-if="!readonly" class="flex items-center gap-1 px-3 py-2 border-b border-[var(--color-border)] shrink-0">
      <el-popover
        :visible="tablePickerOpen"
        placement="bottom-start"
        :width="220"
        trigger="manual"
      >
        <template #reference>
          <button
            type="button"
            title="插入表格"
            class="inline-flex items-center justify-center w-8 h-8 rounded text-[var(--color-text-secondary)] hover:text-[var(--color-text)] hover:bg-[var(--color-surface-hover)] transition-colors"
            @click="tablePickerOpen = !tablePickerOpen"
          >
            <el-icon class="w-4 h-4"><Grid /></el-icon>
          </button>
        </template>
        <div>
          <div class="grid gap-1 mb-2" :style="{ gridTemplateColumns: `repeat(${MAX_COLS}, 1fr)` }">
            <span
              v-for="cell in gridCells"
              :key="cell.r + '-' + cell.c"
              class="w-4 h-4 rounded-sm border cursor-pointer transition-colors"
              :style="cellStyle(cell.r, cell.c)"
              @mouseenter="hoverR = cell.r; hoverC = cell.c"
              @click="insertTable(cell.r, cell.c)"
            />
          </div>
          <div class="text-xs text-center text-[var(--color-text-secondary)]">
            {{ hoverR }} × {{ hoverC }}
          </div>
        </div>
      </el-popover>
      <span class="text-xs text-[var(--color-text-tertiary)] ml-1 hidden sm:inline">
        输入 / 插入代码块、公式、图片…选中文字弹出格式工具栏
      </span>
      <div class="flex-1" />
      <button
        type="button"
        title="切换到 Markdown 源码"
        class="inline-flex items-center gap-1 h-8 px-2 rounded text-xs text-[var(--color-text-secondary)] hover:text-[var(--color-text)] hover:bg-[var(--color-surface-hover)] transition-colors"
        @click="emit('toggle-source')"
      >
        <el-icon class="w-3.5 h-3.5"><EditPen /></el-icon>
        源码
      </button>
    </div>

    <!-- Editable: surface scrolls internally so the header stays pinned.
         Readonly: grows with content like a normal document. -->
    <div :class="readonly ? '' : 'flex-1 overflow-auto min-h-0'" @keydown="onKeydown">
      <Milkdown />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Milkdown, useEditor } from '@milkdown/vue'
import { Crepe } from '@milkdown/crepe'
import { editorViewCtx } from '@milkdown/kit/core'
import { listenerCtx } from '@milkdown/kit/plugin/listener'
import { callCommand, replaceAll } from '@milkdown/kit/utils'
import { insertTableCommand } from '@milkdown/kit/preset/gfm'
import { languages } from '@codemirror/language-data'
import { EditorView } from '@codemirror/view'
import { EditPen, Grid } from '@element-plus/icons-vue'
import { uploadFile } from '@/api'
import { renderMermaid } from './mermaidPreview'

const props = defineProps<{
  modelValue: string
  projectId: string
  readonly?: boolean
}>()

// CodeMirror ships its own gutter/line-number colors; since Crepe passes no
// theme, line numbers render with CM's default (dark) tone regardless of our
// app theme. This transparent theme hands the coloring back to our CSS vars.
const cmTheme = EditorView.theme({
  '&': { backgroundColor: 'transparent', color: 'var(--color-text)' },
  '.cm-gutters': {
    backgroundColor: 'transparent',
    color: 'var(--color-text-tertiary)',
    border: 'none',
  },
  '.cm-lineNumbers .cm-gutterElement': { color: 'var(--color-text-tertiary)' },
  '.cm-activeLine': { backgroundColor: 'var(--color-surface-hover)' },
  '.cm-activeLineGutter': { backgroundColor: 'var(--color-surface-hover)', color: 'var(--color-text-secondary)' },
  '.cm-cursor': { borderLeftColor: 'var(--color-text)' },
  '.cm-selectionBackground, &.cm-focused .cm-selectionBackground': {
    backgroundColor: 'var(--color-accent-subtle)',
  },
})

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'toggle-source'): void
  (e: 'save'): void
  (e: 'uploading', value: boolean): void
}>()

// Feedback-loop guard: remember what Milkdown last emitted so the modelValue
// watcher can tell "our own change" (skip) from "external change" (replaceAll).
let lastEmitted = props.modelValue

const { get } = useEditor((root) => {
  const crepe = new Crepe({
    root,
    defaultValue: props.modelValue,
    featureConfigs: {
      [Crepe.Feature.ImageBlock]: {
        // Route uploads through our file API; return the stored URL.
        onUpload: async (file: File) => {
          emit('uploading', true)
          try {
            const record = await uploadFile(props.projectId, file, file.name)
            return record.download_url || `/v1/projects/${props.projectId}/files/${record.id}/download`
          } finally {
            emit('uploading', false)
          }
        },
      },
      [Crepe.Feature.CodeMirror]: {
        languages,
        theme: cmTheme,
        // Render ```mermaid fenced blocks as live diagrams. Any other language
        // returns null → plain code preview. Mermaid stays standard markdown.
        renderPreview: (language: string, content: string) => {
          if (language?.toLowerCase() !== 'mermaid' || !content.trim()) return null
          return renderMermaid(content)
        },
        // In readonly (read mode) show the rendered diagram, not the source.
        previewOnlyByDefault: true,
      },
    },
  })
  if (props.readonly) crepe.setReadonly(true)
  // Only editable instances emit changes back to the model.
  if (!props.readonly) {
    crepe.on((listener) => {
      listener.markdownUpdated((_ctx, markdown) => {
        lastEmitted = markdown
        emit('update:modelValue', markdown)
      })
    })
  }
  return crepe
})

// External content changes (draft restore, discard, remote sync) → replaceAll.
watch(
  () => props.modelValue,
  (next) => {
    if (next === lastEmitted) return
    const editor = get()
    if (!editor) return
    lastEmitted = next
    editor.action(replaceAll(next))
  },
)

function onKeydown(e: KeyboardEvent) {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
    e.preventDefault()
    emit('save')
  }
}

/* ---- Table size grid picker ---- */
const MAX_ROWS = 8
const MAX_COLS = 8
const tablePickerOpen = ref(false)
const hoverR = ref(1)
const hoverC = ref(1)

const gridCells = computed(() => {
  const cells: { r: number; c: number }[] = []
  for (let r = 1; r <= MAX_ROWS; r++) {
    for (let c = 1; c <= MAX_COLS; c++) cells.push({ r, c })
  }
  return cells
})

function cellStyle(r: number, c: number) {
  const active = r <= hoverR.value && c <= hoverC.value
  return {
    background: active ? 'var(--color-accent)' : 'var(--color-surface)',
    borderColor: active ? 'var(--color-accent)' : 'var(--color-border)',
  }
}

function insertTable(rows: number, cols: number) {
  const editor = get()
  if (!editor) return
  // insertTableCommand's row/col include the header row/first col semantics of
  // the gfm table; pass the picked dimensions directly.
  editor.action(callCommand(insertTableCommand.key, { row: rows, col: cols }))
  editor.action((ctx) => ctx.get(editorViewCtx).focus())
  tablePickerOpen.value = false
}
</script>

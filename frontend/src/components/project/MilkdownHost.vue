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
      <span class="text-xs text-[var(--color-text-tertiary)] ml-1 hidden md:inline">
        输入 / 插入块 · Ctrl/⌘+Enter 在下方插入新行（Shift 在上方）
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
import { callCommand, replaceAll, $prose } from '@milkdown/kit/utils'
import { insertTableCommand } from '@milkdown/kit/preset/gfm'
import { keymap } from '@milkdown/kit/prose/keymap'
import { TextSelection, type Command } from '@milkdown/kit/prose/state'
import { languages } from '@codemirror/language-data'
import { LanguageDescription } from '@codemirror/language'
import { EditorView } from '@codemirror/view'
import { EditPen, Grid } from '@element-plus/icons-vue'
import { uploadFile } from '@/api'
import { renderMermaidAsync } from './mermaidPreview'

// @codemirror/language-data has no mermaid entry, so it never appears in the
// code-block language picker or the slash menu. Register a description for it
// (highlight with the markdown grammar as a reasonable filler) so users can
// pick "mermaid" — which is exactly the language our renderPreview renders.
const mermaidLang = LanguageDescription.of({
  name: 'mermaid',
  alias: ['mmd'],
  load: () => import('@codemirror/lang-markdown').then((m) => m.markdown()),
})
const codeLanguages = [mermaidLang, ...languages]

// Insert an empty paragraph adjacent to the current top-level block and move
// the cursor into it. This is the reliable "escape hatch" for adding a line
// between/around atomic blocks (code, table, image, math, mermaid) where the
// gap cursor is fiddly to hit. `after=false` inserts above, true inserts below.
function insertAdjacentParagraph(after: boolean): Command {
  return (state, dispatch) => {
    const sel = state.selection
    const { $from } = sel
    // Find the position just before/after the top-level block. For a
    // NodeSelection (e.g. a selected image or code block) $from.depth is 0, so
    // $from.before(1)/after(1) would throw — use the selection's own edges,
    // which already bracket the selected top-level node. For a text selection,
    // depth ≥ 1, so use the depth-1 block boundaries.
    let blockPos: number
    if ($from.depth === 0) {
      blockPos = after ? sel.to : sel.from
    } else {
      blockPos = after ? $from.after(1) : $from.before(1)
    }
    const para = state.schema.nodes.paragraph.createAndFill()
    if (para == null) return false
    if (dispatch) {
      const tr = state.tr.insert(blockPos, para)
      // Cursor lands inside the freshly inserted empty paragraph.
      dispatch(tr.setSelection(TextSelection.create(tr.doc, blockPos + 1)).scrollIntoView())
    }
    return true
  }
}

const blockBreakKeymap = $prose(() =>
  keymap({
    'Mod-Enter': insertAdjacentParagraph(true),
    'Mod-Shift-Enter': insertAdjacentParagraph(false),
  }),
)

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
        languages: codeLanguages,
        theme: cmTheme,
        // Render ```mermaid fenced blocks as live diagrams. Returning undefined
        // puts the preview into async mode (loading placeholder) until the
        // apply callback delivers the SVG. Non-mermaid → null (plain code, no
        // preview). Mermaid stays a standard ```mermaid fenced block in md.
        renderPreview: (language: string, content: string, apply) => {
          if (language?.toLowerCase() !== 'mermaid') return null
          if (!content.trim()) return null
          renderMermaidAsync(content, apply)
          return undefined
        },
        // In readonly (read mode) show the rendered diagram, not the source.
        previewOnlyByDefault: true,
      },
    },
  })
  if (props.readonly) {
    crepe.setReadonly(true)
  } else {
    // Escape-hatch keymap for inserting lines around atomic blocks.
    crepe.editor.use(blockBreakKeymap)
    // Only editable instances emit changes back to the model.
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

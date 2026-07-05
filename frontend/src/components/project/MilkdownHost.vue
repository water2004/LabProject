<template>
  <div class="flex flex-col h-full">
    <!-- Toolbar -->
    <div class="flex items-center gap-1 px-3 py-2 border-b border-[var(--color-border)] overflow-x-auto scrollbar-none">
      <button
        v-for="b in toolbarButtons"
        :key="b.title"
        type="button"
        :title="b.title"
        class="inline-flex items-center justify-center w-8 h-8 rounded text-[var(--color-text-secondary)] hover:text-[var(--color-text)] hover:bg-[var(--color-surface-hover)] transition-colors"
        @click="b.run"
      >
        <component :is="b.icon" class="w-4 h-4" />
      </button>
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

    <!-- Milkdown mounts here -->
    <div
      class="flex-1 overflow-auto"
      @keydown="onKeydown"
    >
      <Milkdown />
    </div>
  </div>
</template>

<script setup lang="ts">
import { watch } from 'vue'
import { Milkdown, useEditor } from '@milkdown/vue'
import { Editor, rootCtx, defaultValueCtx, editorViewCtx } from '@milkdown/kit/core'
import { commonmark } from '@milkdown/kit/preset/commonmark'
import { gfm } from '@milkdown/kit/preset/gfm'
import { history } from '@milkdown/kit/plugin/history'
import { listener, listenerCtx } from '@milkdown/kit/plugin/listener'
import { clipboard } from '@milkdown/kit/plugin/clipboard'
import { upload, uploadConfig, type Uploader } from '@milkdown/kit/plugin/upload'
import { callCommand, replaceAll } from '@milkdown/kit/utils'
import {
  toggleStrongCommand,
  toggleEmphasisCommand,
  wrapInHeadingCommand,
  wrapInBulletListCommand,
  wrapInOrderedListCommand,
  wrapInBlockquoteCommand,
  createCodeBlockCommand,
} from '@milkdown/kit/preset/commonmark'
import type { Node, Schema } from '@milkdown/kit/prose/model'
import { markRaw } from 'vue'
import {
  EditPen, MagicStick, Document, List, Operation, ChatDotRound, Postcard,
} from '@element-plus/icons-vue'
import { uploadFile } from '@/api'

const props = defineProps<{
  modelValue: string
  projectId: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'toggle-source'): void
  (e: 'save'): void
  (e: 'uploading', value: boolean): void
}>()

// Guard against the feedback loop: when Milkdown emits an update we store it
// here, so the modelValue watcher below can tell "this change came from us"
// (skip) apart from "external change" (draft sync / discard → replaceAll).
let lastEmitted = props.modelValue

// Custom uploader: push each dropped/pasted image through our file API and
// return image nodes pointing at the stored URL.
const uploader: Uploader = async (files, schema: Schema) => {
  const images: Node[] = []
  emit('uploading', true)
  try {
    for (let i = 0; i < files.length; i++) {
      const file = files.item(i)
      if (!file || !file.type.startsWith('image/')) continue
      const record = await uploadFile(props.projectId, file, file.name)
      const url = record.download_url || `/v1/projects/${props.projectId}/files/${record.id}/download`
      const node = schema.nodes.image.createAndFill({
        src: url,
        alt: record.original_name || file.name,
      })
      if (node) images.push(node)
    }
  } finally {
    emit('uploading', false)
  }
  return images
}

const { get } = useEditor((root) =>
  Editor.make()
    .config((ctx) => {
      ctx.set(rootCtx, root)
      ctx.set(defaultValueCtx, props.modelValue)
      ctx.update(uploadConfig.key, (prev) => ({ ...prev, uploader }))
      ctx.get(listenerCtx).markdownUpdated((_ctx, markdown) => {
        lastEmitted = markdown
        emit('update:modelValue', markdown)
      })
    })
    .use(commonmark)
    .use(gfm)
    .use(history)
    .use(listener)
    .use(clipboard)
    .use(upload),
)

// External content changes (draft restore, discard, remote sync) must be
// pushed into the editor. Skip when the change is the one we just emitted.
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

function run(action: (ctx: any) => unknown) {
  const editor = get()
  if (!editor) return
  editor.action(action)
  // Return focus to the editable surface after a toolbar click.
  editor.action((ctx) => {
    ctx.get(editorViewCtx).focus()
  })
}

const toolbarButtons = [
  { title: '粗体', icon: markRaw(EditPen), run: () => run(callCommand(toggleStrongCommand.key)) },
  { title: '斜体', icon: markRaw(MagicStick), run: () => run(callCommand(toggleEmphasisCommand.key)) },
  { title: '标题', icon: markRaw(Document), run: () => run(callCommand(wrapInHeadingCommand.key, 2)) },
  { title: '无序列表', icon: markRaw(List), run: () => run(callCommand(wrapInBulletListCommand.key)) },
  { title: '有序列表', icon: markRaw(Operation), run: () => run(callCommand(wrapInOrderedListCommand.key)) },
  { title: '引用', icon: markRaw(ChatDotRound), run: () => run(callCommand(wrapInBlockquoteCommand.key)) },
  { title: '代码块', icon: markRaw(Postcard), run: () => run(callCommand(createCodeBlockCommand.key)) },
]

function onKeydown(e: KeyboardEvent) {
  // Ctrl/Cmd+S bubbles up so the parent can force a draft save.
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
    e.preventDefault()
    emit('save')
  }
}
</script>

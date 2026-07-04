<template>
  <div class="flex flex-col md:flex-row gap-4 min-h-[600px]">
    <!-- Left: commit list -->
    <aside class="md:w-72 shrink-0 card overflow-hidden flex flex-col">
      <div class="px-4 py-3 border-b border-[var(--color-border)]">
        <div class="text-xs font-medium text-[var(--color-text-secondary)] uppercase tracking-wider">
          版本历史 ({{ commits.length }})
        </div>
      </div>
      <div class="flex-1 overflow-y-auto max-h-[600px]">
        <button
          v-for="commit in commits"
          :key="commit.id"
          type="button"
          class="w-full text-left px-4 py-3 border-b border-[var(--color-border)] last:border-b-0 transition-colors focus:outline-none"
          :class="selectedId === commit.id
            ? 'bg-[var(--color-accent-subtle)]'
            : 'hover:bg-[var(--color-surface-hover)]'"
          @click="emit('select', commit)"
        >
          <div class="flex items-start gap-2">
            <span
              class="mt-0.5 inline-flex items-center justify-center min-w-[28px] h-5 rounded text-[11px] font-mono font-medium"
              :class="commit.commit_no === headCommitNo
                ? 'bg-[var(--color-accent)] text-white'
                : 'bg-[var(--color-surface-hover)] text-[var(--color-text-secondary)]'"
            >v{{ commit.commit_no }}</span>
            <div class="min-w-0 flex-1">
              <div class="text-sm font-medium text-[var(--color-text)] truncate">
                {{ commit.message || '无提交说明' }}
              </div>
              <div class="mt-1 text-xs text-[var(--color-text-tertiary)]">
                {{ relativeTime(commit.created_at) }}
              </div>
            </div>
          </div>
        </button>
        <div v-if="commits.length === 0" class="p-6 text-center text-sm text-[var(--color-text-tertiary)]">
          暂无提交历史
        </div>
      </div>
    </aside>

    <!-- Right: diff view -->
    <section class="flex-1 min-w-0 card overflow-hidden flex flex-col">
      <div class="px-5 py-3 border-b border-[var(--color-border)] flex items-center justify-between gap-3 flex-wrap">
        <div v-if="selectedCommit" class="min-w-0">
          <div class="flex items-center gap-2 flex-wrap">
            <span class="badge badge-accent font-mono">v{{ selectedCommit.commit_no }}</span>
            <span class="text-sm font-medium text-[var(--color-text)] truncate">
              {{ selectedCommit.message || '无提交说明' }}
            </span>
          </div>
          <div class="mt-1 text-xs text-[var(--color-text-tertiary)]">
            {{ formatTime(selectedCommit.created_at) }}
            <template v-if="diff">
              · <span class="text-[var(--color-diff-add-fg)]">+{{ diff.stats.lines_added }}</span>
              · <span class="text-[var(--color-diff-del-fg)]">-{{ diff.stats.lines_deleted }}</span>
            </template>
          </div>
        </div>
        <div class="flex items-center gap-2">
          <el-button-group size="small">
            <el-button :type="viewMode === 'unified' ? 'primary' : 'default'" @click="viewMode = 'unified'">
              统一
            </el-button>
            <el-button :type="viewMode === 'split' ? 'primary' : 'default'" @click="viewMode = 'split'">
              并排
            </el-button>
          </el-button-group>
          <el-button
            v-if="selectedCommit && selectedCommit.commit_no !== headCommitNo"
            size="small"
            type="warning"
            plain
            @click="emit('rollback', selectedCommit)"
          >
            <el-icon class="mr-1"><RefreshLeft /></el-icon>回滚到此版本
          </el-button>
        </div>
      </div>

      <div class="flex-1 overflow-auto p-4 max-h-[600px]" v-loading="diffLoading">
        <div v-if="!selectedCommit" class="text-center py-16 text-sm text-[var(--color-text-tertiary)]">
          选择左侧的一个版本查看变化
        </div>
        <div v-else-if="!diff || diff.blocks.length === 0" class="text-center py-16 text-sm text-[var(--color-text-tertiary)]">
          <span v-if="!selectedCommit.parent_commit_id">这是初始版本</span>
          <span v-else>与上一版本相同</span>
        </div>

        <!-- Unified view -->
        <div v-else-if="viewMode === 'unified'" class="font-mono text-[12.5px] leading-[1.6]">
          <div v-for="(block, i) in diff.blocks" :key="i">
            <template v-for="(line, li) in block.lines" :key="li">
              <div v-if="block.op === 'equal'" class="grid grid-cols-[48px_1fr] px-2 items-start text-[var(--color-text-secondary)] whitespace-pre-wrap break-words">
                <span class="text-right pr-3 text-[var(--color-text-tertiary)] select-none">{{ block.old_line_start + li }}</span>
                <span> {{ line || ' ' }}</span>
              </div>
              <div v-else-if="block.op === 'delete'" class="grid grid-cols-[48px_1fr] px-2 items-start whitespace-pre-wrap break-words"
                   style="background: var(--color-diff-del-bg); color: var(--color-diff-del-fg);">
                <span class="text-right pr-3 opacity-60 select-none">{{ block.old_line_start + li }}</span>
                <span>-{{ line || '' }}</span>
              </div>
              <div v-else-if="block.op === 'insert'" class="grid grid-cols-[48px_1fr] px-2 items-start whitespace-pre-wrap break-words"
                   style="background: var(--color-diff-add-bg); color: var(--color-diff-add-fg);">
                <span class="text-right pr-3 opacity-60 select-none">{{ block.new_line_start + li }}</span>
                <span>+{{ line || '' }}</span>
              </div>
            </template>
          </div>
        </div>

        <!-- Split view -->
        <div v-else class="grid grid-cols-2 gap-3 font-mono text-[12.5px] leading-[1.6]">
          <div class="min-w-0">
            <div class="text-[11px] text-[var(--color-text-tertiary)] mb-1 uppercase tracking-wider">旧版本</div>
            <div class="border border-[var(--color-border)] rounded-md overflow-hidden">
              <template v-for="(block, i) in diff.blocks" :key="'o'+i">
                <template v-if="block.op !== 'insert'">
                  <div
                    v-for="(line, li) in block.lines" :key="li"
                    class="grid grid-cols-[36px_1fr] px-2 items-start whitespace-pre-wrap break-words"
                    :class="block.op === 'delete' ? '' : 'text-[var(--color-text-secondary)]'"
                    :style="block.op === 'delete' ? 'background: var(--color-diff-del-bg); color: var(--color-diff-del-fg);' : ''"
                  >
                    <span class="text-right pr-2 opacity-60 select-none">{{ block.old_line_start + li }}</span>
                    <span>{{ line || ' ' }}</span>
                  </div>
                </template>
                <div v-else v-for="li in block.lines.length" :key="li"
                     class="grid grid-cols-[36px_1fr] px-2 opacity-30">
                  <span></span><span>&nbsp;</span>
                </div>
              </template>
            </div>
          </div>
          <div class="min-w-0">
            <div class="text-[11px] text-[var(--color-text-tertiary)] mb-1 uppercase tracking-wider">新版本</div>
            <div class="border border-[var(--color-border)] rounded-md overflow-hidden">
              <template v-for="(block, i) in diff.blocks" :key="'n'+i">
                <template v-if="block.op !== 'delete'">
                  <div
                    v-for="(line, li) in block.lines" :key="li"
                    class="grid grid-cols-[36px_1fr] px-2 items-start whitespace-pre-wrap break-words"
                    :class="block.op === 'insert' ? '' : 'text-[var(--color-text-secondary)]'"
                    :style="block.op === 'insert' ? 'background: var(--color-diff-add-bg); color: var(--color-diff-add-fg);' : ''"
                  >
                    <span class="text-right pr-2 opacity-60 select-none">{{ block.new_line_start + li }}</span>
                    <span>{{ line || ' ' }}</span>
                  </div>
                </template>
                <div v-else v-for="li in block.lines.length" :key="li"
                     class="grid grid-cols-[36px_1fr] px-2 opacity-30">
                  <span></span><span>&nbsp;</span>
                </div>
              </template>
            </div>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { RefreshLeft } from '@element-plus/icons-vue'
import type { Commit } from '@/api'

interface DiffBlock {
  op: 'equal' | 'delete' | 'insert'
  lines: string[]
  old_line_start: number
  new_line_start: number
}
interface DiffStats { lines_added: number; lines_deleted: number; lines_unchanged: number }
interface DiffResult {
  target_commit_id: string
  base_commit_id: string
  blocks: DiffBlock[]
  stats: DiffStats
}

defineProps<{
  commits: Commit[]
  selectedId: string | null
  selectedCommit: Commit | null
  headCommitNo: number
  diff: DiffResult | null
  diffLoading: boolean
}>()

const emit = defineEmits<{
  select: [Commit]
  rollback: [Commit]
}>()

const viewMode = ref<'unified' | 'split'>('unified')

function relativeTime(ms: number) {
  if (!ms) return ''
  const diff = Date.now() - ms
  const sec = Math.floor(diff / 1000)
  if (sec < 60) return '刚刚'
  const min = Math.floor(sec / 60)
  if (min < 60) return `${min} 分钟前`
  const hour = Math.floor(min / 60)
  if (hour < 24) return `${hour} 小时前`
  const day = Math.floor(hour / 24)
  if (day < 30) return `${day} 天前`
  return new Date(ms).toLocaleDateString('zh-CN')
}

function formatTime(ms: number) {
  if (!ms) return ''
  return new Date(ms).toLocaleString('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
}
</script>

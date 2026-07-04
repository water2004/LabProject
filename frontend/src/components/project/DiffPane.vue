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
        <LoadMore
          v-if="commits.length > 0"
          :has-next="!!hasNext"
          :loading="!!loadingMore"
          :show-end-marker="false"
          @load="emit('loadMore')"
        />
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

      <div class="flex-1 overflow-auto max-h-[600px]" v-loading="diffLoading">
        <div v-if="!selectedCommit" class="text-center py-16 text-sm text-[var(--color-text-tertiary)]">
          选择左侧的一个版本查看变化
        </div>
        <div v-else-if="!diff || diff.blocks.length === 0" class="text-center py-16 text-sm text-[var(--color-text-tertiary)]">
          <span v-if="!selectedCommit.parent_commit_id">这是初始版本</span>
          <span v-else>与上一版本相同</span>
        </div>

        <!-- Unified view -->
        <div v-else-if="viewMode === 'unified'" class="diff-grid diff-grid-unified">
          <template v-for="(row, i) in unifiedRows" :key="'u'+i">
            <div class="diff-cell diff-num" :class="cellBg(row.side, row.marker)">{{ row.lineNum ?? '' }}</div>
            <div class="diff-cell diff-content" :class="cellBg(row.side, row.marker)">
              <span class="diff-marker">{{ prefix(row.marker) }}</span>{{ row.text }}
            </div>
          </template>
        </div>

        <!-- Split view -->
        <div v-else class="diff-grid diff-grid-split">
          <template v-for="(row, i) in splitRows" :key="'s'+i">
            <!-- Left half -->
            <div class="diff-cell diff-num diff-divider" :class="cellBg('left', row.leftMarker)">
              {{ row.leftLine ?? '' }}
            </div>
            <div class="diff-cell diff-content diff-divider-strong" :class="cellBg('left', row.leftMarker)">
              <template v-if="row.leftText !== null">
                <span class="diff-marker">{{ prefix(row.leftMarker) }}</span>{{ row.leftText }}
              </template>
            </div>
            <!-- Right half -->
            <div class="diff-cell diff-num diff-divider" :class="cellBg('right', row.rightMarker)">
              {{ row.rightLine ?? '' }}
            </div>
            <div class="diff-cell diff-content" :class="cellBg('right', row.rightMarker)">
              <template v-if="row.rightText !== null">
                <span class="diff-marker">{{ prefix(row.rightMarker) }}</span>{{ row.rightText }}
              </template>
            </div>
          </template>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { RefreshLeft } from '@element-plus/icons-vue'
import LoadMore from '@/components/common/LoadMore.vue'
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

type Marker = 'equal' | 'add' | 'del' | 'empty'
type Side = 'left' | 'right'

interface UnifiedRow {
  side: Side          // used only for background palette
  marker: Marker
  lineNum: number | null
  text: string
}

interface SplitRow {
  leftLine: number | null
  leftText: string | null
  leftMarker: Marker
  rightLine: number | null
  rightText: string | null
  rightMarker: Marker
}

const props = defineProps<{
  commits: Commit[]
  selectedId: string | null
  selectedCommit: Commit | null
  headCommitNo: number
  diff: DiffResult | null
  diffLoading: boolean
  hasNext?: boolean
  loadingMore?: boolean
}>()

const emit = defineEmits<{
  select: [Commit]
  rollback: [Commit]
  loadMore: []
}>()

const viewMode = ref<'unified' | 'split'>('unified')

// Flatten diff blocks into an ordered list of rows for the unified view.
const unifiedRows = computed<UnifiedRow[]>(() => {
  const rows: UnifiedRow[] = []
  if (!props.diff) return rows
  for (const block of props.diff.blocks) {
    block.lines.forEach((line, li) => {
      if (block.op === 'equal') {
        rows.push({ side: 'left', marker: 'equal', lineNum: block.old_line_start + li, text: line })
      } else if (block.op === 'delete') {
        rows.push({ side: 'left', marker: 'del', lineNum: block.old_line_start + li, text: line })
      } else if (block.op === 'insert') {
        rows.push({ side: 'right', marker: 'add', lineNum: block.new_line_start + li, text: line })
      }
    })
  }
  return rows
})

// Flatten diff blocks into paired rows so each row is one grid row with both
// halves aligned. Adjacent delete + insert blocks get paired line-by-line
// (visual "modification"); leftovers pad the shorter side with empty cells.
const splitRows = computed<SplitRow[]>(() => {
  const rows: SplitRow[] = []
  if (!props.diff) return rows
  const blocks = props.diff.blocks
  let i = 0
  while (i < blocks.length) {
    const b = blocks[i]
    if (b.op === 'equal') {
      b.lines.forEach((line, li) => rows.push({
        leftLine: b.old_line_start + li,
        leftText: line,
        leftMarker: 'equal',
        rightLine: b.new_line_start + li,
        rightText: line,
        rightMarker: 'equal',
      }))
      i++
    } else if (b.op === 'delete') {
      const next = blocks[i + 1]
      if (next && next.op === 'insert') {
        // Pair line-by-line for the shared length, then pad the leftover.
        const pairs = Math.min(b.lines.length, next.lines.length)
        for (let j = 0; j < pairs; j++) {
          rows.push({
            leftLine: b.old_line_start + j,
            leftText: b.lines[j],
            leftMarker: 'del',
            rightLine: next.new_line_start + j,
            rightText: next.lines[j],
            rightMarker: 'add',
          })
        }
        for (let j = pairs; j < b.lines.length; j++) {
          rows.push({
            leftLine: b.old_line_start + j,
            leftText: b.lines[j],
            leftMarker: 'del',
            rightLine: null,
            rightText: null,
            rightMarker: 'empty',
          })
        }
        for (let j = pairs; j < next.lines.length; j++) {
          rows.push({
            leftLine: null,
            leftText: null,
            leftMarker: 'empty',
            rightLine: next.new_line_start + j,
            rightText: next.lines[j],
            rightMarker: 'add',
          })
        }
        i += 2
      } else {
        b.lines.forEach((line, li) => rows.push({
          leftLine: b.old_line_start + li,
          leftText: line,
          leftMarker: 'del',
          rightLine: null,
          rightText: null,
          rightMarker: 'empty',
        }))
        i++
      }
    } else if (b.op === 'insert') {
      b.lines.forEach((line, li) => rows.push({
        leftLine: null,
        leftText: null,
        leftMarker: 'empty',
        rightLine: b.new_line_start + li,
        rightText: b.lines[li],
        rightMarker: 'add',
      }))
      i++
    } else {
      i++
    }
  }
  return rows
})

function cellBg(_side: Side, marker: Marker) {
  if (marker === 'add') return 'diff-add'
  if (marker === 'del') return 'diff-del'
  if (marker === 'empty') return 'diff-empty'
  return ''
}

function prefix(marker: Marker) {
  if (marker === 'add') return '+ '
  if (marker === 'del') return '- '
  return '  '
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
  const day = Math.floor(hour / 24)
  if (day < 30) return `${day} 天前`
  return new Date(ms).toLocaleDateString('zh-CN')
}

function formatTime(ms: number) {
  if (!ms) return ''
  return new Date(ms).toLocaleString('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
}
</script>

<style scoped>
.diff-grid {
  display: grid;
  font-family: var(--font-mono);
  font-size: 12.5px;
  line-height: 1.6;
  align-items: stretch;
}
.diff-grid-unified {
  grid-template-columns: 48px minmax(0, 1fr);
}
.diff-grid-split {
  grid-template-columns: 40px minmax(0, 1fr) 40px minmax(0, 1fr);
}

.diff-cell {
  padding: 0 6px;
  white-space: pre-wrap;
  overflow-wrap: anywhere; /* break long unbroken tokens like URLs */
  min-width: 0;
}
.diff-num {
  color: var(--color-text-tertiary);
  text-align: right;
  padding-right: 10px;
  user-select: none;
  font-variant-numeric: tabular-nums;
}
.diff-content {
  color: var(--color-text);
}
.diff-marker {
  display: inline-block;
  width: 1em;
  color: currentColor;
  opacity: 0.7;
  user-select: none;
}

.diff-add {
  background: var(--color-diff-add-bg);
  color: var(--color-diff-add-fg);
}
.diff-del {
  background: var(--color-diff-del-bg);
  color: var(--color-diff-del-fg);
}
.diff-empty {
  background: repeating-linear-gradient(
    45deg,
    transparent,
    transparent 6px,
    color-mix(in oklab, var(--color-text-tertiary) 8%, transparent) 6px,
    color-mix(in oklab, var(--color-text-tertiary) 8%, transparent) 7px
  );
}

/* Vertical dividers between the two halves in split view */
.diff-grid-split .diff-divider-strong {
  border-right: 2px solid var(--color-border);
}
.diff-grid-split .diff-divider {
  border-right: 1px solid var(--color-border);
}
.diff-grid-split .diff-cell:nth-child(4n) {
  border-right: none;
}
</style>

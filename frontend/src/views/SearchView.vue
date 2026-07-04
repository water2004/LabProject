<template>
  <AppShell>
    <!-- Header -->
    <div class="mb-6">
      <h1 class="text-2xl font-semibold tracking-tight text-[var(--color-text)]">搜索</h1>
      <p class="text-sm text-[var(--color-text-secondary)] mt-1">在你有权限访问的项目中搜索文档内容</p>
    </div>

    <!-- Search bar -->
    <div class="mb-6">
      <div class="relative">
        <el-icon class="absolute left-4 top-1/2 -translate-y-1/2 text-[var(--color-text-tertiary)] z-10" :size="18">
          <Search />
        </el-icon>
        <el-input
          ref="searchInput"
          v-model="q"
          size="large"
          placeholder="输入关键词..."
          clearable
          class="pl-10"
          @keyup.enter="runSearch"
        />
      </div>
    </div>

    <!-- Filters (only after first search) -->
    <div v-if="searched" class="flex flex-wrap items-center gap-3 mb-5 text-sm">
      <span class="text-[var(--color-text-secondary)]">范围：</span>
      <div class="flex gap-1">
        <button
          v-for="opt in scopeOptions" :key="opt.value"
          type="button"
          class="px-3 py-1 rounded-md text-xs font-medium transition-colors"
          :class="scope === opt.value
            ? 'bg-[var(--color-accent)] text-white'
            : 'text-[var(--color-text-secondary)] hover:bg-[var(--color-surface-hover)]'"
          @click="scope = opt.value"
        >{{ opt.label }}</button>
      </div>
      <span v-if="!loading" class="ml-auto text-xs text-[var(--color-text-tertiary)]">
        找到 {{ visibleResults.length }} 个结果
      </span>
    </div>

    <!-- Results -->
    <div v-loading="loading" class="min-h-[300px]">
      <!-- Empty state - not searched yet -->
      <div v-if="!searched" class="flex flex-col items-center justify-center py-20 text-center">
        <div class="w-16 h-16 rounded-full flex items-center justify-center mb-4"
             style="background: var(--color-accent-subtle);">
          <el-icon :size="28" class="text-[var(--color-accent)]"><Search /></el-icon>
        </div>
        <h3 class="text-base font-medium text-[var(--color-text)] mb-1">搜索项目文档</h3>
        <p class="text-sm text-[var(--color-text-secondary)]">
          输入关键词按回车开始，支持中文全文搜索
        </p>
      </div>

      <!-- Empty result -->
      <div v-else-if="!loading && visibleResults.length === 0"
           class="flex flex-col items-center justify-center py-20 text-center">
        <div class="w-16 h-16 rounded-full flex items-center justify-center mb-4"
             style="background: var(--color-surface-hover);">
          <el-icon :size="28" class="text-[var(--color-text-tertiary)]"><Close /></el-icon>
        </div>
        <h3 class="text-base font-medium text-[var(--color-text)] mb-1">没有匹配的项目</h3>
        <p class="text-sm text-[var(--color-text-secondary)]">
          尝试换一组关键词或调整筛选范围
        </p>
      </div>

      <!-- Grouped results -->
      <div v-else class="space-y-6">
        <section v-for="group in groupedResults" :key="group.owner">
          <div class="flex items-center gap-2 mb-3 text-sm">
            <Avatar :name="group.owner" :seed="group.owner" :size="24" />
            <span class="font-medium text-[var(--color-text)]">{{ group.owner }}</span>
            <span class="text-xs text-[var(--color-text-tertiary)]">{{ group.items.length }} 个结果</span>
          </div>

          <div class="space-y-2">
            <router-link
              v-for="item in group.items"
              :key="item.project_id"
              :to="`/dashboard/projects/${item.project_id}`"
              class="card p-4 block no-underline text-inherit hover:border-[var(--color-border-strong)] hover:shadow-md transition-all"
            >
              <div class="flex items-start justify-between gap-3 mb-2">
                <h3 class="text-base font-semibold text-[var(--color-text)] truncate">{{ item.project_name }}</h3>
                <span class="badge badge-accent text-[11px] font-mono shrink-0">
                  {{ (item.rank * 100).toFixed(0) }}%
                </span>
              </div>
              <p class="text-sm text-[var(--color-text-secondary)] leading-relaxed line-clamp-3"
                 v-html="highlightSnippet(item.snippet, q)" />
              <div class="mt-3 flex items-center gap-3 text-xs text-[var(--color-text-tertiary)]">
                <span>{{ relativeTime(item.updated_at) }}</span>
              </div>
            </router-link>
          </div>
        </section>
      </div>
    </div>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Search, Close } from '@element-plus/icons-vue'
import AppShell from '@/components/AppShell.vue'
import Avatar from '@/components/common/Avatar.vue'
import { searchProjects, type SearchResult } from '@/api'

const q = ref('')
const results = ref<SearchResult[]>([])
const loading = ref(false)
const searched = ref(false)
const scope = ref<'all' | 'owned' | 'shared'>('all')
const searchInput = ref<any>(null)

const scopeOptions = [
  { label: '全部', value: 'all' as const },
  { label: '我负责的', value: 'owned' as const },
  { label: '共享给我的', value: 'shared' as const },
]

// The backend already scopes results by permissions; we do best-effort local filter.
const visibleResults = computed(() => {
  // Client-side scope filter is a no-op unless the API returns extra metadata; keep raw results.
  return results.value
})

const groupedResults = computed(() => {
  const map = new Map<string, SearchResult[]>()
  for (const r of visibleResults.value) {
    const owner = r.owner_display_name || '未知负责人'
    map.set(owner, [...(map.get(owner) || []), r])
  }
  return Array.from(map.entries()).map(([owner, items]) => ({ owner, items }))
})

onMounted(() => {
  // Focus the search box on mount.
  setTimeout(() => searchInput.value?.focus?.(), 100)
})

// Bleve's default HTML formatter wraps matches in <mark>...</mark> tags.
// We escape all other HTML but preserve <mark> markers, then swap them for
// styled spans on the way out.
const HL_OPEN = ''
const HL_CLOSE = ''
const MARK_CLASS = 'bg-yellow-200 dark:bg-yellow-500/30 text-[var(--color-text)] rounded px-0.5 font-medium'

function highlightSnippet(snippet: string, keyword: string) {
  if (!snippet) return '<span class="italic text-[var(--color-text-tertiary)]">无摘要</span>'

  // Substitute the Bleve <mark> markers with sentinels so they survive escaping.
  const withSentinels = snippet
    .replace(/<mark>/g, HL_OPEN)
    .replace(/<\/mark>/g, HL_CLOSE)

  // Escape everything else.
  const escaped = withSentinels
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')

  // Restore sentinels as styled <mark> tags.
  let out = escaped
    .replaceAll(HL_OPEN, `<mark class="${MARK_CLASS}">`)
    .replaceAll(HL_CLOSE, '</mark>')

  // If Bleve didn't return highlights, fall back to client-side keyword matching.
  if (keyword && !out.includes('<mark')) {
    const escapedKw = keyword.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
    out = out.replace(
      new RegExp(escapedKw, 'gi'),
      (m) => `<mark class="${MARK_CLASS}">${m}</mark>`,
    )
  }
  return out
}

async function runSearch() {
  const keyword = q.value.trim()
  if (!keyword) {
    results.value = []
    searched.value = false
    return
  }
  loading.value = true
  searched.value = true
  try {
    results.value = await searchProjects(keyword)
  } catch {
    results.value = []
    ElMessage.error('搜索失败')
  } finally {
    loading.value = false
  }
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

<template>
  <AppShell>
    <div class="flex items-center justify-between mb-5">
      <div>
        <h1 class="text-xl font-semibold m-0">搜索</h1>
        <p class="text-sm text-[var(--color-text-secondary)] m-0 mt-1">搜索你有权限查看的项目文档</p>
      </div>
    </div>

    <div class="bg-[var(--color-surface)] border border-[var(--color-border)] rounded-lg p-5">
      <div class="flex gap-3 mb-5">
        <el-input v-model="q" placeholder="输入关键词搜索项目文档..." clearable size="large" @keyup.enter="runSearch">
          <template #prefix>
            <el-icon><Search /></el-icon>
          </template>
        </el-input>
        <el-button type="primary" size="large" :loading="loading" @click="runSearch">搜索</el-button>
      </div>

      <el-empty v-if="searched && !loading && results.length === 0" description="没有找到匹配项目" />

      <div v-if="results.length" class="space-y-1">
        <div
          v-for="item in results"
          :key="item.project_id"
          class="py-4 border-b border-[var(--color-border)] last:border-b-0"
        >
          <router-link
            :to="`/dashboard/projects/${item.project_id}`"
            class="text-base font-semibold no-underline hover:text-[var(--color-primary-dark)]"
          >
            {{ item.project_name }}
          </router-link>
          <p class="my-2 text-sm leading-relaxed" v-html="highlightSnippet(item.snippet)" />
          <div class="flex gap-3 text-xs text-[var(--color-text-secondary)]">
            <span>{{ item.owner_display_name }}</span>
            <span>相关度 {{ (item.rank * 100).toFixed(0) }}%</span>
          </div>
        </div>
      </div>
    </div>
  </AppShell>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Search } from '@element-plus/icons-vue'
import AppShell from '@/components/AppShell.vue'
import { searchProjects, type SearchResult } from '@/api'

const q = ref('')
const results = ref<SearchResult[]>([])
const loading = ref(false)
const searched = ref(false)

function highlightSnippet(snippet: string) {
  if (!snippet) return '无摘要'
  // Highlight <match> tags from Bleve if present; otherwise just escape.
  return snippet.replace(/<match>(.*?)<\/match>/g, '<mark class="bg-yellow-200 dark:bg-yellow-700 rounded px-1">$1</mark>')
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
</script>

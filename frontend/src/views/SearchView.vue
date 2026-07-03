<template>
  <AppShell>
    <div class="toolbar">
      <div>
        <h1>搜索</h1>
        <p>搜索你有权限查看的项目文档</p>
      </div>
    </div>

    <div class="panel">
      <el-input v-model="q" placeholder="输入关键词" clearable @keyup.enter="runSearch">
        <template #append>
          <el-button :loading="loading" @click="runSearch">搜索</el-button>
        </template>
      </el-input>

      <el-empty v-if="searched && !loading && results.length === 0" description="没有找到匹配项目" />

      <div v-else>
        <div v-for="item in results" :key="item.project_id" class="result">
          <router-link :to="`/dashboard/projects/${item.project_id}`">
            <strong>{{ item.project_name }}</strong>
          </router-link>
          <p v-html="item.snippet || '无摘要'" />
          <small>{{ item.owner_display_name }} · {{ item.rank.toFixed(2) }}</small>
        </div>
      </div>
    </div>
  </AppShell>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { ElMessage } from 'element-plus'
import AppShell from '@/components/AppShell.vue'
import { searchProjects, type SearchResult } from '@/api'

const q = ref('')
const results = ref<SearchResult[]>([])
const loading = ref(false)
const searched = ref(false)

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

<style scoped>
.result {
  padding: 14px 0;
  border-bottom: 1px solid #e5e7eb;
}
</style>

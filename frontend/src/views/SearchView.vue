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
          <el-button @click="runSearch">搜索</el-button>
        </template>
      </el-input>

      <div v-for="item in results" :key="item.project_id" class="result">
        <router-link :to="`/dashboard/projects/${item.project_id}`">
          <strong>{{ item.project_name }}</strong>
        </router-link>
        <p v-html="item.snippet || '无摘要'" />
        <small>{{ item.owner_display_name }} · {{ item.rank.toFixed(2) }}</small>
      </div>
    </div>
  </AppShell>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import AppShell from '@/components/AppShell.vue'
import { searchProjects, type SearchResult } from '@/api'

const q = ref('')
const results = ref<SearchResult[]>([])

async function runSearch() {
  results.value = await searchProjects(q.value)
}
</script>

<style scoped>
.result {
  padding: 14px 0;
  border-bottom: 1px solid #e5e7eb;
}
</style>

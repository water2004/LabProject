<template>
  <AppShell>
    <div class="toolbar">
      <div>
        <h1>项目管理</h1>
        <p>按负责人查看全部项目</p>
      </div>
    </div>

    <div class="panel" v-for="group in groups" :key="group.owner">
      <h3>{{ group.owner || '未知负责人' }} · {{ group.projects.length }} 个项目</h3>
      <el-table :data="group.projects">
        <el-table-column prop="name" label="项目名称" />
        <el-table-column prop="head_commit_no" label="版本" width="90" />
        <el-table-column prop="file_count" label="文件数" width="100" />
        <el-table-column prop="member_count" label="共享人数" width="120" />
        <el-table-column label="操作" width="120">
          <template #default="{ row }">
            <router-link :to="`/dashboard/projects/${row.id}`">打开</router-link>
          </template>
        </el-table-column>
      </el-table>
    </div>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import AppShell from '@/components/AppShell.vue'
import { listProjects, type Project } from '@/api'

const projects = ref<Project[]>([])

const groups = computed(() => {
  const map = new Map<string, Project[]>()
  for (const project of projects.value) {
    const key = project.owner_display_name || project.owner_user_id
    map.set(key, [...(map.get(key) || []), project])
  }
  return Array.from(map.entries()).map(([owner, items]) => ({ owner, projects: items }))
})

onMounted(async () => {
  projects.value = await listProjects()
})
</script>

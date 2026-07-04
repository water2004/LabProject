<template>
  <AppShell>
    <div class="flex items-center justify-between mb-5">
      <div>
        <h1 class="text-xl font-semibold m-0">项目管理</h1>
        <p class="text-sm text-[var(--color-text-secondary)] m-0 mt-1">按负责人查看全部实验项目</p>
      </div>
    </div>

    <div class="flex gap-4">
      <!-- Left: owner list -->
      <div class="w-60 flex-shrink-0 bg-[var(--color-surface)] border border-[var(--color-border)] rounded-lg overflow-hidden">
        <div
          v-for="group in groups"
          :key="group.owner"
          class="px-4 py-3 cursor-pointer border-b border-[var(--color-border)] last:border-b-0 transition-colors hover:bg-[var(--color-bg)]"
          :class="{ 'bg-[var(--color-primary)] text-white hover:bg-[var(--color-primary)]': selectedOwner === group.owner }"
          @click="selectedOwner = group.owner"
        >
          <div class="font-medium text-sm">{{ group.owner || '未知负责人' }}</div>
          <div class="text-xs mt-0.5 opacity-70">{{ group.projects.length }} 个项目</div>
        </div>
      </div>

      <!-- Right: project cards -->
      <div class="flex-1 min-w-0">
        <div class="grid gap-4 grid-cols-[repeat(auto-fill,minmax(300px,1fr))]">
          <div
            v-for="project in selectedProjects"
            :key="project.id"
            class="bg-[var(--color-surface)] border border-[var(--color-border)] rounded-lg p-5 hover:shadow-md transition-shadow border-l-4"
            :style="{ borderLeftColor: cardColor(project.id) }"
          >
            <div class="flex items-start justify-between mb-3">
              <h3 class="text-base font-semibold m-0 truncate flex-1">{{ project.name }}</h3>
              <el-tag size="small" :type="project.status === 'archived' ? 'info' : 'success'">
                {{ project.status === 'archived' ? '已归档' : '进行中' }}
              </el-tag>
            </div>
            <div class="flex items-center gap-4 text-xs text-[var(--color-text-secondary)] mb-3">
              <span>v{{ project.head_commit_no }}</span>
              <span>{{ project.file_count }} 个文件</span>
              <span>{{ project.member_count }} 人共享</span>
            </div>
            <div class="flex gap-2">
              <router-link :to="`/dashboard/projects/${project.id}`">
                <el-button size="small" type="primary">打开</el-button>
              </router-link>
              <el-button size="small" @click="exportProject(project.id)">导出</el-button>
            </div>
          </div>
          <div v-if="selectedProjects.length === 0"
            class="col-span-full py-16 text-center text-[var(--color-text-secondary)]">
            暂无项目
          </div>
        </div>
      </div>
    </div>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import AppShell from '@/components/AppShell.vue'
import { listProjects, exportProject as downloadProject, type Project } from '@/api'

const projects = ref<Project[]>([])
const selectedOwner = ref('')

const CARD_COLORS = ['#409eff', '#67c23a', '#e6a23c', '#f56c6c', '#909399', '#337ecc', '#529b2e', '#b88230']

function cardColor(id: string) {
  let hash = 0
  for (let i = 0; i < id.length; i++) hash = (hash * 31 + id.charCodeAt(i)) | 0
  return CARD_COLORS[Math.abs(hash) % CARD_COLORS.length]
}

const groups = computed(() => {
  const map = new Map<string, Project[]>()
  for (const project of projects.value) {
    const key = project.owner_display_name || project.owner_user_id
    map.set(key, [...(map.get(key) || []), project])
  }
  return Array.from(map.entries()).map(([owner, items]) => ({ owner, projects: items }))
})

const selectedProjects = computed(() => {
  if (!selectedOwner.value) return []
  const group = groups.value.find(g => g.owner === selectedOwner.value)
  return group?.projects || []
})

onMounted(async () => {
  projects.value = await listProjects()
  if (groups.value.length > 0) {
    selectedOwner.value = groups.value[0].owner
  }
})

async function exportProject(projectId: string) {
  try {
    const blob = await downloadProject(projectId)
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `project-${projectId}.zip`
    link.click()
    URL.revokeObjectURL(url)
    ElMessage.success('导出成功')
  } catch {
    ElMessage.error('导出失败')
  }
}
</script>

<template>
  <AppShell>
    <div class="flex items-start justify-between mb-6 gap-3">
      <div>
        <h1 class="text-2xl font-semibold tracking-tight text-[var(--color-text)]">项目管理</h1>
        <p class="text-sm text-[var(--color-text-secondary)] mt-1">按负责人查看全部实验项目</p>
      </div>
      <div class="flex items-center gap-2">
        <el-radio-group v-model="viewMode" size="small">
          <el-radio-button label="grouped" value="grouped">按负责人</el-radio-button>
          <el-radio-button label="all" value="all">全部项目</el-radio-button>
        </el-radio-group>
      </div>
    </div>

    <div v-loading="loading" class="min-h-[400px]">
      <!-- Grouped view -->
      <div v-if="viewMode === 'grouped'" class="flex flex-col lg:flex-row gap-4">
        <!-- Owner list -->
        <aside class="lg:w-72 shrink-0 card overflow-hidden">
          <div class="px-4 py-3 border-b border-[var(--color-border)] flex items-center justify-between">
            <span class="text-xs font-medium text-[var(--color-text-secondary)] uppercase tracking-wider">
              负责人 ({{ groups.length }})
            </span>
          </div>
          <div class="max-h-[600px] overflow-y-auto">
            <button
              v-for="group in groups" :key="group.owner"
              type="button"
              class="w-full flex items-center gap-3 px-4 py-3 border-b border-[var(--color-border)] last:border-b-0 text-left transition-colors focus:outline-none"
              :class="selectedOwner === group.owner
                ? 'bg-[var(--color-accent-subtle)]'
                : 'hover:bg-[var(--color-surface-hover)]'"
              @click="selectedOwner = group.owner"
            >
              <Avatar :name="group.owner" :seed="group.ownerUserId" :src="group.ownerAvatarUrl" :size="32" />
              <div class="flex-1 min-w-0">
                <div class="text-sm font-medium text-[var(--color-text)] truncate">{{ group.owner }}</div>
                <div class="text-xs text-[var(--color-text-tertiary)] mt-0.5">
                  {{ group.projects.length }} 个项目
                </div>
              </div>
            </button>
          </div>
        </aside>

        <!-- Selected owner's projects -->
        <div class="flex-1 min-w-0">
          <div v-if="selectedProjects.length" class="grid gap-4 grid-cols-1 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
            <ProjectCard
              v-for="project in selectedProjects"
              :key="project.id"
              :project="project"
              @open="openProject"
            />
          </div>
          <div v-else class="card p-16 text-center text-sm text-[var(--color-text-secondary)]">
            {{ selectedOwner ? '该负责人下没有项目' : '选择左侧一位负责人查看项目' }}
          </div>
        </div>
      </div>

      <!-- Flat view -->
      <div v-else class="grid gap-4 grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
        <ProjectCard
          v-for="project in projects"
          :key="project.id"
          :project="project"
          @open="openProject"
        />
      </div>

      <LoadMore
        v-if="projects.length > 0"
        :has-next="hasNext"
        :loading="loadingMore"
        @load="loadMore"
      />
    </div>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import AppShell from '@/components/AppShell.vue'
import ProjectCard from '@/components/project/ProjectCard.vue'
import Avatar from '@/components/common/Avatar.vue'
import LoadMore from '@/components/common/LoadMore.vue'
import { listProjects, type Project } from '@/api'
import { useCursorPagination } from '@/composables/useCursorPagination'

const router = useRouter()
const {
  items: projects,
  loading,
  loadingMore,
  hasNext,
  loadFirst,
  loadMore,
} = useCursorPagination<Project>({
  fetchPage: (params) => listProjects(params),
  pageSize: 30,
})
const viewMode = ref<'grouped' | 'all'>('grouped')
const selectedOwner = ref('')

const groups = computed(() => {
  const map = new Map<string, Project[]>()
  for (const p of projects.value) {
    const key = p.owner_display_name || p.owner_user_id
    map.set(key, [...(map.get(key) || []), p])
  }
  return Array.from(map.entries()).map(([owner, items]) => ({
    owner,
    projects: items,
    ownerUserId: items[0]?.owner_user_id ?? owner,
    ownerAvatarUrl: items[0]?.owner_avatar_url,
  }))
})

const selectedProjects = computed(() => {
  if (!selectedOwner.value) return []
  return groups.value.find((g) => g.owner === selectedOwner.value)?.projects || []
})

onMounted(loadFirst)

// Pick a default owner once the first page arrives, but don't clobber the
// user's selection if they've already clicked one.
watch(groups, (g) => {
  if (!selectedOwner.value && g.length > 0) selectedOwner.value = g[0].owner
})

function openProject(project: Project) {
  router.push(`/dashboard/projects/${project.id}`)
}
</script>

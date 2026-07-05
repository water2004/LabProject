<template>
  <AppShell>
    <!-- Header -->
    <div class="flex flex-col sm:flex-row sm:items-end sm:justify-between gap-4 mb-6">
      <div>
        <h1 class="text-2xl font-semibold tracking-tight text-[var(--color-text)]">我的项目</h1>
        <p class="text-sm text-[var(--color-text-secondary)] mt-1">负责和共享给你的实验项目</p>
      </div>
      <div class="flex gap-2">
        <el-button type="primary" size="default" @click="createDialog = true">
          <el-icon class="mr-1"><Plus /></el-icon>新建项目
        </el-button>
      </div>
    </div>

    <!-- Filters -->
    <div class="flex flex-col sm:flex-row gap-3 mb-5">
      <el-input v-model="filterText" placeholder="搜索项目名称..." clearable class="sm:max-w-sm">
        <template #prefix>
          <el-icon><Search /></el-icon>
        </template>
      </el-input>
      <el-select v-model="filterScope" placeholder="范围" class="sm:!w-40">
        <el-option label="全部" value="all" />
        <el-option label="我负责的" value="owned" />
        <el-option label="共享给我的" value="shared" />
      </el-select>
      <el-select v-model="filterStatus" placeholder="状态" class="sm:!w-32">
        <el-option label="进行中" value="active" />
        <el-option label="已归档" value="archived" />
        <el-option label="全部" value="all" />
      </el-select>
    </div>

    <!-- Grid -->
    <div v-loading="loading" class="min-h-[300px]">
      <div v-if="filteredProjects.length" class="grid gap-4 grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
        <ProjectCard
          v-for="project in filteredProjects"
          :key="project.id"
          :project="project"
          @open="openProject"
        />
      </div>
      <div v-else-if="!loading && projects.length === 0" class="flex flex-col items-center justify-center py-20 text-center">
        <div class="w-16 h-16 rounded-full flex items-center justify-center mb-4"
             style="background: var(--color-accent-subtle);">
          <el-icon :size="28" class="text-[var(--color-accent)]"><FolderOpened /></el-icon>
        </div>
        <h3 class="text-base font-medium text-[var(--color-text)] mb-1">还没有项目</h3>
        <p class="text-sm text-[var(--color-text-secondary)] mb-5">
          创建第一个项目开始记录你的实验数据
        </p>
        <el-button type="primary" @click="createDialog = true">
          <el-icon class="mr-1"><Plus /></el-icon>创建第一个项目
        </el-button>
      </div>
      <div v-else-if="!loading && filteredProjects.length === 0" class="py-16 text-center">
        <p class="text-sm text-[var(--color-text-secondary)]">当前筛选条件下没有匹配的项目</p>
        <p v-if="hasNext" class="text-xs text-[var(--color-text-tertiary)] mt-2">
          可能匹配的项目还在下一页 — 继续加载后再筛选
        </p>
      </div>

      <LoadMore
        v-if="projects.length > 0"
        :has-next="hasNext"
        :loading="loadingMore"
        @load="loadMore"
      />
    </div>

    <!-- Create dialog -->
    <el-dialog v-model="createDialog" title="新建项目" width="560px">
      <el-form label-position="top">
        <el-form-item label="项目名称">
          <el-input v-model="form.name" placeholder="输入项目名称" size="large" />
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="form.description" type="textarea" :rows="2" placeholder="简短描述项目内容" />
        </el-form-item>
        <el-form-item label="初始 Markdown">
          <el-input v-model="form.initial_markdown" type="textarea" :rows="8" style="font-family: var(--font-mono); font-size: 13px;" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createDialog = false">取消</el-button>
        <el-button type="primary" :loading="creating" @click="submitCreate">创建项目</el-button>
      </template>
    </el-dialog>
  </AppShell>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Plus, Search, FolderOpened } from '@element-plus/icons-vue'
import AppShell from '@/components/AppShell.vue'
import ProjectCard from '@/components/project/ProjectCard.vue'
import LoadMore from '@/components/common/LoadMore.vue'
import { createProject, listProjects, type Project } from '@/api'
import { useCursorPagination } from '@/composables/useCursorPagination'

const router = useRouter()
const {
  items: projects,
  loading,
  loadingMore,
  hasNext,
  loadFirst,
  loadMore,
  reset,
} = useCursorPagination<Project>({
  fetchPage: (params) => listProjects(params),
  pageSize: 24,
})

const createDialog = ref(false)
const creating = ref(false)
const form = reactive({ name: '', description: '', initial_markdown: '# 项目记录\n' })

const filterText = ref('')
const filterScope = ref('all')
const filterStatus = ref('active')

const filteredProjects = computed(() => {
  return projects.value.filter((p) => {
    if (filterText.value && !p.name.toLowerCase().includes(filterText.value.toLowerCase())) return false
    if (filterScope.value === 'owned' && p.my_access_level !== 'owner') return false
    if (filterScope.value === 'shared' && p.my_access_level === 'owner') return false
    if (filterStatus.value !== 'all' && p.status !== filterStatus.value) return false
    return true
  })
})

onMounted(loadFirst)

function openProject(project: Project) {
  router.push(`/dashboard/projects/${project.id}`)
}

async function submitCreate() {
  if (!form.name.trim()) {
    ElMessage.warning('请输入项目名称')
    return
  }
  creating.value = true
  try {
    const project = await createProject(form)
    ElMessage.success('项目已创建')
    createDialog.value = false
    await reset()
    await router.push(`/dashboard/projects/${project.id}`)
  } catch { ElMessage.error('创建失败') } finally { creating.value = false }
}
</script>

<template>
  <AppShell>
    <div class="flex items-center justify-between mb-5">
      <div>
        <h1 class="text-xl font-semibold m-0">我的项目</h1>
        <p class="text-sm text-[var(--color-text-secondary)] m-0 mt-1">负责和共享给你的实验项目</p>
      </div>
      <el-button type="primary" @click="createDialog = true">新建项目</el-button>
    </div>

    <div v-loading="loading" class="grid gap-4 grid-cols-[repeat(auto-fill,minmax(320px,1fr))]">
      <div
        v-for="project in projects"
        :key="project.id"
        class="bg-[var(--color-surface)] border border-[var(--color-border)] rounded-lg p-5 cursor-pointer hover:shadow-md transition-shadow border-l-4"
        :style="{ borderLeftColor: cardColor(project.id) }"
        @click="openProject(project)"
      >
        <div class="flex items-start justify-between mb-3">
          <h3 class="text-base font-semibold m-0 truncate flex-1">{{ project.name }}</h3>
          <el-tag size="small" :type="project.status === 'archived' ? 'info' : 'success'">
            {{ project.status === 'archived' ? '已归档' : '进行中' }}
          </el-tag>
        </div>
        <p class="text-sm text-[var(--color-text-secondary)] mb-4 line-clamp-2" v-if="project.description">
          {{ project.description }}
        </p>
        <div class="flex items-center gap-4 text-xs text-[var(--color-text-secondary)]">
          <span class="flex items-center gap-1">
            <el-icon :size="14"><User /></el-icon>
            {{ project.owner_display_name }}
          </span>
          <span>v{{ project.head_commit_no }}</span>
          <span>{{ project.file_count }} 个文件</span>
          <span class="ml-auto">{{ accessLabel(project.my_access_level) }}</span>
        </div>
      </div>

      <div v-if="!loading && projects.length === 0"
        class="col-span-full flex flex-col items-center justify-center py-16 text-[var(--color-text-secondary)]">
        <p class="text-base mb-3">还没有项目</p>
        <el-button type="primary" @click="createDialog = true">创建第一个项目</el-button>
      </div>
    </div>

    <el-dialog v-model="createDialog" title="新建项目" width="560px">
      <el-form label-position="top">
        <el-form-item label="项目名称">
          <el-input v-model="form.name" placeholder="输入项目名称" />
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="form.description" type="textarea" :rows="2" placeholder="简短描述项目内容" />
        </el-form-item>
        <el-form-item label="初始 Markdown">
          <el-input v-model="form.initial_markdown" type="textarea" :rows="8" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createDialog = false">取消</el-button>
        <el-button type="primary" :loading="creating" @click="submitCreate">创建</el-button>
      </template>
    </el-dialog>
  </AppShell>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { User } from '@element-plus/icons-vue'
import AppShell from '@/components/AppShell.vue'
import { createProject, listProjects, type Project } from '@/api'

const router = useRouter()
const projects = ref<Project[]>([])
const loading = ref(false)
const createDialog = ref(false)
const creating = ref(false)
const form = reactive({ name: '', description: '', initial_markdown: '# 项目记录\n' })

const CARD_COLORS = ['#409eff', '#67c23a', '#e6a23c', '#f56c6c', '#909399', '#337ecc', '#529b2e', '#b88230']

function cardColor(id: string) {
  let hash = 0
  for (let i = 0; i < id.length; i++) hash = (hash * 31 + id.charCodeAt(i)) | 0
  return CARD_COLORS[Math.abs(hash) % CARD_COLORS.length]
}

function accessLabel(level: string) {
  if (level === 'owner') return '负责人'
  if (level === 'editor') return '编辑'
  if (level === 'viewer') return '只读'
  return level
}

onMounted(load)

async function load() {
  loading.value = true
  try { projects.value = await listProjects() } finally { loading.value = false }
}

function openProject(project: Project) {
  router.push(`/dashboard/projects/${project.id}`)
}

async function submitCreate() {
  creating.value = true
  try {
    const project = await createProject(form)
    ElMessage.success('项目已创建')
    createDialog.value = false
    await router.push(`/dashboard/projects/${project.id}`)
  } catch { ElMessage.error('创建失败') } finally { creating.value = false }
}
</script>

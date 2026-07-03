<template>
  <AppShell>
    <div class="toolbar">
      <div>
        <h1>我的项目</h1>
        <p>负责和共享给你的实验项目</p>
      </div>
      <el-button type="primary" @click="createDialog = true">新建项目</el-button>
    </div>

    <div class="panel">
      <el-table :data="projects" v-loading="loading" @row-dblclick="openProject">
        <el-table-column prop="name" label="项目名称" min-width="220" />
        <el-table-column prop="owner_display_name" label="负责人" width="160" />
        <el-table-column prop="my_access_level" label="我的权限" width="120" />
        <el-table-column prop="head_commit_no" label="版本" width="90" />
        <el-table-column prop="file_count" label="文件" width="90" />
        <el-table-column label="操作" width="120">
          <template #default="{ row }">
            <el-button link type="primary" @click="openProject(row)">打开</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <el-dialog v-model="createDialog" title="新建项目" width="560px">
      <el-form label-position="top">
        <el-form-item label="项目名称">
          <el-input v-model="form.name" />
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="form.description" type="textarea" />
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
import AppShell from '@/components/AppShell.vue'
import { createProject, listProjects, type Project } from '@/api'

const router = useRouter()
const projects = ref<Project[]>([])
const loading = ref(false)
const createDialog = ref(false)
const creating = ref(false)
const form = reactive({
  name: '',
  description: '',
  initial_markdown: '# 项目记录\n',
})

onMounted(load)

async function load() {
  loading.value = true
  try {
    projects.value = await listProjects()
  } finally {
    loading.value = false
  }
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
  } catch {
    ElMessage.error('创建失败')
  } finally {
    creating.value = false
  }
}
</script>

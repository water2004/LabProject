<template>
  <AppShell>
    <div class="flex items-center justify-between mb-5">
      <div>
        <h1 class="text-xl font-semibold m-0">用户管理</h1>
        <p class="text-sm text-[var(--color-text-secondary)] m-0 mt-1">管理员创建和管理项目负责人账号</p>
      </div>
      <el-button type="primary" @click="createDialogVisible = true">创建负责人</el-button>
    </div>

    <div class="bg-[var(--color-surface)] border border-[var(--color-border)] rounded-lg p-5">
      <el-table :data="users" v-loading="loading">
        <el-table-column prop="display_name" label="姓名" min-width="160" />
        <el-table-column prop="email" label="邮箱" min-width="220" />
        <el-table-column label="用户类型" width="140">
          <template #default="{ row }">
            <el-tag :type="row.roles.includes('admin') ? 'danger' : 'success'">
              {{ roleLabel(row.roles[0]) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="row.status === 'active' ? 'success' : 'info'">
              {{ row.status === 'active' ? '启用' : '禁用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="220">
          <template #default="{ row }">
            <el-button link type="primary" :disabled="row.id === me?.id" @click="openReset(row)">重置密码</el-button>
            <el-button
              link
              :type="row.status === 'active' ? 'warning' : 'success'"
              :disabled="row.id === me?.id"
              @click="toggleStatus(row)"
            >
              {{ row.status === 'active' ? '禁用' : '启用' }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <el-dialog v-model="createDialogVisible" title="创建项目负责人" width="420px">
      <el-form label-position="top">
        <el-form-item label="姓名">
          <el-input v-model="createForm.display_name" autocomplete="name" />
        </el-form-item>
        <el-form-item label="邮箱">
          <el-input v-model="createForm.email" autocomplete="username" />
        </el-form-item>
        <el-form-item label="初始密码（请告知负责人）">
          <el-input v-model="createForm.password" type="password" autocomplete="new-password" show-password />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="createLeader">创建</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="resetDialogVisible" title="重置密码" width="420px">
      <el-form label-position="top">
        <el-form-item label="新密码">
          <el-input v-model="resetPasswordValue" type="password" autocomplete="new-password" show-password />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="resetDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="resetPassword">保存</el-button>
      </template>
    </el-dialog>
  </AppShell>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import AppShell from '@/components/AppShell.vue'
import { createProjectLeader, listUsers, resetUserPassword, updateUserStatus, type User } from '@/api'
import { loadCurrentUser } from '@/session'

const users = ref<User[]>([])
const me = ref<User | null>(null)
const loading = ref(false)
const saving = ref(false)
const createDialogVisible = ref(false)
const resetDialogVisible = ref(false)
const resetTarget = ref<User | null>(null)
const resetPasswordValue = ref('')
const createForm = reactive({ display_name: '', email: '', password: '' })

onMounted(async () => {
  me.value = await loadCurrentUser()
  await loadUsers()
})

async function loadUsers() {
  loading.value = true
  try { users.value = await listUsers() } finally { loading.value = false }
}

async function createLeader() {
  saving.value = true
  try {
    await createProjectLeader({ ...createForm })
    ElMessage.success('负责人已创建')
    createDialogVisible.value = false
    createForm.display_name = ''
    createForm.email = ''
    createForm.password = ''
    await loadUsers()
  } catch { ElMessage.error('创建失败') } finally { saving.value = false }
}

function openReset(user: User) {
  resetTarget.value = user
  resetPasswordValue.value = ''
  resetDialogVisible.value = true
}

async function resetPassword() {
  if (!resetTarget.value) return
  saving.value = true
  try {
    await resetUserPassword(resetTarget.value.id, resetPasswordValue.value)
    ElMessage.success('密码已重置')
    resetDialogVisible.value = false
  } catch { ElMessage.error('重置失败') } finally { saving.value = false }
}

async function toggleStatus(user: User) {
  const next = user.status === 'active' ? 'disabled' : 'active'
  try {
    await updateUserStatus(user.id, next)
    user.status = next
    ElMessage.success(next === 'active' ? '账号已启用' : '账号已禁用')
  } catch { ElMessage.error('状态更新失败') }
}

function roleLabel(role: string) {
  if (role === 'admin') return '管理员'
  if (role === 'project_leader') return '负责人'
  return role || '未分配'
}
</script>

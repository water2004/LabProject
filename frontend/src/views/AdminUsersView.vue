<template>
  <AppShell>
    <div class="flex items-start justify-between mb-6 gap-3">
      <div>
        <h1 class="text-2xl font-semibold tracking-tight text-[var(--color-text)]">用户管理</h1>
        <p class="text-sm text-[var(--color-text-secondary)] mt-1">
          创建和管理项目负责人账号
        </p>
      </div>
      <el-button type="primary" @click="createDialogVisible = true">
        <el-icon class="mr-1"><Plus /></el-icon>创建负责人
      </el-button>
    </div>

    <!-- Filter -->
    <div class="flex gap-3 mb-4">
      <el-input v-model="filterText" placeholder="搜索姓名或邮箱..." clearable class="sm:max-w-sm">
        <template #prefix>
          <el-icon><Search /></el-icon>
        </template>
      </el-input>
      <el-select v-model="filterRole" class="sm:!w-40">
        <el-option label="所有用户" value="all" />
        <el-option label="管理员" value="admin" />
        <el-option label="负责人" value="project_leader" />
      </el-select>
    </div>

    <!-- User list -->
    <div v-loading="loading" class="space-y-2 min-h-[300px]">
      <div v-for="user in filteredUsers" :key="user.id" class="card p-4 flex items-center gap-4">
        <Avatar :name="user.display_name" :seed="user.id" :src="user.avatar_url" :size="40" />
        <div class="flex-1 min-w-0">
          <div class="flex items-center gap-2 flex-wrap">
            <span class="text-sm font-medium text-[var(--color-text)]">{{ user.display_name }}</span>
            <span class="badge" :class="user.roles.includes('admin') ? 'badge-danger' : 'badge-accent'">
              {{ roleLabel(user.roles[0]) }}
            </span>
            <span class="inline-flex items-center gap-1 text-xs text-[var(--color-text-secondary)]">
              <span class="status-dot" :class="user.status === 'active' ? 'status-dot-success' : 'status-dot-neutral'" />
              {{ user.status === 'active' ? '启用' : '禁用' }}
            </span>
          </div>
          <div class="text-xs text-[var(--color-text-tertiary)] mt-1 truncate">{{ user.email }}</div>
        </div>
        <div class="flex items-center gap-1 shrink-0">
          <el-button
            text
            :disabled="user.id === me?.id"
            @click="openReset(user)"
          >重置密码</el-button>
          <el-button
            text
            :type="user.status === 'active' ? 'warning' : 'success'"
            :disabled="user.id === me?.id"
            @click="toggleStatus(user)"
          >
            {{ user.status === 'active' ? '禁用' : '启用' }}
          </el-button>
        </div>
      </div>
      <div v-if="!loading && filteredUsers.length === 0"
           class="card p-12 text-center text-sm text-[var(--color-text-secondary)]">
        没有匹配的用户
      </div>

      <LoadMore
        v-if="users.length > 0"
        :has-next="hasNext"
        :loading="loadingMore"
        @load="loadMore"
      />
    </div>

    <!-- Create dialog -->
    <el-dialog v-model="createDialogVisible" title="创建项目负责人" width="440px">
      <el-form label-position="top">
        <el-form-item label="姓名">
          <el-input v-model="createForm.display_name" size="large" autocomplete="name" />
        </el-form-item>
        <el-form-item label="邮箱">
          <el-input v-model="createForm.email" size="large" autocomplete="username" placeholder="you@example.com" />
        </el-form-item>
        <el-form-item label="初始密码（请告知负责人）">
          <el-input v-model="createForm.password" size="large" type="password" autocomplete="new-password" show-password />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="createLeader">创建</el-button>
      </template>
    </el-dialog>

    <!-- Reset password dialog -->
    <el-dialog v-model="resetDialogVisible" title="重置密码" width="440px">
      <p class="text-sm text-[var(--color-text-secondary)] mb-3">
        为 <span class="font-medium text-[var(--color-text)]">{{ resetTarget?.display_name }}</span> 设置新密码
      </p>
      <el-form label-position="top">
        <el-form-item label="新密码">
          <el-input v-model="resetPasswordValue" size="large" type="password" autocomplete="new-password" show-password />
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
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Plus, Search } from '@element-plus/icons-vue'
import AppShell from '@/components/AppShell.vue'
import Avatar from '@/components/common/Avatar.vue'
import LoadMore from '@/components/common/LoadMore.vue'
import { createProjectLeader, listUsers, resetUserPassword, updateUserStatus, type User } from '@/api'
import { loadCurrentUser } from '@/session'
import { useCursorPagination } from '@/composables/useCursorPagination'

const {
  items: users,
  loading,
  loadingMore,
  hasNext,
  loadFirst,
  loadMore,
  reset: resetUsers,
} = useCursorPagination<User>({
  fetchPage: (params) => listUsers(params),
  pageSize: 30,
})
const me = ref<User | null>(null)
const saving = ref(false)
const createDialogVisible = ref(false)
const resetDialogVisible = ref(false)
const resetTarget = ref<User | null>(null)
const resetPasswordValue = ref('')
const createForm = reactive({ display_name: '', email: '', password: '' })
const filterText = ref('')
const filterRole = ref<'all' | 'admin' | 'project_leader'>('all')

const filteredUsers = computed(() => {
  return users.value.filter((u) => {
    const t = filterText.value.toLowerCase()
    if (t && !u.display_name.toLowerCase().includes(t) && !u.email.toLowerCase().includes(t)) return false
    if (filterRole.value !== 'all' && !u.roles.includes(filterRole.value)) return false
    return true
  })
})

onMounted(async () => {
  me.value = await loadCurrentUser()
  await loadFirst()
})

async function createLeader() {
  if (!createForm.display_name.trim() || !createForm.email.trim() || !createForm.password.trim()) {
    ElMessage.warning('请填写完整信息')
    return
  }
  saving.value = true
  try {
    await createProjectLeader({ ...createForm })
    ElMessage.success('负责人已创建')
    createDialogVisible.value = false
    createForm.display_name = ''
    createForm.email = ''
    createForm.password = ''
    await resetUsers()
  } catch { ElMessage.error('创建失败') } finally { saving.value = false }
}

function openReset(user: User) {
  resetTarget.value = user
  resetPasswordValue.value = ''
  resetDialogVisible.value = true
}

async function resetPassword() {
  if (!resetTarget.value || !resetPasswordValue.value.trim()) return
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

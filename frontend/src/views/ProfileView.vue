<template>
  <AppShell>
    <!-- Header with avatar -->
    <div class="mb-6 flex items-center gap-4">
      <Avatar :name="me?.display_name" :seed="me?.id" :size="64" />
      <div class="flex-1 min-w-0">
        <h1 class="text-2xl font-semibold tracking-tight text-[var(--color-text)]">
          {{ me?.display_name || '账号' }}
        </h1>
        <p class="text-sm text-[var(--color-text-secondary)] mt-1">
          {{ me?.email }} · <span class="badge" :class="me?.roles?.includes('admin') ? 'badge-danger' : 'badge-accent'">{{ roleLabel(me?.roles?.[0]) }}</span>
        </p>
      </div>
      <el-button @click="refreshLogin" :loading="refreshing" plain>
        <el-icon class="mr-1"><Refresh /></el-icon>刷新登录
      </el-button>
    </div>

    <div class="grid gap-4 md:grid-cols-2">
      <!-- Basic info -->
      <section class="card p-6">
        <h2 class="text-base font-semibold text-[var(--color-text)] mb-4">基本信息</h2>
        <el-form label-position="top" @submit.prevent="saveProfile">
          <el-form-item label="姓名">
            <el-input v-model="profileForm.display_name" size="large" autocomplete="name" />
          </el-form-item>
          <el-form-item label="邮箱">
            <el-input v-model="profileForm.email" size="large" autocomplete="username" />
          </el-form-item>
          <el-button type="primary" :loading="savingProfile" @click="saveProfile">保存修改</el-button>
        </el-form>
      </section>

      <!-- Password -->
      <section class="card p-6">
        <h2 class="text-base font-semibold text-[var(--color-text)] mb-4">修改密码</h2>
        <el-form label-position="top" @submit.prevent="savePassword">
          <el-form-item label="当前密码">
            <el-input v-model="passwordForm.current_password" size="large" type="password" autocomplete="current-password" show-password />
          </el-form-item>
          <el-form-item label="新密码">
            <el-input v-model="passwordForm.new_password" size="large" type="password" autocomplete="new-password" show-password />
          </el-form-item>
          <el-button type="primary" :loading="savingPassword" @click="savePassword">更新密码</el-button>
        </el-form>
      </section>
    </div>
  </AppShell>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Refresh } from '@element-plus/icons-vue'
import AppShell from '@/components/AppShell.vue'
import Avatar from '@/components/common/Avatar.vue'
import { changeMyPassword, refreshAuth, updateMe, type User } from '@/api'
import { loadCurrentUser, setCurrentUser } from '@/session'

const me = ref<User | null>(null)
const savingProfile = ref(false)
const savingPassword = ref(false)
const refreshing = ref(false)
const profileForm = reactive({ display_name: '', email: '' })
const passwordForm = reactive({ current_password: '', new_password: '' })

onMounted(loadMe)

async function loadMe() {
  me.value = await loadCurrentUser()
  profileForm.display_name = me.value.display_name
  profileForm.email = me.value.email
}

async function saveProfile() {
  savingProfile.value = true
  try {
    me.value = await updateMe({ display_name: profileForm.display_name, email: profileForm.email })
    setCurrentUser(me.value)
    profileForm.display_name = me.value.display_name
    profileForm.email = me.value.email
    ElMessage.success('账号信息已保存')
  } catch { ElMessage.error('保存失败') } finally { savingProfile.value = false }
}

async function savePassword() {
  if (!passwordForm.current_password || !passwordForm.new_password) {
    ElMessage.warning('请填写当前密码和新密码')
    return
  }
  savingPassword.value = true
  try {
    await changeMyPassword({ ...passwordForm })
    passwordForm.current_password = ''
    passwordForm.new_password = ''
    ElMessage.success('密码已更新')
  } catch { ElMessage.error('密码更新失败') } finally { savingPassword.value = false }
}

async function refreshLogin() {
  refreshing.value = true
  try {
    await refreshAuth()
    ElMessage.success('登录状态已刷新')
  } catch { ElMessage.error('刷新失败') } finally { refreshing.value = false }
}

function roleLabel(role?: string) {
  if (role === 'admin') return '管理员'
  if (role === 'project_leader') return '负责人'
  return '未分配'
}
</script>

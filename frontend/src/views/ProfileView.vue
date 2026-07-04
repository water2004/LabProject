<template>
  <AppShell>
    <div class="flex items-center justify-between mb-5">
      <div>
        <h1 class="text-xl font-semibold m-0">个人账号</h1>
        <p class="text-sm text-[var(--color-text-secondary)] m-0 mt-1">维护登录邮箱、显示姓名和密码</p>
      </div>
      <el-button @click="refreshLogin" :loading="refreshing">刷新登录</el-button>
    </div>

    <div class="grid gap-4 md:grid-cols-2">
      <section class="bg-[var(--color-surface)] border border-[var(--color-border)] rounded-lg p-5">
        <h2 class="text-lg font-semibold mb-4">基本信息</h2>
        <el-form label-position="top" @submit.prevent="saveProfile">
          <el-form-item label="姓名">
            <el-input v-model="profileForm.display_name" autocomplete="name" />
          </el-form-item>
          <el-form-item label="邮箱">
            <el-input v-model="profileForm.email" autocomplete="username" />
          </el-form-item>
          <el-form-item label="用户类型">
            <el-tag>{{ roleLabel(me?.roles[0]) }}</el-tag>
          </el-form-item>
          <el-button type="primary" :loading="savingProfile" @click="saveProfile">保存</el-button>
        </el-form>
      </section>

      <section class="bg-[var(--color-surface)] border border-[var(--color-border)] rounded-lg p-5">
        <h2 class="text-lg font-semibold mb-4">修改密码</h2>
        <el-form label-position="top" @submit.prevent="savePassword">
          <el-form-item label="当前密码">
            <el-input v-model="passwordForm.current_password" type="password" autocomplete="current-password" show-password />
          </el-form-item>
          <el-form-item label="新密码">
            <el-input v-model="passwordForm.new_password" type="password" autocomplete="new-password" show-password />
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
import AppShell from '@/components/AppShell.vue'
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
  } catch {
    ElMessage.error('保存失败')
  } finally {
    savingProfile.value = false
  }
}

async function savePassword() {
  savingPassword.value = true
  try {
    await changeMyPassword({ ...passwordForm })
    passwordForm.current_password = ''
    passwordForm.new_password = ''
    ElMessage.success('密码已更新')
  } catch {
    ElMessage.error('密码更新失败')
  } finally {
    savingPassword.value = false
  }
}

async function refreshLogin() {
  refreshing.value = true
  try {
    await refreshAuth()
    ElMessage.success('登录状态已刷新')
  } catch {
    ElMessage.error('刷新失败')
  } finally {
    refreshing.value = false
  }
}

function roleLabel(role?: string) {
  if (role === 'admin') return '管理员'
  if (role === 'project_leader') return '负责人'
  return '未分配'
}
</script>

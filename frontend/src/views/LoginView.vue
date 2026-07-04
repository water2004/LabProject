<template>
  <div class="min-h-screen relative flex items-center justify-center p-6 overflow-hidden bg-[var(--color-bg)]">
    <!-- Ambient background: subtle radial gradients + grid -->
    <div class="pointer-events-none absolute inset-0" aria-hidden="true">
      <div class="absolute -top-40 -right-40 w-[500px] h-[500px] rounded-full opacity-30 blur-3xl"
           style="background: radial-gradient(circle, var(--color-accent), transparent 70%);" />
      <div class="absolute -bottom-40 -left-40 w-[500px] h-[500px] rounded-full opacity-20 blur-3xl"
           style="background: radial-gradient(circle, #a855f7, transparent 70%);" />
    </div>

    <div class="relative w-full max-w-[400px]">
      <!-- Brand -->
      <div class="flex flex-col items-center mb-8">
        <span class="inline-flex items-center justify-center w-12 h-12 rounded-xl bg-gradient-to-br from-[var(--color-accent)] to-purple-500 text-white text-lg font-bold shadow-lg">
          L
        </span>
        <h1 class="mt-4 text-2xl font-semibold tracking-tight text-[var(--color-text)]">LabProject</h1>
        <p class="mt-1 text-sm text-[var(--color-text-secondary)]">实验室项目管理系统</p>
      </div>

      <!-- Card -->
      <div class="card p-6 sm:p-8" style="box-shadow: var(--shadow-lg);">
        <el-skeleton v-if="checking" :rows="4" animated />
        <template v-else>
          <div class="mb-5">
            <h2 class="text-lg font-semibold text-[var(--color-text)]">
              {{ initialized ? '登录到你的账号' : '创建首个管理员' }}
            </h2>
            <p class="text-sm text-[var(--color-text-secondary)] mt-1">
              {{ initialized ? '输入邮箱和密码继续' : '这是系统的第一位用户，将获得管理员权限' }}
            </p>
          </div>

          <el-form label-position="top" @submit.prevent="submit">
            <el-form-item v-if="!initialized" label="管理员姓名">
              <el-input v-model="displayName" size="large" autocomplete="name" />
            </el-form-item>
            <el-form-item label="邮箱">
              <el-input v-model="email" size="large" autocomplete="username" placeholder="you@example.com" />
            </el-form-item>
            <el-form-item label="密码">
              <el-input v-model="password" size="large" type="password" autocomplete="current-password" show-password />
            </el-form-item>
            <el-button type="primary" size="large" native-type="submit" :loading="loading" class="w-full">
              {{ initialized ? '登录' : '创建并进入系统' }}
            </el-button>
          </el-form>
        </template>
      </div>

      <p class="mt-6 text-xs text-center text-[var(--color-text-tertiary)]">
        &copy; {{ year }} LabProject
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { getSetupStatus, login, setupAdmin } from '@/api'
import { loadCurrentUser } from '@/session'

const route = useRoute()
const router = useRouter()
const checking = ref(true)
const initialized = ref(true)
const displayName = ref('')
const email = ref('')
const password = ref('')
const loading = ref(false)
const year = computed(() => new Date().getFullYear())

onMounted(async () => {
  try {
    const status = await getSetupStatus()
    initialized.value = status.initialized
  } catch {
    ElMessage.error('无法读取系统初始化状态')
  } finally {
    checking.value = false
  }
})

async function submit() {
  loading.value = true
  try {
    if (initialized.value) {
      await login(email.value, password.value)
      await loadCurrentUser(true)
    } else {
      await setupAdmin({ email: email.value, password: password.value, display_name: displayName.value })
      ElMessage.success('管理员账号已创建')
    }
    await router.push((route.query.redirect as string) || '/dashboard/projects')
  } catch {
    ElMessage.error(initialized.value ? '登录失败' : '初始化失败')
  } finally {
    loading.value = false
  }
}
</script>

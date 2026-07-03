<template>
  <div class="login-page">
    <el-card class="login-card">
      <h2>实验室项目管理</h2>
      <el-skeleton v-if="checking" :rows="4" animated />
      <el-form v-else label-position="top" @submit.prevent="submit">
        <el-alert
          v-if="!initialized"
          class="setup-alert"
          title="首次启动需要创建管理员账号"
          type="warning"
          :closable="false"
        />
        <el-form-item v-if="!initialized" label="管理员姓名">
          <el-input v-model="displayName" autocomplete="name" />
        </el-form-item>
        <el-form-item label="邮箱">
          <el-input v-model="email" autocomplete="username" />
        </el-form-item>
        <el-form-item label="密码">
          <el-input v-model="password" type="password" autocomplete="current-password" show-password />
        </el-form-item>
        <el-button type="primary" native-type="submit" :loading="loading">
          {{ initialized ? '登录' : '创建管理员并进入系统' }}
        </el-button>
      </el-form>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { getSetupStatus, login, setupAdmin } from '@/api'
import { loadCurrentUser, setCurrentUser } from '@/session'

const route = useRoute()
const router = useRouter()
const checking = ref(true)
const initialized = ref(true)
const displayName = ref('')
const email = ref('')
const password = ref('')
const loading = ref(false)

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
      const user = await setupAdmin({
        email: email.value,
        password: password.value,
        display_name: displayName.value,
      })
      setCurrentUser(user)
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

<style scoped>
.login-page {
  min-height: 100vh;
  display: grid;
  place-items: center;
  padding: 24px;
}

.login-card {
  width: min(420px, 100%);
}

.setup-alert {
  margin-bottom: 16px;
}
</style>

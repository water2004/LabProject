<template>
  <div class="login-page">
    <el-card class="login-card">
      <h2>实验室项目管理</h2>
      <el-form label-position="top" @submit.prevent="submit">
        <el-form-item label="邮箱">
          <el-input v-model="email" autocomplete="username" />
        </el-form-item>
        <el-form-item label="密码">
          <el-input v-model="password" type="password" autocomplete="current-password" show-password />
        </el-form-item>
        <el-button type="primary" native-type="submit" :loading="loading">登录</el-button>
      </el-form>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { login } from '@/api'

const route = useRoute()
const router = useRouter()
const email = ref('admin@example.com')
const password = ref('ChangeMe123!')
const loading = ref(false)

async function submit() {
  loading.value = true
  try {
    await login(email.value, password.value)
    await router.push((route.query.redirect as string) || '/dashboard/projects')
  } catch {
    ElMessage.error('登录失败')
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
</style>

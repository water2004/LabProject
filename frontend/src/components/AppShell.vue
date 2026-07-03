<template>
  <div class="shell">
    <aside class="sidebar">
      <h2>实验室项目</h2>
      <nav>
        <router-link to="/dashboard/projects">项目</router-link>
        <router-link to="/dashboard/search">搜索</router-link>
        <router-link to="/dashboard/profile">账号</router-link>
        <template v-if="canUseAdmin">
          <router-link to="/admin/projects">项目管理</router-link>
          <router-link to="/admin/users">用户</router-link>
          <router-link to="/admin/backup">备份</router-link>
        </template>
      </nav>
      <div class="sidebar-account" v-if="me">
        <div class="sidebar-name">{{ me.display_name }}</div>
        <button type="button" @click="signOut">退出登录</button>
      </div>
    </aside>
    <main class="content">
      <slot />
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useSession } from '@/session'

const router = useRouter()
const { currentUser: me, loadCurrentUser, signOut: logoutSession } = useSession()

const canUseAdmin = computed(() =>
  Boolean(
    me.value?.permissions.some((permission) =>
      ['project.read.any', 'user.read.any', 'project_backup.export.any'].includes(permission),
    ),
  ),
)

onMounted(async () => {
  try {
    await loadCurrentUser()
  } catch {
    // The route guard handles redirects; keep shell rendering stable.
  }
})

async function signOut() {
  await logoutSession()
  await router.push('/login')
}
</script>

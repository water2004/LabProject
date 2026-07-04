<template>
  <div class="flex min-h-screen">
    <!-- Sidebar -->
    <aside class="w-60 flex-shrink-0 bg-[var(--color-sidebar)] flex flex-col">
      <div class="px-4 py-5">
        <h1 class="text-base font-semibold text-white tracking-wide">实验室项目</h1>
      </div>

      <nav class="flex-1 px-3 space-y-0.5">
        <router-link to="/dashboard/projects" class="sidebar-link">项目</router-link>
        <router-link to="/dashboard/search" class="sidebar-link">搜索</router-link>
        <router-link to="/dashboard/profile" class="sidebar-link">账号</router-link>

        <div v-if="canUseAdmin" class="mt-3 pt-3 border-t border-gray-700">
          <router-link to="/admin/projects" class="sidebar-link">项目管理</router-link>
          <router-link to="/admin/users" class="sidebar-link">用户管理</router-link>
          <router-link to="/admin/backup" class="sidebar-link">备份恢复</router-link>
        </div>
      </nav>

      <div class="px-3 py-3 border-t border-gray-700 space-y-1">
        <div class="px-4 py-2 text-sm text-gray-300 truncate" v-if="me">
          {{ me.display_name }}
        </div>
        <ThemeToggle />
        <button
          type="button"
          class="w-full text-left px-4 py-2 text-sm text-gray-400 hover:text-gray-200 hover:bg-[var(--color-sidebar-hover)] rounded transition-colors"
          @click="signOut"
        >
          退出登录
        </button>
      </div>
    </aside>

    <!-- Main content -->
    <main class="flex-1 min-w-0 p-6">
      <slot />
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useSession } from '@/session'
import ThemeToggle from '@/components/theme/ThemeToggle.vue'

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
    // The route guard handles redirects.
  }
})

async function signOut() {
  await logoutSession()
  await router.push('/login')
}
</script>

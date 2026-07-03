<template>
  <div class="shell">
    <aside class="sidebar">
      <h2>实验室项目</h2>
      <nav>
        <router-link to="/dashboard/projects">项目</router-link>
        <router-link to="/dashboard/search">搜索</router-link>
        <template v-if="canUseAdmin">
          <router-link to="/admin/projects">项目管理</router-link>
          <router-link to="/admin/users">用户</router-link>
          <router-link to="/admin/backup">备份</router-link>
        </template>
      </nav>
    </aside>
    <main class="content">
      <slot />
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { getMe, type User } from '@/api'

const me = ref<User | null>(null)

const canUseAdmin = computed(() =>
  Boolean(
    me.value?.permissions.some((permission) =>
      ['project.read.any', 'user.read.any', 'project_backup.export.any'].includes(permission),
    ),
  ),
)

onMounted(async () => {
  try {
    me.value = await getMe()
  } catch {
    me.value = null
  }
})
</script>

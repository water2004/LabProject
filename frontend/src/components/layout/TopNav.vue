<template>
  <div class="min-h-screen flex flex-col bg-[var(--color-bg)]">
    <!-- Top nav -->
    <header class="top-nav">
      <div class="h-full mx-auto max-w-[1400px] px-4 sm:px-6 flex items-center gap-4">
        <!-- Logo -->
        <router-link to="/dashboard/projects" class="flex items-center gap-2 no-underline text-[var(--color-text)]">
          <span class="inline-flex items-center justify-center w-7 h-7 rounded-md bg-gradient-to-br from-[var(--color-accent)] to-purple-500 text-white text-xs font-bold">L</span>
          <span class="hidden sm:inline text-sm font-semibold tracking-tight">LabProject</span>
        </router-link>

        <!-- Desktop nav -->
        <nav class="hidden md:flex items-center gap-1 ml-2">
          <router-link to="/dashboard/projects" class="nav-link">项目</router-link>
          <router-link to="/dashboard/search" class="nav-link">搜索</router-link>
          <el-dropdown v-if="canUseAdmin" trigger="hover" placement="bottom-start">
            <button type="button" class="nav-link inline-flex items-center gap-1 cursor-pointer border-0 bg-transparent">
              管理
              <el-icon :size="12"><ArrowDown /></el-icon>
            </button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item @click="go('/admin/projects')">
                  <el-icon><Folder /></el-icon>
                  <span>项目管理</span>
                </el-dropdown-item>
                <el-dropdown-item @click="go('/admin/users')">
                  <el-icon><User /></el-icon>
                  <span>用户管理</span>
                </el-dropdown-item>
                <el-dropdown-item @click="go('/admin/backup')">
                  <el-icon><Download /></el-icon>
                  <span>备份恢复</span>
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </nav>

        <!-- Spacer -->
        <div class="flex-1" />

        <!-- Right side -->
        <div class="flex items-center gap-1">
          <ThemeToggle />
          <UserMenu />
          <!-- Mobile hamburger -->
          <button
            type="button"
            class="md:hidden inline-flex items-center justify-center h-8 w-8 rounded-md text-[var(--color-text-secondary)] hover:bg-[var(--color-surface-hover)]"
            @click="mobileOpen = true"
          >
            <el-icon :size="18"><Menu /></el-icon>
          </button>
        </div>
      </div>
    </header>

    <!-- Mobile drawer -->
    <el-drawer v-model="mobileOpen" direction="rtl" size="260px" :with-header="false">
      <div class="flex flex-col h-full">
        <div class="p-4 border-b border-[var(--color-border)]">
          <div class="text-base font-semibold">LabProject</div>
        </div>
        <nav class="flex-1 p-2 space-y-1">
          <router-link to="/dashboard/projects" class="nav-link block" @click="mobileOpen = false">项目</router-link>
          <router-link to="/dashboard/search" class="nav-link block" @click="mobileOpen = false">搜索</router-link>
          <router-link to="/dashboard/profile" class="nav-link block" @click="mobileOpen = false">个人账号</router-link>
          <template v-if="canUseAdmin">
            <div class="text-[11px] text-[var(--color-text-tertiary)] px-3 mt-3 mb-1 uppercase tracking-wider">管理</div>
            <router-link to="/admin/projects" class="nav-link block" @click="mobileOpen = false">项目管理</router-link>
            <router-link to="/admin/users" class="nav-link block" @click="mobileOpen = false">用户管理</router-link>
            <router-link to="/admin/backup" class="nav-link block" @click="mobileOpen = false">备份恢复</router-link>
          </template>
        </nav>
      </div>
    </el-drawer>

    <!-- Content -->
    <main class="flex-1 min-w-0">
      <div class="mx-auto max-w-[1400px] px-4 sm:px-6 py-6 sm:py-8">
        <slot />
      </div>
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowDown, Folder, User, Download, Menu } from '@element-plus/icons-vue'
import { useSession } from '@/session'
import ThemeToggle from '@/components/theme/ThemeToggle.vue'
import UserMenu from '@/components/layout/UserMenu.vue'

const router = useRouter()
const { currentUser: me, loadCurrentUser } = useSession()
const mobileOpen = ref(false)

const canUseAdmin = computed(() =>
  Boolean(
    me.value?.permissions.some((p) =>
      ['project.read.any', 'user.read.any', 'project_backup.export.any'].includes(p),
    ),
  ),
)

onMounted(async () => {
  try { await loadCurrentUser() } catch { /* route guard handles */ }
})

async function go(path: string) {
  await router.push(path)
}
</script>

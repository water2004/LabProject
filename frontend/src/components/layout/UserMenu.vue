<template>
  <el-dropdown v-if="me" trigger="click" placement="bottom-end" @command="onCommand">
    <button
      type="button"
      class="inline-flex items-center gap-2 h-8 pl-1 pr-2 rounded-md hover:bg-[var(--color-surface-hover)] transition-colors focus:outline-none"
    >
      <span
        class="inline-flex items-center justify-center w-6 h-6 rounded-full text-xs font-medium text-white"
        :style="{ background: avatarColor }"
      >{{ initials }}</span>
      <span class="hidden sm:inline text-sm font-medium text-[var(--color-text)] max-w-[120px] truncate">{{ me.display_name }}</span>
      <el-icon :size="14" class="text-[var(--color-text-tertiary)]"><ArrowDown /></el-icon>
    </button>
    <template #dropdown>
      <el-dropdown-menu>
        <el-dropdown-item command="profile">
          <el-icon><User /></el-icon>
          <span>个人账号</span>
        </el-dropdown-item>
        <el-dropdown-item divided command="logout">
          <el-icon><SwitchButton /></el-icon>
          <span>退出登录</span>
        </el-dropdown-item>
      </el-dropdown-menu>
    </template>
  </el-dropdown>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowDown, User, SwitchButton } from '@element-plus/icons-vue'
import { useSession } from '@/session'

const router = useRouter()
const { currentUser: me, signOut } = useSession()

const initials = computed(() => {
  const name = me.value?.display_name || me.value?.email || '?'
  return name.slice(0, 1).toUpperCase()
})

const avatarColor = computed(() => {
  const seed = me.value?.id || me.value?.email || 'x'
  let hash = 0
  for (const ch of seed) hash = (hash * 31 + ch.charCodeAt(0)) | 0
  const hue = Math.abs(hash) % 360
  return `linear-gradient(135deg, hsl(${hue} 65% 55%), hsl(${(hue + 40) % 360} 65% 45%))`
})

async function onCommand(cmd: string) {
  if (cmd === 'profile') {
    await router.push('/dashboard/profile')
  } else if (cmd === 'logout') {
    await signOut()
    await router.push('/login')
  }
}
</script>

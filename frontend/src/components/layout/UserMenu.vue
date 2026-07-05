<template>
  <el-dropdown v-if="me" trigger="click" placement="bottom-end" @command="onCommand">
    <button
      type="button"
      class="inline-flex items-center gap-2 h-8 pl-1 pr-2 rounded-md hover:bg-[var(--color-surface-hover)] transition-colors focus:outline-none"
    >
      <Avatar :name="me.display_name" :seed="me.id" :src="me.avatar_url" :size="24" />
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
import { useRouter } from 'vue-router'
import { ArrowDown, User, SwitchButton } from '@element-plus/icons-vue'
import { useSession } from '@/session'
import Avatar from '@/components/common/Avatar.vue'

const router = useRouter()
const { currentUser: me, signOut } = useSession()

async function onCommand(cmd: string) {
  if (cmd === 'profile') {
    await router.push('/dashboard/profile')
  } else if (cmd === 'logout') {
    await signOut()
    await router.push('/login')
  }
}
</script>

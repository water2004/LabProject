<template>
  <button
    type="button"
    class="flex items-center gap-2 w-full px-4 py-2 text-sm text-gray-400 hover:text-gray-200 hover:bg-[var(--color-sidebar-hover)] rounded transition-colors"
    @click="toggleTheme"
  >
    <el-icon :size="16">
      <Sunny v-if="isDark" />
      <Moon v-else />
    </el-icon>
    {{ isDark ? '浅色模式' : '深色模式' }}
  </button>
</template>

<script setup lang="ts">
import { Sunny, Moon } from '@element-plus/icons-vue'
import { useTheme, toggleTheme } from '@/composables/useTheme'

const { isDark } = useTheme()
</script>

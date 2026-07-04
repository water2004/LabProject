<template>
  <button
    type="button"
    class="inline-flex items-center justify-center h-8 w-8 rounded-md text-[var(--color-text-secondary)] hover:text-[var(--color-text)] hover:bg-[var(--color-surface-hover)] transition-colors"
    :title="tooltip"
    @click="cycleThemeMode"
  >
    <el-icon :size="16">
      <Sunny v-if="themeMode === 'light'" />
      <Moon v-else-if="themeMode === 'dark'" />
      <Monitor v-else />
    </el-icon>
  </button>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { Sunny, Moon, Monitor } from '@element-plus/icons-vue'
import { useTheme, cycleThemeMode } from '@/composables/useTheme'

const { themeMode } = useTheme()

const tooltip = computed(() => {
  if (themeMode.value === 'light') return '浅色（点击切换为深色）'
  if (themeMode.value === 'dark') return '深色（点击切换为跟随系统）'
  return '跟随系统（点击切换为浅色）'
})
</script>

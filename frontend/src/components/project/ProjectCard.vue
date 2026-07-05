<template>
  <div class="card card-interactive relative p-5 overflow-hidden" @click="emit('open', project)">
    <!-- Top color bar -->
    <div class="absolute inset-x-0 top-0 h-1" :style="{ background: accent }" />

    <!-- Header -->
    <div class="flex items-start justify-between gap-3 mt-1 mb-3">
      <div class="min-w-0 flex-1">
        <h3 class="text-[15px] font-semibold text-[var(--color-text)] truncate">{{ project.name }}</h3>
        <div class="mt-1 flex items-center gap-1.5">
          <span class="status-dot" :class="project.status === 'archived' ? 'status-dot-neutral' : 'status-dot-success'" />
          <span class="text-xs text-[var(--color-text-secondary)]">
            {{ project.status === 'archived' ? '已归档' : '进行中' }}
          </span>
          <span class="text-xs text-[var(--color-text-tertiary)]">·</span>
          <span class="text-xs text-[var(--color-text-secondary)]">{{ accessLabel }}</span>
        </div>
      </div>
      <Avatar :name="project.owner_display_name" :seed="project.owner_user_id" :src="project.owner_avatar_url" :size="28" />
    </div>

    <!-- Description -->
    <p v-if="project.description" class="text-sm text-[var(--color-text-secondary)] mb-4 line-clamp-2 leading-relaxed">
      {{ project.description }}
    </p>
    <div v-else class="text-sm text-[var(--color-text-tertiary)] italic mb-4">暂无描述</div>

    <!-- Meta row -->
    <div class="flex items-center gap-3 text-xs text-[var(--color-text-tertiary)]">
      <span class="inline-flex items-center gap-1">
        <el-icon :size="12"><Document /></el-icon>
        <span>v{{ project.head_commit_no }}</span>
      </span>
      <span class="inline-flex items-center gap-1">
        <el-icon :size="12"><Folder /></el-icon>
        <span>{{ project.file_count }}</span>
      </span>
      <span v-if="project.member_count > 0" class="inline-flex items-center gap-1">
        <el-icon :size="12"><UserFilled /></el-icon>
        <span>{{ project.member_count }}</span>
      </span>
      <span class="ml-auto">{{ relativeTime(project.updated_at) }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { Document, Folder, UserFilled } from '@element-plus/icons-vue'
import Avatar from '@/components/common/Avatar.vue'
import type { Project } from '@/api'
import { projectGradient } from '@/util/projectColor'

const props = defineProps<{ project: Project }>()
const emit = defineEmits<{ open: [Project] }>()

const accent = computed(() => projectGradient(props.project.color, props.project.id))

const accessLabel = computed(() => {
  const map: Record<string, string> = { owner: '我负责', editor: '可编辑', viewer: '只读', admin: '管理员' }
  return map[props.project.my_access_level] || props.project.my_access_level
})

function relativeTime(ms: number) {
  if (!ms) return ''
  const diff = Date.now() - ms
  const sec = Math.floor(diff / 1000)
  if (sec < 60) return '刚刚'
  const min = Math.floor(sec / 60)
  if (min < 60) return `${min} 分钟前`
  const hour = Math.floor(min / 60)
  if (hour < 24) return `${hour} 小时前`
  const day = Math.floor(hour / 24)
  if (day < 30) return `${day} 天前`
  const month = Math.floor(day / 30)
  if (month < 12) return `${month} 个月前`
  return `${Math.floor(month / 12)} 年前`
}
</script>

<template>
  <div>
    <div v-if="canManage" class="card p-4 mb-4">
      <div class="flex items-end gap-3 flex-wrap">
        <div class="flex-1 min-w-[240px]">
          <label class="text-xs text-[var(--color-text-secondary)] mb-1 block">添加成员</label>
          <UserSearchSelect
            :model-value="pickedNewMember"
            :exclude-user-ids="excludedForMemberSearch"
            placeholder="输入姓名或邮箱搜索用户"
            class="w-full"
            @update:model-value="emit('update:pickedNewMember', $event)"
            @select="emit('pick-new-member', $event)"
          />
        </div>
        <div>
          <label class="text-xs text-[var(--color-text-secondary)] mb-1 block">权限</label>
          <el-select
            :model-value="memberAccess"
            class="!w-32"
            @update:model-value="emit('update:memberAccess', $event as 'viewer' | 'editor')"
          >
            <el-option label="只读" value="viewer" />
            <el-option label="可编辑" value="editor" />
          </el-select>
        </div>
        <el-button type="primary" :disabled="!pickedNewMember" @click="emit('add-member')">
          <el-icon class="mr-1"><Plus /></el-icon>添加
        </el-button>
      </div>
    </div>
    <div v-else class="card p-4 mb-4 text-sm text-[var(--color-text-secondary)]">
      仅负责人和管理员可以管理成员。
    </div>

    <div v-if="project" class="space-y-2">
      <div class="card p-4 flex items-center gap-3">
        <Avatar
          :name="project.owner_display_name"
          :seed="project.owner_subject_id || project.owner_user_id"
          :src="project.owner_avatar_url"
          :size="36"
        />
        <div class="flex-1 min-w-0">
          <div class="text-sm font-medium text-[var(--color-text)] truncate">
            {{ project.owner_display_name }}
            <span v-if="project.owner_user_id === currentUserId" class="text-xs text-[var(--color-text-tertiary)] ml-1">(我)</span>
          </div>
          <div class="text-xs text-[var(--color-text-tertiary)] mt-0.5">负责人</div>
        </div>
        <span class="badge badge-accent">负责人</span>
        <el-button
          v-if="canTransferOwner"
          plain
          size="small"
          @click="emit('transfer-owner')"
        >
          <el-icon class="mr-1"><Switch /></el-icon>转让
        </el-button>
      </div>

      <div
        v-for="member in members"
        :key="member.subject_id"
        class="card p-4 flex items-center gap-3"
      >
        <Avatar :name="member.display_name" :seed="member.subject_id" :src="member.avatar_url" :size="36" />
        <div class="flex-1 min-w-0">
          <div class="text-sm font-medium text-[var(--color-text)] truncate">
            {{ member.display_name }}
            <span v-if="member.user_id === currentUserId" class="text-xs text-[var(--color-text-tertiary)] ml-1">(我)</span>
          </div>
          <div class="text-xs text-[var(--color-text-tertiary)] mt-0.5">
            添加于 {{ formatDate(member.created_at) }}
          </div>
        </div>
        <template v-if="canManage">
          <el-select
            :model-value="member.access_level"
            class="!w-28"
            @update:model-value="emit('change-access', member, $event as 'viewer' | 'editor')"
          >
            <el-option label="只读" value="viewer" />
            <el-option label="可编辑" value="editor" />
          </el-select>
          <el-button
            plain
            size="small"
            type="danger"
            @click="emit('revoke', member)"
          >
            <el-icon><Delete /></el-icon>
          </el-button>
        </template>
        <span v-else class="badge" :class="member.access_level === 'editor' ? 'badge-success' : 'badge-neutral'">
          {{ member.access_level === 'editor' ? '可编辑' : '只读' }}
        </span>
      </div>

      <div v-if="!members.length" class="card p-8 text-center text-sm text-[var(--color-text-tertiary)]">
        暂无其他成员
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { Delete, Plus, Switch } from '@element-plus/icons-vue'
import Avatar from '@/components/common/Avatar.vue'
import UserSearchSelect from '@/components/common/UserSearchSelect.vue'
import type { Project, ProjectMember, UserSummary } from '@/api'

defineProps<{
  project: Project | null
  members: ProjectMember[]
  canManage: boolean
  canTransferOwner: boolean
  currentUserId: string
  pickedNewMember: UserSummary | null
  memberAccess: 'viewer' | 'editor'
  excludedForMemberSearch: string[]
}>()

const emit = defineEmits<{
  (event: 'update:pickedNewMember', value: UserSummary | null): void
  (event: 'update:memberAccess', value: 'viewer' | 'editor'): void
  (event: 'pick-new-member', user: UserSummary): void
  (event: 'add-member'): void
  (event: 'change-access', member: ProjectMember, level: 'viewer' | 'editor'): void
  (event: 'revoke', member: ProjectMember): void
  (event: 'transfer-owner'): void
}>()

function formatDate(ms: number) {
  if (!ms) return ''
  return new Date(ms).toLocaleDateString('zh-CN')
}
</script>

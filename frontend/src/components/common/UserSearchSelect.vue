<template>
  <el-autocomplete
    v-model="query"
    :placeholder="placeholder"
    :fetch-suggestions="fetchSuggestions"
    :trigger-on-focus="false"
    :debounce="250"
    value-key="display_name"
    :clearable="true"
    @select="onSelect"
    @clear="onClear"
  >
    <template #prefix>
      <el-icon><User /></el-icon>
    </template>
    <template #default="{ item }">
      <div class="flex items-center gap-3 py-1 min-w-0">
        <Avatar :name="item.display_name" :seed="item.id" :src="item.avatar_url" :size="32" />
        <div class="flex-1 min-w-0">
          <div class="text-sm text-[var(--color-text)] truncate">{{ item.display_name }}</div>
          <div class="text-xs text-[var(--color-text-tertiary)] truncate">{{ item.email }}</div>
        </div>
      </div>
    </template>
    <template #empty>
      <div class="py-3 px-3 text-sm text-[var(--color-text-tertiary)]">
        <template v-if="!query.trim()">输入姓名或邮箱开始搜索</template>
        <template v-else-if="loading">搜索中…</template>
        <template v-else>未找到匹配用户</template>
      </div>
    </template>
  </el-autocomplete>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { User } from '@element-plus/icons-vue'
import Avatar from './Avatar.vue'
import { searchUsers, type UserSummary } from '@/api'

const props = defineProps<{
  // Users to hide from the dropdown — typically the current viewer plus
  // anyone whose subject is already tied to the project in the caller's
  // context. Duplicate suggestions would be confusing.
  excludeUserIds?: string[]
  placeholder?: string
  // Preselected user shown in the input (e.g. when editing).
  modelValue?: UserSummary | null
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: UserSummary | null): void
  (e: 'select', value: UserSummary): void
}>()

const query = ref(props.modelValue?.display_name ?? '')
const loading = ref(false)

// Track the request in flight so a slow response for an earlier keystroke
// can't overwrite the suggestions for a later one.
let requestSeq = 0

watch(
  () => props.modelValue,
  (val) => {
    query.value = val?.display_name ?? ''
  },
)

async function fetchSuggestions(_input: string, cb: (results: UserSummary[]) => void) {
  const seq = ++requestSeq
  loading.value = true
  try {
    const results = await searchUsers(query.value)
    if (seq !== requestSeq) return
    const exclude = new Set(props.excludeUserIds ?? [])
    cb(results.filter((u) => !exclude.has(u.id)))
  } catch {
    if (seq === requestSeq) cb([])
  } finally {
    if (seq === requestSeq) loading.value = false
  }
}

function onSelect(item: UserSummary) {
  emit('update:modelValue', item)
  emit('select', item)
}

function onClear() {
  emit('update:modelValue', null)
}
</script>

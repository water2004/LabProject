<template>
  <div ref="sentinel" class="py-6 flex items-center justify-center">
    <template v-if="loading">
      <span class="inline-flex items-center gap-2 text-xs text-[var(--color-text-tertiary)]">
        <span class="w-3 h-3 rounded-full bg-[var(--color-accent)] animate-pulse" />
        加载中…
      </span>
    </template>
    <template v-else-if="hasNext">
      <el-button size="small" text @click="emit('load')">加载更多</el-button>
    </template>
    <template v-else-if="showEndMarker">
      <span class="text-xs text-[var(--color-text-tertiary)]">已经到底</span>
    </template>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = withDefaults(defineProps<{
  hasNext: boolean
  loading: boolean
  /** Show a "no more results" line when there's nothing left. */
  showEndMarker?: boolean
  /** Distance from viewport at which to prefetch, e.g. "200px" */
  rootMargin?: string
}>(), {
  showEndMarker: true,
  rootMargin: '200px',
})

const emit = defineEmits<{ load: [] }>()
const sentinel = ref<HTMLElement | null>(null)
let observer: IntersectionObserver | null = null

function attach() {
  if (!sentinel.value) return
  if (observer) observer.disconnect()
  observer = new IntersectionObserver((entries) => {
    for (const entry of entries) {
      if (entry.isIntersecting && props.hasNext && !props.loading) {
        emit('load')
      }
    }
  }, { rootMargin: props.rootMargin })
  observer.observe(sentinel.value)
}

onMounted(attach)
watch(() => sentinel.value, attach)

onBeforeUnmount(() => {
  observer?.disconnect()
})
</script>

<template>
  <span
    class="inline-flex items-center justify-center rounded-full text-white font-medium flex-shrink-0 select-none"
    :style="{ background, width: sizePx, height: sizePx, fontSize }"
  >{{ initial }}</span>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  name?: string
  seed?: string
  size?: number
}>(), {
  size: 32,
})

const initial = computed(() => (props.name || '?').slice(0, 1).toUpperCase())
const sizePx = computed(() => `${props.size}px`)
const fontSize = computed(() => `${Math.round(props.size * 0.4)}px`)

const background = computed(() => {
  const seed = props.seed || props.name || 'x'
  let hash = 0
  for (const ch of seed) hash = (hash * 31 + ch.charCodeAt(0)) | 0
  const hue = Math.abs(hash) % 360
  return `linear-gradient(135deg, hsl(${hue} 65% 55%), hsl(${(hue + 40) % 360} 65% 45%))`
})
</script>

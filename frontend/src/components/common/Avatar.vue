<template>
  <span
    class="inline-flex items-center justify-center rounded-full overflow-hidden text-white font-medium flex-shrink-0 select-none"
    :style="{ background: showImage ? undefined : background, width: sizePx, height: sizePx, fontSize }"
  >
    <img
      v-if="showImage"
      :src="src"
      :width="size"
      :height="size"
      alt=""
      class="w-full h-full object-cover"
      @error="imageFailed = true"
    />
    <template v-else>{{ initial }}</template>
  </span>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'

const props = withDefaults(defineProps<{
  name?: string
  seed?: string
  size?: number
  // Optional avatar image URL. When present and it loads, the image is shown;
  // otherwise we fall back to the generated initial + gradient.
  src?: string
}>(), {
  size: 32,
})

const imageFailed = ref(false)
// Reset the failure flag when the src changes (e.g. after uploading a new
// avatar) so we retry rendering the image instead of staying on the fallback.
watch(() => props.src, () => { imageFailed.value = false })

const showImage = computed(() => Boolean(props.src) && !imageFailed.value)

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

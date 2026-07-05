<template>
  <el-dialog
    :model-value="true"
    title="裁剪头像"
    width="420px"
    :close-on-click-modal="false"
    append-to-body
    @close="emit('cancel')"
  >
    <div class="flex flex-col items-center gap-4">
      <!-- Crop viewport: image pans/zooms behind a circular mask -->
      <div
        ref="viewport"
        class="relative overflow-hidden rounded-lg bg-[var(--color-surface-hover)] touch-none select-none cursor-move"
        :style="{ width: VIEWPORT + 'px', height: VIEWPORT + 'px' }"
        @pointerdown="onPointerDown"
        @pointermove="onPointerMove"
        @pointerup="onPointerUp"
        @pointercancel="onPointerUp"
        @wheel.prevent="onWheel"
      >
        <img
          v-if="imageSrc"
          :src="imageSrc"
          class="absolute left-0 top-0 max-w-none pointer-events-none"
          :style="imageStyle"
          draggable="false"
          @load="onImageLoad"
        />
        <!-- Circular cutout overlay: dark ring outside the crop circle -->
        <div class="absolute inset-0 pointer-events-none" :style="overlayStyle" />
        <div
          class="absolute rounded-full pointer-events-none border-2 border-white/80"
          :style="circleStyle"
        />
      </div>

      <!-- Zoom slider -->
      <div class="flex items-center gap-3 w-full px-2">
        <el-icon class="text-[var(--color-text-tertiary)]"><Picture /></el-icon>
        <el-slider
          v-model="zoom"
          :min="1"
          :max="4"
          :step="0.01"
          :show-tooltip="false"
          class="flex-1"
        />
        <el-icon :size="20" class="text-[var(--color-text-tertiary)]"><Picture /></el-icon>
      </div>
      <p class="text-xs text-[var(--color-text-tertiary)]">拖动调整位置，滑块或滚轮缩放</p>
    </div>

    <template #footer>
      <el-button @click="emit('cancel')">取消</el-button>
      <el-button type="primary" :loading="processing" @click="confirm">确定</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { Picture } from '@element-plus/icons-vue'

const props = defineProps<{ file: File | Blob }>()
const emit = defineEmits<{
  (e: 'cancel'): void
  (e: 'cropped', blob: Blob): void
}>()

// Viewport is square; the crop circle is inscribed in it. OUTPUT is the final
// exported image resolution.
const VIEWPORT = 288
const OUTPUT = 512

const viewport = ref<HTMLDivElement | null>(null)
const imageSrc = ref('')
const processing = ref(false)

// Natural image dimensions (once loaded).
const natW = ref(0)
const natH = ref(0)
// baseScale makes the image "cover" the viewport at zoom = 1.
const baseScale = ref(1)
const zoom = ref(1)
// Top-left offset of the image within the viewport, in viewport px.
const offset = ref({ x: 0, y: 0 })

const objectUrl = ref('')
watch(
  () => props.file,
  (file) => {
    if (objectUrl.value) URL.revokeObjectURL(objectUrl.value)
    objectUrl.value = URL.createObjectURL(file)
    imageSrc.value = objectUrl.value
  },
  { immediate: true },
)
onBeforeUnmount(() => {
  if (objectUrl.value) URL.revokeObjectURL(objectUrl.value)
})

const displayScale = computed(() => baseScale.value * zoom.value)
const dispW = computed(() => natW.value * displayScale.value)
const dispH = computed(() => natH.value * displayScale.value)

const imageStyle = computed(() => ({
  width: dispW.value + 'px',
  height: dispH.value + 'px',
  transform: `translate(${offset.value.x}px, ${offset.value.y}px)`,
}))

// Dark ring: big spread shadow from the inscribed circle outward.
const circleStyle = computed(() => ({
  left: '0px',
  top: '0px',
  width: VIEWPORT + 'px',
  height: VIEWPORT + 'px',
}))
const overlayStyle = computed(() => ({
  boxShadow: `inset 0 0 0 9999px rgba(0,0,0,0.45)`,
  borderRadius: '50%',
}))

function onImageLoad(e: Event) {
  const img = e.target as HTMLImageElement
  natW.value = img.naturalWidth
  natH.value = img.naturalHeight
  // Cover: scale so the smaller dimension fills the viewport.
  baseScale.value = Math.max(VIEWPORT / natW.value, VIEWPORT / natH.value)
  zoom.value = 1
  centerImage()
}

function centerImage() {
  offset.value = {
    x: (VIEWPORT - dispW.value) / 2,
    y: (VIEWPORT - dispH.value) / 2,
  }
}

// Keep the image covering the viewport — clamp so no gap shows at edges.
function clampOffset() {
  const minX = VIEWPORT - dispW.value
  const minY = VIEWPORT - dispH.value
  offset.value.x = Math.min(0, Math.max(minX, offset.value.x))
  offset.value.y = Math.min(0, Math.max(minY, offset.value.y))
}

// Re-clamp (and keep the zoom anchored to the center) whenever zoom changes.
watch(zoom, (next, prev) => {
  if (!natW.value) return
  const centerX = VIEWPORT / 2
  const centerY = VIEWPORT / 2
  const ratio = next / prev
  // Scale the offset around the viewport center so zoom feels centered.
  offset.value.x = centerX - (centerX - offset.value.x) * ratio
  offset.value.y = centerY - (centerY - offset.value.y) * ratio
  clampOffset()
})

// --- Drag to pan ---
const dragging = ref(false)
const last = ref({ x: 0, y: 0 })

function onPointerDown(e: PointerEvent) {
  dragging.value = true
  last.value = { x: e.clientX, y: e.clientY }
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
}
function onPointerMove(e: PointerEvent) {
  if (!dragging.value) return
  offset.value.x += e.clientX - last.value.x
  offset.value.y += e.clientY - last.value.y
  last.value = { x: e.clientX, y: e.clientY }
  clampOffset()
}
function onPointerUp() {
  dragging.value = false
}
function onWheel(e: WheelEvent) {
  const delta = e.deltaY > 0 ? -0.15 : 0.15
  zoom.value = Math.min(4, Math.max(1, +(zoom.value + delta).toFixed(2)))
}

async function confirm() {
  if (!natW.value) return
  processing.value = true
  try {
    const blob = await renderCircle()
    if (blob) emit('cropped', blob)
  } finally {
    processing.value = false
  }
}

// Map the visible circle back to source-image coordinates and draw it onto an
// OUTPUT×OUTPUT canvas, then clip to a circle so the corners are transparent.
function renderCircle(): Promise<Blob | null> {
  const canvas = document.createElement('canvas')
  canvas.width = OUTPUT
  canvas.height = OUTPUT
  const ctx = canvas.getContext('2d')
  if (!ctx) return Promise.resolve(null)

  const img = new Image()
  img.src = imageSrc.value
  return new Promise((resolve) => {
    const draw = () => {
      // Viewport→source scale factor.
      const scale = OUTPUT / VIEWPORT
      // The image's top-left in output space.
      const drawW = dispW.value * scale
      const drawH = dispH.value * scale
      const drawX = offset.value.x * scale
      const drawY = offset.value.y * scale

      ctx.clearRect(0, 0, OUTPUT, OUTPUT)
      ctx.drawImage(img, drawX, drawY, drawW, drawH)
      // Circular mask.
      ctx.globalCompositeOperation = 'destination-in'
      ctx.beginPath()
      ctx.arc(OUTPUT / 2, OUTPUT / 2, OUTPUT / 2, 0, Math.PI * 2)
      ctx.closePath()
      ctx.fill()
      ctx.globalCompositeOperation = 'source-over'
      canvas.toBlob((b) => resolve(b), 'image/png')
    }
    if (img.complete) draw()
    else img.onload = draw
  })
}
</script>

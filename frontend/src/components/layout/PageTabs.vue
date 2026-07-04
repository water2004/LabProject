<template>
  <div class="page-tabs overflow-x-auto scrollbar-none">
    <button
      v-for="tab in tabs"
      :key="tab.value"
      type="button"
      class="page-tab whitespace-nowrap"
      :class="{ 'page-tab-active': modelValue === tab.value }"
      @click="emit('update:modelValue', tab.value)"
    >
      <span class="inline-flex items-center gap-2">
        <component v-if="tab.icon" :is="tab.icon" class="w-4 h-4" />
        {{ tab.label }}
        <span v-if="tab.count != null" class="badge badge-neutral text-[11px]">{{ tab.count }}</span>
      </span>
    </button>
  </div>
</template>

<script setup lang="ts">
import type { Component } from 'vue'

export interface PageTabDef {
  label: string
  value: string
  icon?: Component
  count?: number
}

defineProps<{
  modelValue: string
  tabs: PageTabDef[]
}>()

const emit = defineEmits<{ 'update:modelValue': [string] }>()
</script>

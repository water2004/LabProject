import { ref, watchEffect } from 'vue'

const STORAGE_KEY = 'labproject-theme'
const isDark = ref(false)

function applyTheme(dark: boolean) {
  isDark.value = dark
  document.documentElement.classList.toggle('dark', dark)
}

// Restore saved preference or follow system.
const saved = localStorage.getItem(STORAGE_KEY)
if (saved === 'dark') {
  applyTheme(true)
} else if (saved === 'light') {
  applyTheme(false)
} else {
  applyTheme(window.matchMedia('(prefers-color-scheme: dark)').matches)
}

export function useTheme() {
  return {
    isDark,
    toggleTheme,
  }
}

export function toggleTheme() {
  const next = !isDark.value
  applyTheme(next)
  localStorage.setItem(STORAGE_KEY, next ? 'dark' : 'light')
}

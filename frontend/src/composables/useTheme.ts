import { ref, computed, watch } from 'vue'

export type ThemeMode = 'light' | 'dark' | 'system'

const STORAGE_KEY = 'labproject-theme'

const themeMode = ref<ThemeMode>(loadStoredMode())
const systemPrefersDark = ref(prefersDark())
const resolvedTheme = computed<'light' | 'dark'>(() =>
  themeMode.value === 'system' ? (systemPrefersDark.value ? 'dark' : 'light') : themeMode.value,
)

function loadStoredMode(): ThemeMode {
  const stored = typeof localStorage !== 'undefined' ? localStorage.getItem(STORAGE_KEY) : null
  if (stored === 'light' || stored === 'dark' || stored === 'system') return stored
  return 'system'
}

function prefersDark() {
  if (typeof window === 'undefined' || !window.matchMedia) return false
  return window.matchMedia('(prefers-color-scheme: dark)').matches
}

function apply(theme: 'light' | 'dark') {
  const root = document.documentElement
  root.classList.toggle('dark', theme === 'dark')
  root.style.colorScheme = theme
}

// Wire up the media query listener once at module load.
if (typeof window !== 'undefined' && window.matchMedia) {
  const media = window.matchMedia('(prefers-color-scheme: dark)')
  const listener = (e: MediaQueryListEvent) => { systemPrefersDark.value = e.matches }
  if (media.addEventListener) media.addEventListener('change', listener)
  else media.addListener(listener)
}

// Apply on any change to the resolved theme.
watch(resolvedTheme, (theme) => apply(theme), { immediate: true })

export function useTheme() {
  return {
    themeMode,
    resolvedTheme,
    setThemeMode,
  }
}

export function setThemeMode(mode: ThemeMode) {
  themeMode.value = mode
  if (mode === 'system') {
    localStorage.removeItem(STORAGE_KEY)
  } else {
    localStorage.setItem(STORAGE_KEY, mode)
  }
}

/** Cycle: system → light → dark → system … */
export function cycleThemeMode() {
  const next: Record<ThemeMode, ThemeMode> = { system: 'light', light: 'dark', dark: 'system' }
  setThemeMode(next[themeMode.value])
}

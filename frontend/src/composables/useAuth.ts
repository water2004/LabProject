import { ref, computed } from 'vue'

// Access token lives only in memory — never persisted to localStorage or cookies.
const accessToken = ref<string | null>(null)
let accessExpiresAt = 0

export function useAuth() {
  const isAuthenticated = computed(() => accessToken.value !== null && accessExpiresAt > Date.now())

  return {
    accessToken,
    isAuthenticated,
    setAccessToken,
    clearAccessToken,
    getAccessToken,
  }
}

export function setAccessToken(token: string, expiresAtMs: number) {
  accessToken.value = token
  accessExpiresAt = expiresAtMs
}

export function clearAccessToken() {
  accessToken.value = null
  accessExpiresAt = 0
}

export function getAccessToken(): string | null {
  if (accessToken.value && accessExpiresAt > Date.now()) {
    return accessToken.value
  }
  return null
}

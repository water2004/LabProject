import { readonly, ref } from 'vue'
import { getMe, logout as apiLogout } from '@/api'
import { clearAccessToken } from '@/composables/useAuth'
import type { User } from '@/api'

const currentUser = ref<User | null>(null)
let currentUserPromise: Promise<User> | null = null

export function useSession() {
  return {
    currentUser: readonly(currentUser),
    loadCurrentUser,
    setCurrentUser,
    clearCurrentUser,
    signOut,
  }
}

export async function loadCurrentUser(force = false) {
  if (currentUser.value && !force) return currentUser.value
  if (!currentUserPromise || force) {
    currentUserPromise = getMe()
      .then((user) => {
        currentUser.value = user
        return user
      })
      .catch((err) => {
        currentUser.value = null
        throw err
      })
      .finally(() => {
        currentUserPromise = null
      })
  }
  return currentUserPromise
}

export function setCurrentUser(user: User) {
  currentUser.value = user
}

export function clearCurrentUser() {
  currentUser.value = null
  currentUserPromise = null
}

export async function signOut() {
  try {
    await apiLogout()
  } finally {
    clearAccessToken()
    clearCurrentUser()
  }
}

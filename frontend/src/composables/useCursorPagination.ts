import { ref, computed, type Ref } from 'vue'
import type { Page, PageParams } from '@/api'

export interface CursorPaginationOptions<T> {
  fetchPage: (params: PageParams) => Promise<Page<T>>
  pageSize?: number
}

/**
 * useCursorPagination wires up a "load more"-style list backed by a cursor
 * endpoint. It keeps items and next_cursor in reactive state, dedupes
 * concurrent loadMore() calls, and exposes a reset() to reload from scratch.
 */
export function useCursorPagination<T>(opts: CursorPaginationOptions<T>) {
  const items: Ref<T[]> = ref([]) as Ref<T[]>
  const loading = ref(false)
  const loadingMore = ref(false)
  const nextCursor = ref('')
  const hasNext = ref(false)
  const error = ref<unknown>(null)
  const initialized = ref(false)
  const pageSize = opts.pageSize ?? 20

  let currentToken = 0

  async function loadFirst() {
    // A new load supersedes any in-flight one.
    const token = ++currentToken
    loading.value = true
    error.value = null
    try {
      const page = await opts.fetchPage({ limit: pageSize })
      if (token !== currentToken) return
      items.value = page.items
      nextCursor.value = page.next_cursor
      hasNext.value = page.has_next
      initialized.value = true
    } catch (e) {
      if (token === currentToken) error.value = e
    } finally {
      if (token === currentToken) loading.value = false
    }
  }

  async function loadMore() {
    if (!hasNext.value || loadingMore.value || loading.value) return
    const token = currentToken
    loadingMore.value = true
    try {
      const page = await opts.fetchPage({ limit: pageSize, cursor: nextCursor.value })
      if (token !== currentToken) return
      items.value = [...items.value, ...page.items]
      nextCursor.value = page.next_cursor
      hasNext.value = page.has_next
    } catch (e) {
      if (token === currentToken) error.value = e
    } finally {
      if (token === currentToken) loadingMore.value = false
    }
  }

  async function reset() {
    // Invalidate any pending page appends, then load fresh.
    currentToken++
    items.value = []
    nextCursor.value = ''
    hasNext.value = false
    error.value = null
    initialized.value = false
    await loadFirst()
  }

  return {
    items,
    loading,
    loadingMore,
    hasNext,
    error,
    initialized,
    isEmpty: computed(() => initialized.value && items.value.length === 0),
    loadFirst,
    loadMore,
    reset,
  }
}

import { computed, ref, watch, type ComputedRef } from 'vue'
import {
  getCommitDiff,
  listCommits,
  listFiles,
  listMembers,
  type Commit,
  type ProjectFile,
  type ProjectMember,
} from '@/api'

const COMMITS_PAGE_SIZE = 30
const FILES_PAGE_SIZE = 30

export function useProjectCommits(projectId: ComputedRef<string>) {
  const commits = ref<Commit[]>([])
  const commitsCursor = ref('')
  const commitsHasNext = ref(false)
  const commitsLoadingMore = ref(false)
  const selectedCommitId = ref<string | null>(null)
  const currentDiff = ref<any>(null)
  const diffLoading = ref(false)

  const selectedCommit = computed(() =>
    commits.value.find((commit) => commit.id === selectedCommitId.value) || null,
  )

  watch(selectedCommitId, async (id) => {
    if (!id) {
      currentDiff.value = null
      return
    }
    await loadDiff(id)
  })

  async function reloadCommits() {
    const page = await listCommits(projectId.value, { limit: COMMITS_PAGE_SIZE })
    commits.value = page.items
    commitsCursor.value = page.next_cursor
    commitsHasNext.value = page.has_next
    if (commits.value.length && !selectedCommitId.value) {
      selectedCommitId.value = commits.value[0].id
    }
  }

  async function loadMoreCommits() {
    if (!commitsHasNext.value || commitsLoadingMore.value) return
    commitsLoadingMore.value = true
    try {
      const page = await listCommits(projectId.value, {
        limit: COMMITS_PAGE_SIZE,
        cursor: commitsCursor.value,
      })
      commits.value = [...commits.value, ...page.items]
      commitsCursor.value = page.next_cursor
      commitsHasNext.value = page.has_next
    } finally {
      commitsLoadingMore.value = false
    }
  }

  async function loadDiff(commitId: string) {
    diffLoading.value = true
    try {
      const commit = commits.value.find((item) => item.id === commitId)
      currentDiff.value = await getCommitDiff(projectId.value, commitId, commit?.parent_commit_id || undefined)
    } catch {
      currentDiff.value = null
    } finally {
      diffLoading.value = false
    }
  }

  function selectCommit(commit: Commit) {
    selectedCommitId.value = commit.id
  }

  function clearSelectedCommit() {
    selectedCommitId.value = null
  }

  return {
    commits,
    commitsHasNext,
    commitsLoadingMore,
    selectedCommitId,
    selectedCommit,
    currentDiff,
    diffLoading,
    reloadCommits,
    loadMoreCommits,
    selectCommit,
    clearSelectedCommit,
  }
}

export function useProjectFiles(projectId: ComputedRef<string>) {
  const files = ref<ProjectFile[]>([])
  const filesCursor = ref('')
  const filesHasNext = ref(false)
  const filesLoadingMore = ref(false)

  async function reloadFiles() {
    const page = await listFiles(projectId.value, { limit: FILES_PAGE_SIZE })
    files.value = page.items
    filesCursor.value = page.next_cursor
    filesHasNext.value = page.has_next
  }

  async function loadMoreFiles() {
    if (!filesHasNext.value || filesLoadingMore.value) return
    filesLoadingMore.value = true
    try {
      const page = await listFiles(projectId.value, {
        limit: FILES_PAGE_SIZE,
        cursor: filesCursor.value,
      })
      files.value = [...files.value, ...page.items]
      filesCursor.value = page.next_cursor
      filesHasNext.value = page.has_next
    } finally {
      filesLoadingMore.value = false
    }
  }

  return {
    files,
    filesHasNext,
    filesLoadingMore,
    reloadFiles,
    loadMoreFiles,
  }
}

export function useProjectMembers(projectId: ComputedRef<string>) {
  const members = ref<ProjectMember[]>([])

  async function reloadMembers() {
    try {
      members.value = await listMembers(projectId.value)
    } catch {
      members.value = []
    }
  }

  return {
    members,
    reloadMembers,
  }
}

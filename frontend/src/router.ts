import { createRouter, createWebHistory } from 'vue-router'
import { loadCurrentUser } from '@/session'
import LoginView from '@/views/LoginView.vue'
import ProjectsView from '@/views/ProjectsView.vue'
import ProjectView from '@/views/ProjectView.vue'
import SearchView from '@/views/SearchView.vue'
import ProfileView from '@/views/ProfileView.vue'
import AdminProjectsView from '@/views/AdminProjectsView.vue'
import AdminUsersView from '@/views/AdminUsersView.vue'
import BackupView from '@/views/BackupView.vue'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', component: LoginView },
    { path: '/', redirect: '/dashboard/projects' },
    { path: '/dashboard/projects', component: ProjectsView },
    { path: '/dashboard/projects/:projectId', component: ProjectView },
    { path: '/dashboard/search', component: SearchView },
    { path: '/dashboard/profile', component: ProfileView },
    { path: '/admin/projects', component: AdminProjectsView },
    { path: '/admin/users', component: AdminUsersView },
    { path: '/admin/backup', component: BackupView },
  ],
})

router.beforeEach(async (to) => {
  if (to.path === '/login') return true
  try {
    await loadCurrentUser()
    return true
  } catch {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
})

export default router

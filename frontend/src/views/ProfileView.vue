<template>
  <AppShell>
    <!-- Header with avatar -->
    <div class="mb-6 flex items-center gap-4">
      <!-- Avatar with hover overlay to change it. Fixed 64px block so the
           button matches the avatar circle exactly (no baseline gap / ellipse). -->
      <button
        type="button"
        class="relative block w-16 h-16 shrink-0 rounded-full leading-none focus:outline-none focus-visible:ring-2 focus-visible:ring-[var(--color-accent)] focus-visible:ring-offset-2 focus-visible:ring-offset-[var(--color-bg)]"
        :title="me?.avatar_url ? '更换头像' : '上传头像'"
        @click="pickAvatar"
      >
        <Avatar :name="me?.display_name" :seed="me?.id" :src="me?.avatar_url" :size="64" />
        <span
          class="absolute inset-0 rounded-full bg-black/45 flex items-center justify-center opacity-0 hover:opacity-100 transition-opacity"
          :class="{ '!opacity-100': uploadingAvatar }"
        >
          <el-icon :size="18" class="text-white">
            <Loading v-if="uploadingAvatar" class="animate-spin" />
            <Camera v-else />
          </el-icon>
        </span>
      </button>
      <input
        ref="avatarInput"
        type="file"
        accept="image/png,image/jpeg,image/webp,image/gif"
        class="hidden"
        @change="onAvatarSelected"
      />
      <div class="flex-1 min-w-0">
        <h1 class="text-2xl font-semibold tracking-tight text-[var(--color-text)]">
          {{ me?.display_name || '账号' }}
        </h1>
        <p class="text-sm text-[var(--color-text-secondary)] mt-1">
          {{ me?.email }} · <span class="badge" :class="me?.roles?.includes('admin') ? 'badge-danger' : 'badge-accent'">{{ roleLabel(me?.roles?.[0]) }}</span>
        </p>
        <div class="mt-2 flex items-center gap-3">
          <button
            type="button"
            class="text-xs text-[var(--color-accent)] hover:underline"
            @click="pickAvatar"
          >
            {{ me?.avatar_url ? '更换头像' : '上传头像' }}
          </button>
          <button
            v-if="me?.avatar_url"
            type="button"
            class="text-xs text-[var(--color-text-tertiary)] hover:text-[var(--color-danger)]"
            :disabled="removingAvatar"
            @click="removeAvatar"
          >
            移除
          </button>
        </div>
      </div>
      <el-button @click="refreshLogin" :loading="refreshing" plain>
        <el-icon class="mr-1"><Refresh /></el-icon>刷新登录
      </el-button>
    </div>

    <div class="grid gap-4 md:grid-cols-2">
      <!-- Basic info -->
      <section class="card p-6">
        <h2 class="text-base font-semibold text-[var(--color-text)] mb-4">基本信息</h2>
        <el-form label-position="top" @submit.prevent="saveProfile">
          <el-form-item label="姓名">
            <el-input v-model="profileForm.display_name" size="large" autocomplete="name" />
          </el-form-item>
          <el-form-item label="邮箱">
            <el-input v-model="profileForm.email" size="large" autocomplete="username" />
          </el-form-item>
          <el-button type="primary" :loading="savingProfile" @click="saveProfile">保存修改</el-button>
        </el-form>
      </section>

      <!-- Password -->
      <section class="card p-6">
        <h2 class="text-base font-semibold text-[var(--color-text)] mb-4">修改密码</h2>
        <el-form label-position="top" @submit.prevent="savePassword">
          <el-form-item label="当前密码">
            <el-input v-model="passwordForm.current_password" size="large" type="password" autocomplete="current-password" show-password />
          </el-form-item>
          <el-form-item label="新密码">
            <el-input v-model="passwordForm.new_password" size="large" type="password" autocomplete="new-password" show-password />
          </el-form-item>
          <el-button type="primary" :loading="savingPassword" @click="savePassword">更新密码</el-button>
        </el-form>
      </section>
    </div>

    <!-- Circular crop dialog -->
    <AvatarCropper
      v-if="cropFile"
      :file="cropFile"
      @cancel="cropFile = null"
      @cropped="onCropped"
    />
  </AppShell>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Refresh, Camera, Loading } from '@element-plus/icons-vue'
import AppShell from '@/components/AppShell.vue'
import Avatar from '@/components/common/Avatar.vue'
import AvatarCropper from '@/components/common/AvatarCropper.vue'
import { changeMyPassword, deleteMyAvatar, refreshAuth, updateMe, uploadMyAvatar, type User } from '@/api'
import { loadCurrentUser, setCurrentUser } from '@/session'

const me = ref<User | null>(null)
const savingProfile = ref(false)
const savingPassword = ref(false)
const refreshing = ref(false)
const uploadingAvatar = ref(false)
const removingAvatar = ref(false)
const avatarInput = ref<HTMLInputElement | null>(null)
// The file chosen for cropping; non-null shows the cropper dialog.
const cropFile = ref<File | Blob | null>(null)
const profileForm = reactive({ display_name: '', email: '' })
const passwordForm = reactive({ current_password: '', new_password: '' })

// Client-side guard so we reject obviously-bad files before uploading. The
// backend re-validates (type sniffing + size) authoritatively.
const MAX_AVATAR_BYTES = 5 * 1024 * 1024
const ACCEPTED_AVATAR_TYPES = ['image/png', 'image/jpeg', 'image/webp', 'image/gif']

onMounted(loadMe)

async function loadMe() {
  me.value = await loadCurrentUser()
  profileForm.display_name = me.value.display_name
  profileForm.email = me.value.email
}

async function saveProfile() {
  savingProfile.value = true
  try {
    me.value = await updateMe({ display_name: profileForm.display_name, email: profileForm.email })
    setCurrentUser(me.value)
    profileForm.display_name = me.value.display_name
    profileForm.email = me.value.email
    ElMessage.success('账号信息已保存')
  } catch { ElMessage.error('保存失败') } finally { savingProfile.value = false }
}

async function savePassword() {
  if (!passwordForm.current_password || !passwordForm.new_password) {
    ElMessage.warning('请填写当前密码和新密码')
    return
  }
  savingPassword.value = true
  try {
    await changeMyPassword({ ...passwordForm })
    passwordForm.current_password = ''
    passwordForm.new_password = ''
    ElMessage.success('密码已更新')
  } catch { ElMessage.error('密码更新失败') } finally { savingPassword.value = false }
}

async function refreshLogin() {
  refreshing.value = true
  try {
    await refreshAuth()
    ElMessage.success('登录状态已刷新')
  } catch { ElMessage.error('刷新失败') } finally { refreshing.value = false }
}

function pickAvatar() {
  avatarInput.value?.click()
}

function onAvatarSelected(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  // Reset the input immediately so selecting the same file again re-triggers change.
  input.value = ''
  if (!file) return
  if (!ACCEPTED_AVATAR_TYPES.includes(file.type)) {
    ElMessage.error('仅支持 PNG、JPEG、WebP、GIF 图片')
    return
  }
  if (file.size > MAX_AVATAR_BYTES) {
    ElMessage.error('图片不能超过 5 MB')
    return
  }
  // Hand off to the cropper — upload happens after the user confirms a circle.
  cropFile.value = file
}

// Receives the cropped circular PNG from the cropper and uploads it.
async function onCropped(blob: Blob) {
  cropFile.value = null
  uploadingAvatar.value = true
  try {
    const updated = await uploadMyAvatar(blob, 'avatar.png')
    me.value = updated
    setCurrentUser(updated)
    ElMessage.success('头像已更新')
  } catch {
    ElMessage.error('头像上传失败')
  } finally {
    uploadingAvatar.value = false
  }
}

async function removeAvatar() {
  removingAvatar.value = true
  try {
    await deleteMyAvatar()
    // Refetch so the session + local copy drop the avatar_url.
    me.value = await loadCurrentUser(true)
    setCurrentUser(me.value)
    ElMessage.success('已移除头像')
  } catch {
    ElMessage.error('移除失败')
  } finally {
    removingAvatar.value = false
  }
}

function roleLabel(role?: string) {
  if (role === 'admin') return '管理员'
  if (role === 'project_leader') return '负责人'
  return '未分配'
}
</script>

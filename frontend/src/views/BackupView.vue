<template>
  <AppShell>
    <div class="mb-6">
      <h1 class="text-2xl font-semibold tracking-tight text-[var(--color-text)]">备份与恢复</h1>
      <p class="text-sm text-[var(--color-text-secondary)] mt-1">
        导出系统备份，或上传备份 ZIP 恢复项目
      </p>
    </div>

    <!-- Cards -->
    <div class="grid gap-4 md:grid-cols-2 mb-6">
      <!-- Export -->
      <div class="card p-6">
        <div class="flex items-start gap-3 mb-4">
          <div class="w-10 h-10 rounded-lg flex items-center justify-center"
               style="background: var(--color-accent-subtle); color: var(--color-accent);">
            <el-icon :size="20"><Download /></el-icon>
          </div>
          <div class="flex-1">
            <h3 class="text-base font-semibold text-[var(--color-text)]">全量备份</h3>
            <p class="text-sm text-[var(--color-text-secondary)] mt-1">
              导出所有项目元数据、SQLite 和文件
            </p>
          </div>
        </div>
        <el-button type="primary" :loading="exporting" @click="downloadBackup" class="w-full">
          <el-icon class="mr-1"><Download /></el-icon>导出 ZIP
        </el-button>
      </div>

      <!-- Import -->
      <div class="card p-6">
        <div class="flex items-start gap-3 mb-4">
          <div class="w-10 h-10 rounded-lg flex items-center justify-center"
               style="background: var(--color-warning-subtle); color: var(--color-warning);">
            <el-icon :size="20"><Upload /></el-icon>
          </div>
          <div class="flex-1">
            <h3 class="text-base font-semibold text-[var(--color-text)]">导入备份</h3>
            <p class="text-sm text-[var(--color-text-secondary)] mt-1">
              上传系统导出的备份 ZIP，恢复丢失的项目
            </p>
          </div>
        </div>
        <el-upload :auto-upload="false" :on-change="handleImport" accept=".zip" :show-file-list="false" class="w-full">
          <el-button class="w-full">
            <el-icon class="mr-1"><Upload /></el-icon>选择 ZIP 并导入
          </el-button>
        </el-upload>
      </div>
    </div>

    <!-- Info panel -->
    <div class="card p-5">
      <div class="flex items-start gap-3">
        <el-icon :size="18" class="text-[var(--color-accent)] mt-0.5"><InfoFilled /></el-icon>
        <div class="text-sm text-[var(--color-text-secondary)] leading-relaxed">
          <div class="font-medium text-[var(--color-text)] mb-1">关于备份</div>
          <p>
            备份 ZIP 包含 <code class="text-[var(--color-text)] bg-[var(--color-surface-hover)] px-1.5 py-0.5 rounded text-[12px]">manifest.json</code>、
            <code class="text-[var(--color-text)] bg-[var(--color-surface-hover)] px-1.5 py-0.5 rounded text-[12px]">database/projects.json</code>
            和每个项目的 SQLite 及文件目录。
            导入时会跳过已存在的项目 ID，需要项目 owner 用户仍然存在。
          </p>
        </div>
      </div>
    </div>
  </AppShell>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { ElMessage, type UploadFile } from 'element-plus'
import { Download, Upload, InfoFilled } from '@element-plus/icons-vue'
import AppShell from '@/components/AppShell.vue'
import { exportFullBackup, importBackup } from '@/api'

const exporting = ref(false)

async function downloadBackup() {
  exporting.value = true
  try {
    const blob = await exportFullBackup()
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `labproject-backup-${Date.now()}.zip`
    link.click()
    URL.revokeObjectURL(url)
    ElMessage.success('导出成功')
  } catch { ElMessage.error('导出失败') } finally { exporting.value = false }
}

async function handleImport(upload: UploadFile) {
  if (!upload.raw) return
  try {
    const result = await importBackup(upload.raw)
    ElMessage.success(`已导入 ${result.imported_projects} 个项目`)
  } catch { ElMessage.error('导入失败') }
}
</script>

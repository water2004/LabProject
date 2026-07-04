<template>
  <AppShell>
    <div class="flex items-center justify-between mb-5">
      <div>
        <h1 class="text-xl font-semibold m-0">备份与恢复</h1>
        <p class="text-sm text-[var(--color-text-secondary)] m-0 mt-1">导出系统备份，或上传备份 ZIP 恢复项目</p>
      </div>
    </div>

    <div class="grid gap-4 md:grid-cols-2">
      <section class="bg-[var(--color-surface)] border border-[var(--color-border)] rounded-lg p-5">
        <h2 class="text-lg font-semibold mb-2">全量备份</h2>
        <p class="text-sm text-[var(--color-text-secondary)] mb-4">导出项目元数据、项目 SQLite 和全部项目文件</p>
        <el-button type="primary" :loading="exporting" @click="downloadBackup">导出 ZIP</el-button>
      </section>

      <section class="bg-[var(--color-surface)] border border-[var(--color-border)] rounded-lg p-5">
        <h2 class="text-lg font-semibold mb-2">导入备份</h2>
        <p class="text-sm text-[var(--color-text-secondary)] mb-4">上传由系统导出的备份 ZIP。导入时要求项目 owner 用户仍然存在</p>
        <el-upload :auto-upload="false" :on-change="handleImport" accept=".zip">
          <el-button>选择 ZIP 并导入</el-button>
        </el-upload>
      </section>
    </div>
  </AppShell>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { ElMessage, type UploadFile } from 'element-plus'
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
  } catch {
    ElMessage.error('导出失败')
  } finally {
    exporting.value = false
  }
}

async function handleImport(upload: UploadFile) {
  if (!upload.raw) return
  try {
    const result = await importBackup(upload.raw)
    ElMessage.success(`已导入 ${result.imported_projects} 个项目`)
  } catch {
    ElMessage.error('导入失败')
  }
}
</script>

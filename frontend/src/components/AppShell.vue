<template>
  <div class="shell">
    <aside class="sidebar">
      <h2>实验室项目</h2>
      <nav>
        <router-link to="/dashboard/projects">项目</router-link>
        <router-link to="/dashboard/search">搜索</router-link>
        <router-link to="/admin/projects">管理员</router-link>
        <router-link to="/admin/backup">备份</router-link>
      </nav>
    </aside>
    <main class="content">
      <slot />
    </main>
  </div>
</template>

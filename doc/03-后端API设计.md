# 后端 API 设计

> 参考：`D:\element-skin\doc\Element-Skin-v1-API设计规范.md`

## 1. 通用约定

Base path：

```text
/v1
```

认证：

```text
Cookie: access_token=<site_session_token>
```

后续如果引入 OAuth Bearer token，也必须解析成同一套 PermissionActor。

JSON 响应：

```http
Content-Type: application/json; charset=utf-8
```

错误格式：

```json
{
  "detail": "permission denied"
}
```

时间格式：

```text
Unix 毫秒时间戳
```

Cursor 分页响应：

```json
{
  "items": [],
  "has_next": false,
  "next_cursor": null,
  "page_size": 20
}
```

## 2. 初始化、认证与用户 API

系统只有两类用户：管理员和项目负责人。不提供普通用户自行注册。

初始化 API：

```text
GET  /v1/setup/status
POST /v1/setup/admin
```

`POST /v1/setup/admin` 只在 `users` 表为空时可用，用于创建第一个管理员并写入登录 cookie。系统初始化完成后再次调用必须返回 `409 Conflict`。

请求：

```json
{
  "display_name": "系统管理员",
  "email": "admin@example.com",
  "password": "至少 8 位"
}
```

响应：

```json
{
  "user": {
    "id": "user_id",
    "email": "admin@example.com",
    "display_name": "系统管理员",
    "status": "active",
    "roles": ["admin"],
    "permissions": []
  }
}
```

```text
POST /v1/auth/login
POST /v1/auth/logout
POST /v1/auth/session/refresh
GET  /v1/users/me
PATCH /v1/users/me
POST /v1/users/me/password
```

`POST /v1/auth/session/refresh` 延长当前 cookie 对应 session 的有效期，返回新的过期时间：

```json
{
  "ok": true,
  "expires_at": 1793232000000
}
```

`PATCH /v1/users/me` 允许用户修改自己的姓名和邮箱：

```json
{
  "display_name": "张三",
  "email": "zhangsan@example.com"
}
```

`POST /v1/users/me/password` 必须校验当前密码。成功后保留当前 session，踢掉该用户其他 session：

```json
{
  "current_password": "OldPassword123",
  "new_password": "NewPassword123"
}
```

管理员用户 API：

```text
GET    /v1/admin/users
POST   /v1/admin/users
PATCH  /v1/admin/users/{user_id}
POST   /v1/admin/users/{user_id}/password
```

`POST /v1/admin/users` 只创建项目负责人：

```json
{
  "display_name": "张三",
  "email": "zhangsan@example.com",
  "password": "至少 8 位"
}
```

`PATCH /v1/admin/users/{user_id}` 当前只允许更新账号状态：

```json
{
  "status": "disabled"
}
```

`POST /v1/admin/users/{user_id}/password` 用于管理员重置负责人密码，会踢掉目标用户所有 session。管理员不能通过该接口重置自己的密码，自己的密码必须走 `/v1/users/me/password`。

## 3. 项目 API

### 3.1 列出项目

```http
GET /v1/projects
```

权限：

```text
project.read.owned
project.read.assigned
project.read.any
```

Query：

| 参数 | 说明 |
| --- | --- |
| `scope` | `all`、`owned`、`assigned` |
| `status` | `active`、`archived`、`all` |
| `q` | 项目名称关键词 |
| `limit` | 分页大小 |
| `cursor` | 分页游标 |

响应：

```json
{
  "items": [
    {
      "id": "project_id",
      "name": "肿瘤标志物实验",
      "description": "",
      "owner_user_id": "user_id",
      "owner_display_name": "张三",
      "status": "active",
      "my_access_level": "owner",
      "head_commit_id": "commit_id",
      "head_commit_no": 12,
      "updated_at": 1793232000000,
      "created_at": 1793232000000
    }
  ],
  "has_next": false,
  "next_cursor": null,
  "page_size": 20
}
```

### 3.2 创建项目

```http
POST /v1/projects
```

权限：

```text
project.create.owned
```

请求：

```json
{
  "name": "肿瘤标志物实验",
  "description": "2026 年实验记录",
  "initial_markdown": "# 项目记录\n"
}
```

响应：

```json
{
  "id": "project_id"
}
```

### 3.3 获取项目详情

```http
GET /v1/projects/{project_id}
```

权限：

```text
project.read.owned
project.read.assigned
project.read.any
```

响应：

```json
{
  "id": "project_id",
  "name": "肿瘤标志物实验",
  "description": "",
  "owner_user_id": "user_id",
  "owner_display_name": "张三",
  "status": "active",
  "my_access_level": "editor",
  "head_commit_id": "commit_id",
  "head_commit_no": 12,
  "created_at": 1793232000000,
  "updated_at": 1793232000000
}
```

### 3.4 修改项目

```http
PATCH /v1/projects/{project_id}
```

权限：

```text
project.update.owned
project.update.any
```

请求：

```json
{
  "name": "新项目名称",
  "description": "新描述"
}
```

响应：

```json
{
  "ok": true
}
```

### 3.5 归档项目

```http
POST /v1/projects/{project_id}/archive
```

权限：

```text
project.archive.owned
project.archive.any
```

响应：

```json
{
  "ok": true
}
```

## 4. 文档与草稿 API

### 4.1 获取当前文档

```http
GET /v1/projects/{project_id}/document
```

权限：

```text
project_document.read.owned
project_document.read.assigned
project_document.read.any
```

响应：

```json
{
  "project_id": "project_id",
  "head_commit_id": "commit_id",
  "head_commit_no": 12,
  "content_markdown": "# 项目记录\n",
  "content_hash": "sha256",
  "updated_at": 1793232000000
}
```

### 4.2 获取自己的草稿

```http
GET /v1/projects/{project_id}/draft
```

权限：

```text
project_draft.read.owned
project_draft.read.assigned
project_draft.read.any
```

响应：

```json
{
  "base_commit_id": "commit_id",
  "content_markdown": "# 草稿\n",
  "content_hash": "sha256",
  "autosaved_at": 1793232000000,
  "dirty": true
}
```

### 4.3 自动保存草稿

```http
PUT /v1/projects/{project_id}/draft
```

权限：

```text
project_draft.update.owned
project_draft.update.assigned
project_draft.update.any
```

请求：

```json
{
  "base_commit_id": "commit_id",
  "content_markdown": "# 草稿\n"
}
```

响应：

```json
{
  "ok": true,
  "autosaved_at": 1793232000000,
  "content_hash": "sha256"
}
```

### 4.4 提交 commit

```http
POST /v1/projects/{project_id}/commits
```

权限：

```text
project_document.update.owned
project_document.update.assigned
project_document.update.any
```

请求：

```json
{
  "base_commit_id": "commit_id",
  "content_markdown": "# 新内容\n",
  "message": "更新实验条件"
}
```

响应：

```json
{
  "commit_id": "new_commit_id",
  "commit_no": 13,
  "parent_commit_id": "commit_id",
  "content_hash": "sha256"
}
```

冲突：

如果 `base_commit_id` 不是当前 HEAD，返回：

```http
409 Conflict
```

```json
{
  "detail": "document commit conflict"
}
```

## 5. 历史 API

### 5.1 commit 列表

```http
GET /v1/projects/{project_id}/commits
```

权限：

```text
project_commit.read.owned
project_commit.read.assigned
project_commit.read.any
```

响应：

```json
{
  "items": [
    {
      "id": "commit_id",
      "commit_no": 12,
      "parent_commit_id": "previous_commit_id",
      "message": "更新实验条件",
      "author_user_id": "user_id",
      "author_display_name": "张三",
      "content_hash": "sha256",
      "created_at": 1793232000000
    }
  ],
  "has_next": false,
  "next_cursor": null,
  "page_size": 20
}
```

### 5.2 commit 详情

```http
GET /v1/projects/{project_id}/commits/{commit_id}
```

权限：

```text
project_commit.read.owned
project_commit.read.assigned
project_commit.read.any
```

响应：

```json
{
  "id": "commit_id",
  "commit_no": 12,
  "parent_commit_id": "previous_commit_id",
  "content_hash": "sha256",
  "content_markdown": "# 历史内容\n",
  "message": "更新实验条件",
  "author_display_name": "张三",
  "created_at": 1793232000000
}
```

### 5.3 查看差异

```http
GET /v1/projects/{project_id}/commits/{commit_id}/diff
```

Query：

| 参数 | 说明 |
| --- | --- |
| `against` | 另一个 commit ID，默认 parent commit |

响应：

```json
{
  "base_commit_id": "c11",
  "target_commit_id": "c12",
  "diff_unified": "--- v11\n+++ v12\n..."
}
```

### 5.4 回滚

```http
POST /v1/projects/{project_id}/commits/{commit_id}/rollback
```

权限：

```text
project_commit.rollback.owned
project_commit.rollback.assigned
project_commit.rollback.any
```

请求：

```json
{
  "message": "回滚到版本 12",
  "base_commit_id": "current_head_commit_id"
}
```

响应：

```json
{
  "commit_id": "new_commit_id",
  "commit_no": 14,
  "parent_commit_id": "current_head_commit_id",
  "content_hash": "target_commit_content_hash"
}
```

## 6. 文件 API

### 6.1 文件列表

```http
GET /v1/projects/{project_id}/files
```

权限：

```text
project_file.read.owned
project_file.read.assigned
project_file.read.any
```

响应：

```json
{
  "items": [
    {
      "id": "file_id",
      "original_name": "report.pdf",
      "size_bytes": 1024,
      "sha256": "sha256",
      "mime_type": "application/pdf",
      "uploader_display_name": "张三",
      "created_at": 1793232000000
    }
  ],
  "has_next": false,
  "next_cursor": null,
  "page_size": 20
}
```

### 6.2 上传文件

```http
POST /v1/projects/{project_id}/files
```

权限：

```text
project_file.upload.owned
project_file.upload.assigned
project_file.upload.any
```

请求：

```http
Content-Type: multipart/form-data
```

字段：

| 字段 | 说明 |
| --- | --- |
| `file` | 文件内容 |

响应：

```json
{
  "id": "file_id",
  "sha256": "sha256"
}
```

不提供删除 API。

### 6.3 下载文件

```http
GET /v1/projects/{project_id}/files/{file_id}/download
```

权限：

```text
project_file.read.owned
project_file.read.assigned
project_file.read.any
```

响应：文件流。

## 7. 共享 API

### 7.1 成员列表

```http
GET /v1/projects/{project_id}/members
```

权限：

```text
project_share.read.owned
project_share.read.any
```

响应：

```json
{
  "items": [
    {
      "user_id": "user_id",
      "subject_id": "user:user_id",
      "display_name": "李四",
      "access_level": "editor",
      "status": "active",
      "granted_by_display_name": "张三",
      "created_at": 1793232000000,
      "updated_at": 1793232000000
    }
  ]
}
```

### 7.2 添加成员

```http
POST /v1/projects/{project_id}/members
```

权限：

```text
project_share.manage.owned
project_share.manage.any
```

请求：

```json
{
  "user_id": "user_id",
  "access_level": "viewer"
}
```

响应：

```json
{
  "ok": true
}
```

### 7.3 修改成员权限

```http
PATCH /v1/projects/{project_id}/members/{subject_id}
```

请求：

```json
{
  "access_level": "editor"
}
```

响应：

```json
{
  "ok": true
}
```

### 7.4 撤销共享

```http
DELETE /v1/projects/{project_id}/members/{subject_id}
```

语义：撤销共享关系，不删除用户、不删除项目数据。

响应：

```json
{
  "ok": true
}
```

## 8. 搜索 API

搜索使用 Go 后端内嵌 Bleve 索引。Bleve 不是安全边界，后端必须基于 PermissionActor 和 PostgreSQL 项目成员关系过滤可见项目。

```http
GET /v1/search
```

权限：

```text
project_search.read.owned
project_search.read.assigned
project_search.read.any
```

Query：

| 参数 | 说明 |
| --- | --- |
| `q` | 搜索关键词 |
| `scope` | `all`、`owned`、`assigned` |
| `limit` | 数量 |
| `cursor` | 游标 |

响应：

```json
{
  "items": [
    {
      "project_id": "project_id",
      "project_name": "肿瘤标志物实验",
      "owner_display_name": "张三",
      "head_commit_id": "commit_id",
      "snippet": "...关键词...",
      "rank": 0.91,
      "updated_at": 1793232000000
    }
  ],
  "has_next": false,
  "next_cursor": null,
  "page_size": 20
}
```

实现要求：

```text
1. 后端先从 PostgreSQL 计算 actor 可见项目集合。
2. Bleve 对 title、project_name、owner_display_name、content 执行全文搜索。
3. 返回结果必须再次按 project_id 做可见性校验。
4. 如果索引缺失或损坏，返回明确错误并触发重建任务，不直接降级为全库扫描。
```

## 9. 管理员项目 API

### 9.1 按负责人分组列出项目

```http
GET /v1/admin/projects/by-owner
```

权限：

```text
project.read.any
```

响应：

```json
{
  "items": [
    {
      "owner_user_id": "user_id",
      "owner_display_name": "张三",
      "project_count": 2,
      "projects": [
        {
          "id": "project_id",
          "name": "肿瘤标志物实验",
          "status": "active",
          "member_count": 3,
          "file_count": 8,
          "updated_at": 1793232000000
        }
      ]
    }
  ]
}
```

## 10. 备份 API

### 10.1 创建全量导出任务

```http
POST /v1/admin/backups/export
```

权限：

```text
project_backup.export.any
```

响应：

```json
{
  "backup_id": "backup_id"
}
```

### 10.2 上传并导入备份

```http
POST /v1/admin/backups/import
```

权限：

```text
project_backup.import.any
```

请求：

```http
Content-Type: multipart/form-data
```

响应：

```json
{
  "backup_id": "backup_id"
}
```

### 10.3 下载备份

```http
GET /v1/admin/backups/{backup_id}/download
```

权限：

```text
project_backup.export.any
```

响应：ZIP 文件流。

### 10.4 导出单个项目

```http
GET /v1/projects/{project_id}/export
```

权限：

```text
project_backup.export.owned
project_backup.export.any
```

响应：ZIP 文件流。

## 11. API 测试要求

- 所有受保护 API 必须测试未认证、无权限、owned、assigned、any 四类路径。
- 文件上传失败必须验证不会留下孤儿文件和孤儿 SQLite 记录。
- 提交 commit 失败必须验证草稿、HEAD、blob、Bleve 索引不被污染。
- 搜索必须验证权限过滤，不能仅验证关键词匹配。
- 备份导入必须验证损坏 ZIP、版本不兼容、重复项目 ID。

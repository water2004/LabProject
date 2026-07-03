# Markdown 线性版本控制设计

## 1. 目标

项目 Markdown 主文档采用一个简化的 Git-like 线性版本控制模型。

它借用 Git 的核心概念：

```text
HEAD
commit
parent
blob
working draft
```

但第一版明确不支持：

```text
branch
merge
rebase
tag
多人实时协同编辑
```

目标是获得可靠的审计、冲突检测、历史查看、diff 和回滚能力，同时保持实现简单。

## 2. 历史模型

每个项目只有一个 Markdown 主文档，历史永远线性：

```text
c1 -- c2 -- c3 -- c4
                  ^
                 HEAD
```

每个 commit 指向一个 Markdown blob：

```text
commit
  id
  commit_no
  parent_commit_id
  content_hash -> blob
  author
  message
  created_at
```

blob 是不可变内容：

```text
blob
  hash = sha256(content_markdown)
  content_markdown
  size_bytes
```

## 3. 回滚模型

回滚不修改历史，也不把 HEAD 移回旧 commit。

回滚到 `c2` 时，创建一个新 commit：

```text
c1 -- c2 -- c3 -- c4 -- c5
      ^                 ^
      |                 HEAD
 rollback target        c5.content_hash = c2.content_hash
```

`c5.parent_commit_id = c4.id`，因此历史仍然线性。

## 4. 草稿模型

草稿相当于每个用户自己的 working copy。

```text
document_drafts.subject_id
document_drafts.base_commit_id
document_drafts.content_markdown
document_drafts.content_hash
document_drafts.autosaved_at
document_drafts.dirty
```

编辑流程：

```text
1. 打开项目时读取 HEAD。
2. 读取当前 actor 的 draft。
3. 如果 draft.base_commit_id == HEAD 且 dirty=true，提示恢复草稿。
4. 编辑时定时保存 draft。
5. 提交时要求 base_commit_id == HEAD。
```

## 5. 提交流程

提交输入：

```json
{
  "base_commit_id": "current_head_commit_id",
  "content_markdown": "# 新内容\n",
  "message": "更新实验条件"
}
```

后端流程：

```text
1. 校验 actor 拥有 project_document.update.*。
2. 读取 SQLite document_refs.HEAD。
3. 如果 base_commit_id != HEAD，返回 409。
4. 计算 content_hash。
5. 如果 document_blobs 不存在该 hash，写入 blob。
6. 创建 document_commits：
   parent_commit_id = HEAD
   content_hash = content_hash
7. 更新 document_refs HEAD = new_commit_id。
8. 更新 PostgreSQL projects.head_commit_id/head_commit_no/updated_at。
9. 更新 Bleve 搜索索引。
10. 将当前 subject 的 draft 标记为 clean。
```

SQLite 写入必须在事务中完成：

```text
insert blob if missing
insert commit
update HEAD
update draft
commit transaction
```

## 6. 冲突处理

冲突条件：

```text
base_commit_id != current HEAD
```

返回：

```http
409 Conflict
```

```json
{
  "detail": "document commit conflict"
}
```

第一版不做自动 merge。前端提示用户：

```text
文档已有新的提交。你可以查看最新版本，保留当前草稿，并手动合并后重新提交。
```

## 7. Diff

diff 不存数据库，动态生成。

流程：

```text
1. 读取 target commit。
2. 如果未指定 against，则使用 target.parent_commit_id。
3. 读取两个 commit 对应 blob。
4. 生成 unified diff 或结构化 diff。
```

API：

```text
GET /v1/projects/{project_id}/commits/{commit_id}/diff?against={base_commit_id}
```

## 8. 数据完整性

必须保证：

- commit 不可变。
- blob 不可变。
- HEAD 只能指向存在的 commit。
- commit.parent_commit_id 必须为空或指向存在的 commit。
- 除初始 commit 外，新增 commit 的 parent 必须等于提交时的 HEAD。
- 回滚创建新 commit，不修改旧 commit。

## 9. 与搜索索引的关系

Bleve 只索引 HEAD 指向的当前 Markdown。

提交成功后：

```text
HEAD -> new commit
new commit -> blob
blob.content_markdown -> markdown plain text -> Bleve
```

如果 Bleve 更新失败：

```text
1. commit 仍然成功。
2. 写入 search_reindex_jobs。
3. 后台从 HEAD 和 blob 重建索引。
```

## 10. 与备份的关系

单项目备份必须包含：

```text
project.sqlite
files/
```

因为 `document_commits`、`document_blobs`、`document_refs` 都在项目 SQLite 中，所以单项目备份可以完整恢复 Markdown 历史。

恢复后可以从 HEAD 重建 Bleve 当前索引。

## 11. 测试要求

必须覆盖：

- 初始项目创建后存在初始 blob、commit 和 HEAD。
- 相同 Markdown 内容复用 blob。
- 提交成功后 HEAD 前进。
- `base_commit_id != HEAD` 返回 409。
- 回滚创建新 commit，且不修改旧 commit。
- diff 默认比较 parent。
- 草稿按 subject 隔离。
- 提交失败不会写入半个 commit 或移动 HEAD。
- Bleve 更新失败不会回滚 commit，但会产生重建任务。

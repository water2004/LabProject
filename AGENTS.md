# 编码规范

> 根目录 `AGENTS.md` 与本文件必须完全一致。修改其中一份时，必须同步另一份并验证内容一致。
>
> 本文件记录长期工程规范。用户对某一次任务给出的特殊授权，例如允许破坏式重构、重建本地数据库或手动迁移数据，只对该次任务有效，不得沉淀为仓库的默认行为。

## 1. 通用原则

- 优先贴合 Element Skin 的工程风格。
- 代码结构必须层次清晰、高内聚、低耦合。
- 不为同一功能保留多套实现；删除旧路径后再让新路径成为唯一事实来源。
- 业务数据必须结构化建模，不用 JSON 字符串逃避表设计。
- Handler 不写复杂业务流程；业务规则、权限判断、跨存储一致性放在 service 层。
- 数据库层不得做权限判断，不返回 HTTP 语义错误。
- 错误路径必须验证不会污染 PostgreSQL、SQLite、Redis、Bleve 或文件系统。
- 任何破坏式数据库或文件操作都必须有当前任务的明确授权，并且只作用于明确的本地开发目标。
- 重构以减少真实复杂度、重复逻辑或职责混乱为目标，不做无行为收益的风格性搬运。

## 2. 前端规范

技术栈：

```text
Vue 3
TypeScript
Vite
Element Plus
Tailwind CSS
```

格式：

- Vue 文件使用 `<script setup lang="ts">`。
- 不使用分号。
- 使用单引号。
- `printWidth` 为 100。
- 后端字段保持 snake_case，前端类型也保留 snake_case。

目录职责：

```text
src/api                 API wrapper
src/api/__tests__       API wrapper 测试
src/components/ui       通用 UI 封装
src/components/common   通用业务组件
src/components/project  项目业务组件
src/components/admin    管理后台组件
src/composables         可复用状态和流程
src/permissions         页面权限配置
src/views               页面级视图
```

规则：

- 组件不得直接创建 axios 实例；API 调用必须通过 `src/api/client.ts` 和 `src/api/*` wrapper。
- 页面级组件负责数据加载、路由跳转、消息提示和业务流程编排。
- 子组件通过 props 接收数据，通过 emit 暴露用户意图，不直接越级调用业务 API。
- 复杂页面必须把可复用状态和流程沉入 composable，避免单个 view 承载多个业务域。
- 页面访问控制使用权限码，不使用角色名；路由和导航逻辑必须复用同一套权限判断。
- 操作型页面保持克制、清晰、可扫描，不做营销页布局。
- 大型编辑器、图表、预览器等重依赖必须按使用场景拆分加载；只读预览不得无意加载完整编辑器。

优先使用：

```text
UiCard
UiButton
ActionBar
SearchBar
CursorPager
```

如果项目中没有这些组件，先按 Element Skin 风格补充通用组件，再在业务页面复用。

## 3. 后端规范

技术栈：

```text
Go
net/http
pgx / pgxpool
PostgreSQL
SQLite
Redis 可选
Bleve
```

分层：

```text
internal/httpapi/*       HTTP 请求解析、认证包装、响应
internal/service/*       业务规则、权限判断、跨存储协调
internal/database/*      PostgreSQL store
internal/projectstore/*  项目 SQLite store
internal/storage/*       文件存储抽象或文件系统工具
internal/search/*        Bleve 搜索索引
internal/permission/*    权限 catalog、actor、bitset
internal/model           跨层模型
internal/util            通用工具
```

Handler 规则：

- 解析 path、query、JSON、multipart。
- 调用 Auth 包装获得 actor。
- 调用 service。
- 返回 JSON 或文件流。
- 不直接编排多个数据库写入，不直接做业务权限判断。

Service 规则：

- 所有受保护方法必须接收 `permission.Actor`。
- 先读取业务资源，再做权限判断；不可见资源返回 404。
- 权限通过后做状态校验和写入。
- 负责 PostgreSQL、SQLite、Redis、Bleve、文件系统之间的一致性。
- 任何跨存储写入必须有明确的提交顺序和失败补偿策略。
- 外部副作用失败不得静默吞掉，除非该副作用被设计为派生数据或审计的 best effort，并且测试覆盖这种降级行为。

推荐签名：

```go
func (s Service) CommitDocument(ctx context.Context, actor permission.Actor, input CommitDocumentInput) (CommitDocumentOutput, error)
```

Database 规则：

- Store 方法第一个参数为 `context.Context`。
- PostgreSQL 使用 `pgx`。
- 事务使用 `Begin`、`defer tx.Rollback(ctx)`、成功后 `tx.Commit(ctx)`。
- 数据库层返回存储语义错误，不返回 HTTP 语义错误。
- 数据库层不得检查权限。

时间：

```text
统一使用 Unix 毫秒时间戳
```

错误：

```json
{
  "detail": "permission denied"
}
```

## 4. 权限编码规范

权限码格式：

```text
resource.action.scope
```

新增权限必须同时更新：

```text
permission catalog
内置角色
session policies
权限文档
catalog 测试
前端页面权限配置
```

禁止：

```go
if actor.Role == "admin" {}
if user.IsAdmin {}
```

允许：

```go
actor.Require("project.read.any")
actor.HasAny("project.read.owned", "project.read.assigned", "project.read.any")
```

前端可以展示角色标签，但访问控制必须基于权限码或后端返回的资源访问级别。

## 5. PostgreSQL 规范

- 可查询、可筛选、可约束的数据必须拆成列。
- 不使用 JSON/JSONB 承载核心业务状态。
- 列名使用 snake_case。
- 主键 ID 使用 TEXT。
- 时间字段使用 BIGINT。
- 列表接口优先 cursor 分页。
- 删除行为必须明确；项目文件不允许提供业务删除接口。
- 会影响多个表的写入必须由 database 层事务包住，service 层负责跨存储补偿。
- schema 可重构，但迁移路径、测试夹具和文档必须同步更新。

## 6. SQLite 规范

- 每个项目一个 SQLite。
- SQLite schema 必须有 `schema_version`。
- 项目版本记录不可变。
- 回滚通过新增版本实现。
- 草稿按 `subject_id` 隔离。
- SQLite 不保存全局用户表，只保存必要的 user_id 和 subject_id 快照。
- 任何写入失败都不能留下半条 commit、孤儿 blob、错误 HEAD 或错误草稿状态。

## 7. 文件存储规范

- 文件上传先写临时文件。
- 校验通过后进入受控提交流程。
- 最终目录按项目或用户隔离。
- 数据库写入失败必须清理本次写入的临时文件和最终文件。
- 成功写入项目 SQLite 后再更新 PostgreSQL 计数；如果计数更新失败，必须明确返回错误并补偿或提供可验证的修复路径。
- 不提供项目文件删除接口；头像等可替换文件必须清理旧文件或明确记录 best effort。
- 失败路径测试必须断言磁盘上没有本次操作留下的孤儿文件。

## 8. API 规范

- 站点 API 放在 `/v1` 下。
- JSON 请求使用 `Content-Type: application/json`。
- 文件上传使用 `multipart/form-data`。
- 成功无内容可返回 `204`。
- 业务错误返回明确状态码，不用 500 掩盖。
- 404 可用于资源不存在或对当前 actor 不可见。
- 响应结构必须稳定；测试要精确断言 method、path、query、body、status 和关键响应字段。

## 9. 搜索和备份规范

- 正式全文搜索方案使用 Bleve。
- Bleve 作为 Go 后端内嵌索引库，不单独部署 JVM 搜索服务。
- Bleve 索引目录放在 `storage/search/projects.bleve/`。
- Bleve 索引是派生数据，事实来源仍然是 PostgreSQL 和项目 SQLite。
- 提交文档版本后应同步更新 Bleve；更新失败时写入重建任务。
- 搜索权限必须在 service 层通过 `permission.Actor` 和项目成员关系判断。
- Bleve 结果返回给前端前必须按 `project_id` 做二次权限校验。
- 备份导入必须先校验 manifest、schema_version、路径安全和项目完整性，再写入事实存储。
- 备份导入失败不能留下半导入项目、半写 SQLite、半写文件目录或错误索引任务。

## 10. 测试规范

后端测试：

- 后端总覆盖率必须达到 90% 以上，以 `go test ./... -coverprofile=coverage.out` 和 `go tool cover -func=coverage.out` 的 total 为准。
- coverage profile 是临时产物，不得提交。
- database 测试放在对应 store 包。
- service 测试覆盖权限、状态转换、跨存储一致性和错误补偿。
- httpapi 测试覆盖请求解析、认证、状态码、响应结构和文件流。
- integration 测试覆盖完整 HTTP 流程，但不能替代底层精准单测。
- 任何会写 PostgreSQL 的测试必须使用 `internal/testutil` 创建隔离测试库。
- 测试不得读取 `config.yaml` 的 `database.url`，也不得使用 `DATABASE_URL` 指向的开发或生产库。
- 默认测试库命名为 `labproject_go_test_<pid>_<n>`，测试结束自动 drop。
- 如需指定固定测试库，只允许通过 `TEST_DATABASE_URL` 指向库名包含 `test` 的数据库；管理员连接通过 `ADMIN_DATABASE_URL` 覆盖。
- 文件存储、Bleve 索引、备份目录必须使用 `t.TempDir()`，不得写入仓库的 `storage/`。

测试质量：

- 不允许弱测试；不能只断言“没有报错”。
- 能断言的字段必须断言，包括状态码、错误 detail、数据库行、SQLite 行、文件是否存在、计数、权限结果和响应 JSON。
- 重要错误路径必须断言操作前后事实来源没有被污染。
- 表驱动测试必须给每个 case 明确命名，并断言每个 case 的差异点。
- 对时间、ID、hash、cursor 等动态值，断言格式、顺序、相等关系或可解码性。

必须覆盖：

```text
未认证
无权限
owned 成功
assigned viewer 成功或拒绝
assigned editor 成功
any 管理员成功
错误路径无污染
```

项目业务重点测试：

- 创建项目失败回滚 PostgreSQL、SQLite 和文件目录。
- 自动保存草稿只影响当前 subject。
- 版本冲突返回 409，且 HEAD、blob、草稿和搜索索引不被污染。
- 回滚创建新版本，不修改旧版本。
- 文件上传失败不留下孤儿文件，成功后 SQLite 和 PostgreSQL 计数一致。
- 搜索结果不能泄漏无权限项目。
- Bleve 索引损坏或缺失时必须能触发重建或写入重建任务。
- 备份导入损坏 ZIP、非法路径、schema 不兼容或重复项目失败且无污染。

前端测试：

- API wrapper 测试精确 method、path、params、body。
- 权限页面测试 firstAccessible path 和导航可见性。
- 编辑页测试自动保存状态、提交、冲突和离开提示。
- 上传页测试成功、失败提示和队列状态。

## 11. 提交规范

Commit message 使用英文：

```text
feat: add project document editor
add: project database design
fix: reject assigned viewer document commits
test: cover project search permissions
docs: add backup import design
```

一次提交只表达一个主要意图。

## 12. 禁忌

- 不在组件中直接调用 axios。
- 不在 handler 中写复杂业务。
- 不在 database store 中判断权限。
- 不把结构化业务数据塞进 JSON 字符串。
- 不通过角色名判断管理员。
- 不提供项目文件删除 API。
- 不让搜索先查全库再在前端过滤权限。
- 不把 Bleve 当作权限系统。
- 不在备份导入失败后留下半导入项目。
- 不用低覆盖率集成测试冒充精准单元测试。

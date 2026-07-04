# LabProject 开发指南

## 环境要求

| 工具 | 版本 | 说明 |
|------|------|------|
| Go | 1.22+ | 后端编译和运行 |
| Node.js | 20+ | 前端构建 |
| PostgreSQL | 17+ | 系统数据存储 |
| Redis | 8+ | 会话和缓存 |

## 快速启动

### Windows

```powershell
# 一键启动（PowerShell）
.\dev.ps1

# 或使用批处理
dev.bat
```

### 手动启动

**1. 启动 PostgreSQL 和 Redis**（确保本地已安装并运行）

**2. 启动后端**

```bash
cd backend
go run ./cmd/labproject/
# 后端运行在 http://localhost:8080
```

**3. 启动前端**

```bash
cd frontend
npm install    # 首次需要
npm run dev
# 前端运行在 http://localhost:5173
# /v1 API 请求自动代理到 localhost:8080
```

## 配置文件

`config.yaml` 包含开发环境的默认配置：

```yaml
server:
  http_addr: ":8080"
  secure_cookies: false                    # 开发环境不强制 HTTPS
  public_url: "http://localhost:5173"      # 用户在浏览器里访问的地址（Vite 端口）

database:
  url: "postgres://postgres:12345678@localhost:5432/labproject?sslmode=disable"

storage:
  directory: "./storage"

search:
  index_dir: "./storage/search/projects.bleve"

session:
  access_minutes: 30       # access token 有效期
  duration_hours: 168      # refresh token 有效期 (7天)

redis:
  addr: "127.0.0.1:6379"
  auth_cache_ttl_seconds: 30
```

可通过环境变量覆盖配置（见 `docker-compose.yml` 中的环境变量）。

## 数据库

首次启动时，后端会自动创建所需的数据库表（通过 `Migrate()` 函数）。

- **PostgreSQL**: 用户、权限、项目注册信息、会话
- **项目 SQLite**: 每个项目的 Markdown 历史、草稿、文件元数据
- **Bleve**: 全文搜索索引（自动从 PostgreSQL + SQLite 重建）

## 运行测试

```bash
# 后端测试
cd backend
go test ./...

# 前端测试
cd frontend
npm test

# 前端类型检查
npx vue-tsc --noEmit
```

## 生产部署

生产环境使用 Docker Compose：

```bash
docker compose up -d
```

镜像通过 GitHub Actions 自动构建并推送到 GHCR。

## 项目结构

```
├── backend/               # Go 后端
│   ├── cmd/labproject/    # 入口
│   └── internal/
│       ├── config/        # 配置
│       ├── database/      # PostgreSQL 数据层
│       ├── httpapi/       # HTTP 路由和处理器
│       ├── permission/    # 权限模型
│       ├── projectstore/  # 每个项目的 SQLite 操作
│       ├── redisstore/    # Redis 缓存
│       ├── search/        # Bleve 搜索
│       └── service/       # 业务逻辑层
│           ├── auth/      # 认证 token 管理
│           ├── backup/    # 备份导出/导入
│           ├── project/   # 项目 CRUD
│           └── user/      # 用户管理
├── frontend/              # Vue 3 前端
│   └── src/
│       ├── api/           # API 调用
│       ├── components/    # 共享组件
│       ├── composables/   # Vue composables
│       ├── styles/        # CSS (Tailwind)
│       └── views/         # 页面
├── doc/                   # 设计文档
├── config.yaml            # 开发配置
├── docker-compose.yml     # 生产部署
├── dev.ps1                # 开发启动脚本
└── dev.bat                # 开发启动脚本 (批处理)
```

## 认证方式

系统使用双 Token 认证：

- **Access Token**: 短期（15min），内存中存储，通过 HTTP Header 发送 `Authorization: Bearer <token>`
- **Refresh Token**: 长期（7天），HttpOnly Secure SameSite=Strict Cookie，仅用于刷新 access token

登录时，access token 在响应 body 中返回，refresh token 通过 Set-Cookie 设置。

## 用户系统

- 首次启动时访问 `/login`，系统检测到未初始化，显示创建管理员表单
- 管理员登录后可在后台创建项目负责人账号
- 不支持用户自行注册
- 项目负责人可将项目共享给其他用户（viewer/editor）

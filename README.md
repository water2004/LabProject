# 实验室项目管理系统

初版实现包含：

- Go 后端、PostgreSQL、每项目 SQLite。
- Vue 3 + Element Plus 前端。
- Markdown 线性 commit/blob/HEAD 版本模型。
- 项目文件只追加上传。
- 项目共享、权限过滤和 Bleve 搜索。
- Docker Compose 生产部署。

## 本地生产模式

```text
docker compose up --build
```

默认访问：

```text
http://localhost:8081
```

默认管理员：

```text
admin@example.com
ChangeMe123!
```

生产环境应通过环境变量覆盖：

```text
ADMIN_EMAIL
ADMIN_PASSWORD
SECURE_COOKIES
HTTP_PORT
```

## 开发模式

本项目启动时按以下顺序加载配置：

```text
内置默认值 -> config.yaml -> 环境变量覆盖
```

默认会读取项目根目录的 [config.yaml](./config.yaml)。也可以通过 `CONFIG_FILE` 指定其他配置文件。

本项目开发环境默认复用 Element Skin 本机 PostgreSQL：

```text
postgres://postgres:12345678@localhost:5432/labproject?sslmode=disable
```

后端：

```powershell
cd D:\LabProject\backend
go run ./cmd/labproject
```

常用环境变量覆盖项：

```text
CONFIG_FILE
HTTP_ADDR
DATABASE_URL
STORAGE_DIR
SEARCH_INDEX_DIR
ADMIN_EMAIL
ADMIN_PASSWORD
SESSION_DURATION_HOURS
SECURE_COOKIES
```

前端：

```powershell
cd D:\LabProject\frontend
npm install
npm run dev
```

访问：

```text
http://localhost:5173
```

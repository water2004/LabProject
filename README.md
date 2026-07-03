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

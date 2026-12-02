---
name: xh-kit-backend
description: 在星禾小灶 xh_kit 项目中开发、测试或排查 Go 后端及其 MySQL 数据访问时使用，定位代码入口并遵循现有配置、探针和数据库约定。
---

# 星禾小灶后端

下列路径相对于项目根目录。Go 模块位于 `backend/`，模块名为 `xh_kit/backend`。从 `backend/` 运行 Go 命令，以便 Viper 找到相对于工作目录的 `configs/`。

## 按改动定位文件

| 要修改的行为 | 入口与约定 |
| --- | --- |
| 启动、配置、依赖装配、退出 | `backend/cmd/app/main.go` 管理服务和连接池的生命周期。收到 SIGINT 或 SIGTERM 后有 10 秒完成 HTTP 优雅关闭。 |
| HTTP 路由与探针 | 在 `backend/internal/api/router.go` 注册 Gin 路由。探针依赖小接口 `Pinger`，可在同目录的 `router_test.go` 用 httptest 和替身覆盖数据库故障。 |
| 数据库访问 | `backend/internal/database/database.go` 创建 Store。`Store.SQL` 提供 sqlx，`Store.ORM` 提供 GORM，两者共享同一 database/sql 连接池。新增查询复用该池，并传递请求上下文。 |
| 表结构与业务约束 | 先读 `doc/数据库/数据库设计.md` 理解业务语义，再对照 `db/migrations/` 中的基线与增量 SQL 核实列、索引和约束。迁移通过 golang-migrate CLI 在发布时执行，目标为 MySQL 8.4，DATETIME(6) 按 UTC 写入。 |
| 配置与打包 | 本地配置在 `backend/configs/config.yaml`，启动示例在 `backend/README.md`。镜像使用 `backend/Dockerfile` 多阶段构建；若新增编译所需的顶层目录，检查构建阶段的 COPY 列表。 |

## 配置与探针约定

- 监听地址依次取显式传入的 `--addr`、`XH_ADDR`、YAML 的 `addr`、默认值 `:8080`。设置 `XH_ENV=production` 启用 Logrus JSON 日志。
- 用 `XH_MYSQL_DSN` 注入数据库凭据，示例配置保留空值。DSN 留空时允许独立启动 HTTP；提供 DSN 后启动阶段检查连接，失败即退出。排错时不要把含密码的 DSN 写入日志。
- `GET /healthz` 只检查 HTTP 服务存活。`GET /readyz` 在未配置数据库时返回 200；已配置时，在请求上下文内用 2 秒超时探测数据库，失败返回 503。修改探针时覆盖这两种运行模式。

## 本地验证

从 `backend/` 运行 `go test ./...` 和 `go vet ./...`。需要验证启动或监听配置时，运行 `go run ./cmd/app` 并请求上述探针。验证生产镜像时，以 `backend/` 为构建上下文执行 `docker build -t xh-backend .`。

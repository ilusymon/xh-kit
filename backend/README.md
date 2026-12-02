# 星禾小灶后端

在本目录执行 `go run ./cmd/app`，访问 `http://localhost:8080/healthz`。使用 `go test ./...` 运行测试。

Cobra 的 `--addr` 优先于环境变量 `XH_ADDR`，其次读取 `configs/config.yaml` 和内置默认值。设置 `XH_ENV=production` 启用 JSON 日志。

`configs/config.yaml` 支持 Spring 风格的环境变量占位符。`${NAME}` 要求变量已设置，缺失时启动报错。`${NAME:默认值}` 在变量未设置时使用默认值，例如 `${REDIS_ADDR:redis:6379}`。PowerShell 中可用 `$env:REDIS_ADDR = '127.0.0.1:6379'` 覆盖地址。Docker 镜像包含同一份 YAML，Compose 从宿主环境或项目的 `.env` 将变量传入容器。

后端启动时从当前目录加载 `.env`，已有进程环境变量优先。新环境可从 `.env.example` 复制一份并填写凭据。`XH_MYSQL_DSN` 选择 `kit` 数据库，按 UTC 读写时间。留空可独立启动 HTTP 服务。配置数据库后，启动时检查连接，运行时 `GET /readyz` 在数据库不可用时返回 503。sqlx 和 GORM 共享同一 database/sql 连接池。首次建库和导入表结构见 [数据库设计](../db/数据库设计.md)。

在已有 xcook 服务的 Docker 主机上，从本目录运行 `docker compose up -d --build`。容器通过外部网络 `umifox-net` 访问 `mysql8:3306` 和 `redis:6379`。宿主机默认发布端口为 8080，可通过 `KIT_PORT` 覆盖。在 Docker 网络外直接运行 Go 时，需将 DSN 中的主机及端口改为可访问的 MySQL 地址。

微信沿用 xcook 的 `WECHAT_APP_ID` 和 `WECHAT_APP_SECRET`。七牛使用 `QINIU_*` 配置区域、空间、访问域名和密钥。Redis 使用 `REDIS_ADDR`、`REDIS_PASSWORD` 和 `REDIS_DB`。这些变量供后端业务代码读取，目前健康检查只探测 MySQL。

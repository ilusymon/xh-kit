# 星禾小灶后端

在本目录执行 `go run ./cmd/app`，访问 `http://localhost:8080/healthz`。使用 `go test ./...` 运行测试。

Cobra 的 `--addr` 优先于环境变量 `XH_ADDR`，其次读取 `configs/config.yaml` 和内置默认值。设置 `XH_ENV=production` 启用 JSON 日志。

通过环境变量 `XH_MYSQL_DSN` 接入 MySQL，格式为 `user:password@tcp(host:3306)/dbname?parseTime=true&loc=UTC&charset=utf8mb4`。留空可独立启动 HTTP 服务。配置数据库后，启动时检查连接，运行时 `GET /readyz` 在数据库不可用时返回 503。sqlx 和 GORM 共享同一 database/sql 连接池。业务表结构见 ../db/schema.sql，服务启动时不执行迁移。

使用 `docker build -t xh-backend .` 构建镜像，使用 `docker run --rm -p 8080:8080 xh-backend` 启动。

# 星禾小灶后端

在本目录执行 `go run ./cmd/app`，访问 `http://localhost:8080/healthz`。使用 `go test ./...` 运行测试。

Cobra 的 `--addr` 优先于环境变量 `XH_ADDR`，其次读取 `configs/config.yaml` 和内置默认值。设置 `XH_ENV=production` 启用 JSON 日志。

`configs/config.yaml` 支持 Spring 风格的环境变量占位符。`${NAME}` 要求变量已设置，缺失时启动报错。`${NAME:默认值}` 在变量未设置时使用默认值，例如 `${REDIS_ADDR:redis:6379}`。PowerShell 中可用 `$env:REDIS_ADDR = '127.0.0.1:6379'` 覆盖地址。Docker 镜像包含同一份 YAML，Compose 从宿主环境或项目的 `.env` 将变量传入容器。

后端启动时从当前目录加载 `.env`，已有进程环境变量优先。新环境可从 `.env.example` 复制一份并填写凭据。`XH_MYSQL_DSN` 选择 `kit` 数据库，按 UTC 读写时间。留空可独立启动 HTTP 服务。配置数据库后，启动时检查连接，运行时 `GET /readyz` 在数据库不可用时返回 503。sqlx 和 GORM 共享同一 database/sql 连接池。发布时独立运行 golang-migrate，首次建库、旧库接入和增量升级见 [数据库设计](../doc/数据库/数据库设计.md#5-安装与首版约定)。

在已有 xcook 服务的 Docker 主机上，从本目录运行 `docker compose up -d --build`。容器通过外部网络 `umifox-net` 访问 `mysql8:3306` 和 `redis:6379`。宿主机默认发布端口为 8080，可通过 `KIT_PORT` 覆盖。在 Docker 网络外直接运行 Go 时，需将 DSN 中的主机及端口改为可访问的 MySQL 地址。

微信沿用 xcook 的 `WECHAT_APP_ID` 和 `WECHAT_APP_SECRET`。七牛使用 `QINIU_*` 配置区域、空间、访问域名和密钥。Redis 使用 `REDIS_ADDR`、`REDIS_PASSWORD` 和 `REDIS_DB`。登录和上传使用服务端环境变量。七牛直传通过 SDK 查询空间上传域名，读取地址使用 `QINIU_PUBLIC_BASE_URL`。升级至迁移 V5 后，已配置七牛及 MySQL 的服务自动回收超过 `XH_IMAGE_RETENTION` 的未引用对象，默认保留 24 小时。存活和就绪探针沿用原有协议。

## 服务器部署

在服务器的 Git 仓库中，将 `.env` 放在 `backend/docker-compose.yml` 同目录，然后执行：

```bash
cd backend
bash deploy.sh develop/1.1
```

省略参数时使用当前检出的分支。脚本从 `origin` 拉取指定分支的最新提交，从临时目录构建，并使用该提交的 Compose 配置启动 `kit-api`，等待容器健康。服务器的 Git 工作区保留在原分支。数据库迁移仍按上面的发布说明独立执行。

服务器也可将脚本放在已有服务目录（如 `/opt/xh-api`）的 `docker-compose.yml` 和 `.env` 旁边。该目录没有 Git 工作区时，脚本从 GitHub 拉取代码，在 `.deploy-repo.git` 中维护独立工作区。服务目录下的 `backend/` 链接到该工作区的后端源码，每次部署更新到指定提交并从这里构建。服务器 Compose 文件的 `build` 可设为 `./backend`。此模式默认部署 `master`。执行 `./deploy.sh --sync-only master` 可单独更新源码。

`develop/1.1`、`release/1.1` 和 `fix/1.1` 的首个镜像标签分别为 `1.1.001.bata`、`1.1.001.release` 和 `1.1.001.fix`。`master` 和 `main` 使用分支名代替版本号，例如 `master.001.release`。序号按版本和后缀独立递增，记录在服务器仓库的 Git 目录中。已构建的序号即使启动失败也会保留。

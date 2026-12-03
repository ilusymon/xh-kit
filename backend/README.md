# 星禾小灶后端

在本目录运行 `go test ./...` 和 `go vet ./...`。Go 业务按领域组织在 `internal/`，路由装配入口为 `internal/router/router.go`。Go 测试代码 `*_test.go` 集中在 `tests/<module>/`，公共 API 的固定请求与响应样例位于 `tests/testdata/api/`。

## 配置与本地运行

服务默认读取环境变量，监听 `:8080`。仅在明确需要启动服务时运行以下命令。

```bash
go run ./cmd/app
```

本地使用环境文件时，从 `configs/.env.example` 复制到 `deployments/production/.env` 并填写实际值，然后显式传入路径。

```bash
go run ./cmd/app --env-file deployments/production/.env
```

也可用 `XH_ENV_FILE` 指定环境文件。已有进程环境变量优先于文件中的值。环境文件由本地或部署环境提供，并被 Git 和 Docker 构建上下文忽略。

需要外部 YAML 时，从 `configs/config.example.yaml` 准备配置，通过 `--config /absolute/path/config.yaml` 或 `XH_CONFIG_FILE` 指定。YAML 支持环境变量占位符，`${NAME}` 要求变量已设置，`${NAME:默认值}` 在变量未设置时使用默认值。明确指定的配置文件缺失会使启动失败。

监听地址按显式 `--addr`、环境变量 `XH_ADDR`、外部 YAML 的 `addr`、默认值 `:8080` 依次选择。`GET /healthz` 检查存活，`GET /readyz` 检查就绪。

`XH_MYSQL_DSN` 选择 `kit` 数据库，按 UTC 读写时间。留空可独立启动 HTTP 服务；配置后，每次应用启动都会先通过 golang-migrate 执行 `migrations/` 中尚未应用的 SQL，成功后才启动 HTTP 和后台任务。没有新版本时正常继续，迁移失败或版本为 dirty 时启动失败。sqlx 和 GORM 共享同一业务连接池，迁移使用临时连接以隔离多语句执行权限。命令与旧库接入说明见 [数据库设计](docs/数据库/数据库设计.md#5-安装与首版约定)。

微信使用 `WECHAT_APP_ID`、`WECHAT_APP_SECRET`，七牛使用 `QINIU_*`。升级至迁移 V5 后，已配置七牛及 MySQL 的服务自动回收超过 `XH_IMAGE_RETENTION` 的未引用对象，默认保留 24 小时。

### 控制台日志与异常排查

应用日志统一写到标准输出，避免 IDE 将标准错误流中的 INFO 也显示成红色。日志包含时间、级别和输出代码的文件行号；启动时记录环境、数据库迁移、连接池及后台任务状态，退出时记录 HTTP 关闭过程。业务请求记录路由模板、HTTP 状态、耗时和 `trace_id`，不记录请求头、查询参数或请求体。

默认 `XH_ENV=development` 使用可读文本，多行显示异常堆栈；`XH_ENV=production` 使用单行 JSON，堆栈保留在 `stack` 字段。`configs/.env.example` 面向生产部署，使用该文件进行本地调试时，在 IDE 运行配置中设置 `XH_ENV=development`；进程环境变量优先于环境文件。修改后需要重新运行应用。

500 响应记录 handler 返回错误时的堆栈，panic 记录触发现场的堆栈，启动失败记录退出现场的堆栈。Go 的普通 `error` 和 `%w` 包装不自动保存错误创建时的调用栈，handler 堆栈不能还原已经返回的 service/repo 调用。预期的 4xx 业务错误不打印堆栈，内部诊断不会返回给小程序；用响应中的 `trace_id` 关联服务日志。

## 容器与部署

生产环境文件位于 `deployments/production/`，Docker 构建上下文为本目录。在本目录通过发布脚本构建并启动，自动生成递增序号标签；数据库迁移随应用启动执行。Go 工具链最低版本为 1.23，生产镜像继续使用 Go 1.25 构建。

```bash
bash scripts/deploy.sh develop/1.1
```

Compose 通过 `env_file` 将同目录 `.env` 中的变量注入容器；部署脚本指定 `XH_ENV_FILE` 时，使用该文件。新增环境变量只需修改环境文件。Compose 使用外部网络 `umifox-net` 访问 `mysql8:3306` 和 `redis:6379`，默认发布端口为 8080，可用 `KIT_PORT` 覆盖。Docker 网络外直接运行 Go 时，需将 DSN 主机及端口改为可访问的 MySQL 地址。真实 YAML 可通过容器挂载，并给应用传入 `--config`。

Compose 的镜像由 `XH_IMAGE` 指定，未设置或为空时默认使用 `xh-kit-api:latest`。发布脚本会传入本次生成的完整序号镜像名；直接运行 Compose 时也可通过 `XH_IMAGE=xh-kit-api:1.1.001.bata` 指定已有镜像。

## 服务器发布脚本

在服务器的 Git 仓库中，将环境文件放在 `backend/deployments/production/.env`。从任意工作目录执行脚本。

```bash
bash /path/to/xh-kit/backend/scripts/deploy.sh develop/1.1
```

脚本从自身位置定位仓库，从 Gitee 镜像 `https://gitee.com/ilusymon/xh-kit.git` 拉取指定分支，使用临时检出的后端目录作为构建上下文，并通过所选环境的 Compose 配置启动 `kit`，等待容器健康。应用在监听端口前完成数据库迁移，迁移失败时容器启动失败，部署等待也不会成功。省略分支时使用当前分支。环境目录由 `XH_DEPLOY_ENV` 选择，默认 `production`，可用 `XH_ENV_FILE` 指定其他环境文件路径。

独立部署模式可将 `scripts/deploy.sh` 和 `deployments/production/docker-compose.yml` 复制到服务目录（如 `/opt/xh-api`），更新时同步替换这两个文件，环境文件放在同一目录的 `.env`。脚本同样从 Gitee 镜像拉取代码，在 `.deploy-repo.git` 中维护源码工作区，将服务目录中的 `backend/` 链接到该工作区的后端源码，并显式传给 Compose 作为 `XH_BUILD_CONTEXT`。独立模式默认使用 `master`，`bash deploy.sh --sync-only master` 可单独同步源码。

脚本需要 Bash、Git、tar、flock 和 Docker Compose，服务器无需额外安装 migrate CLI。启用数据库时，环境文件中的 `XH_MYSQL_DSN` 必须指定已创建的数据库，账号需有迁移所需的 DDL、存储过程、触发器和数据写入权限。`--sync-only` 仅同步源码，不启动应用或执行迁移。

SQL 文件随镜像发布，通过 `schema_migrations` 记录已执行版本。直接运行 `docker compose up` 或重启容器也会自动迁移，多实例启动由 golang-migrate 的数据库锁串行执行。迁移只向前执行，不自动回滚或清除 dirty。MySQL DDL 可能已部分提交，失败后需按数据库设计文档核对并修复；后续增量迁移需与其他仍在运行的旧实例兼容。已手工建表但没有版本表的旧库，须先完成一次基线登记。

需要单独执行迁移时，在 `backend/` 运行以下命令，不会启动 HTTP 服务，也不要求配置微信或图片存储。

```bash
go run ./cmd/app --migrate --env-file deployments/production/.env
```

迁移目录默认为当前工作目录中的 `migrations/`，可用 `--migrations-path /absolute/path` 覆盖。迁移复用应用配置加载及 `XH_MYSQL_DSN`，无需维护第二份连接信息。`go test ./...` 包含启动迁移与失败中止回归；完整 MySQL 迁移测试通过 `XH_TEST_DSN` 指定专用测试实例，账号需能创建和删除临时测试库，测试不会迁移该 DSN 原本指定的库。

`develop/1.1`、`release/1.1` 和 `fix/1.1` 的首个镜像标签分别为 `1.1.001.bata`、`1.1.001.release` 和 `1.1.001.fix`。`master` 和 `main` 使用分支名代替版本号，例如 `master.001.release`。序号按版本和后缀独立递增，记录在服务器仓库的 Git 目录中。已构建的序号即使启动失败也会保留。

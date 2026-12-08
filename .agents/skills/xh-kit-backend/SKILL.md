---
name: xh-kit-backend
description: 在星禾小灶 xh_kit 项目中开发、评审、测试或排查 Go 后端接口及 MySQL 访问时使用，按领域边界组织 handler、service、repo 和模型，落实 REST 契约、模块依赖及验证约定。
---

# 星禾小灶后端

下列路径相对于项目根目录。Go 模块位于 `backend/`，模块名为 `xh_kit/backend`。从 `backend/` 运行 Go 命令。开发或评审业务接口前，先读 `doc/需求单/R01-统一业务接口约定.md` 和对应业务需求。涉及表结构时，再读 `backend/docs/数据库/数据库设计.md` 及 `backend/migrations/`。

## 领域边界与工程结构

一个包对应一个可以独立演化的业务能力。各包包含自己的 HTTP 入口、业务流程、持久化和模型。当前目录如下。

```text
backend/
  cmd/app/                 启动、依赖装配及优雅退出
  tests/                   按模块集中组织 Go 测试代码
    testdata/              固定请求、响应及其他测试夹具
  internal/
    config/                配置加载和环境变量展开
    router/router.go       装配领域 handler、路由组、中间件和探针
    apperr/                业务哨兵错误和结构化错误类型
    api/                   公共请求、响应、校验、分页、请求标识和身份上下文
    session/               微信身份建档、会话签发及认证
      handler.go
      service.go
      repo.go
      session.go
    household/             家庭创建、成员、当前家庭选择和邀请
      handler.go
      service.go
      repo.go
      household.go
    photos/                上传授权、确认、存储适配及未引用图片回收
      handler.go
      service.go
      repo.go
      photo.go
    recipe/                家庭菜谱录入、搜索、详情换算、版本编辑、归档与个人收藏
      handler.go
      service.go
      repo.go
      recipe.go
    meal/                  家庭共享草稿、随机搭配、确认成餐、按日排程、待做餐改菜、手动完成快照、统计与餐后记录分享
      handler.go
      service.go
      repo.go
      completion_repo.go
      meal.go
    shopping/              单餐/多餐合并采购清单、人数调整、家庭常备、共享勾选、顺便带与采购分享
      handler.go
      service.go
      repo.go
      shopping.go
    idempotency/           按家庭隔离的写操作 request_id 幂等核对与重放
    database/              共享连接池和事务执行
    token/                 不透明凭据生成与摘要
```

- `handler.go` 负责路由注册、HTTP 输入绑定和类型/格式校验、从会话取身份、调用 service、把领域结果和错误映射到 R01 响应。
- `service.go` 负责业务校验、权限、状态转换和事务边界，以 `context.Context`、领域值和普通参数作为输入。repo 在同一事务连接内完成相关读写。
- `repo.go` 负责参数化 SQL、锁及持久化映射，复用已有连接池。模型放在以领域命名的文件中，字段按业务语义定义。
- 家庭成员、选择和邀请共享有效成员关系及家庭事务，归入 `household`。新能力按权限、状态和演化边界确定归属，包内代码增长后可按用例拆文件。
- 领域对外暴露装配入口及必要能力，包内实现优先使用未导出类型和方法。依赖方向为路由装配到领域 handler，再到 service 和 repo，基础设施供领域复用。跨领域协作通过公开能力或由调用方定义的小接口完成。
- 构造函数显式接收实际依赖。已有 sqlx、GORM 和存储适配可直接复用，接口在消费行为确定时按实际需求定义。

## 非 Go 文件的位置

后端文件归入 `backend/`，下表使用完整仓库路径。需求单位于 `doc/需求单/`。目录随实际资源创建。

| 资产 | 本仓库位置 | 约定 |
| --- | --- | --- |
| 接口描述 | `backend/api/` | 存放 OpenAPI、proto、JSON Schema。生成的 Go 代码归入 `backend/internal/` 对应包，生成目标与描述文件分别配置。 |
| 数据库迁移 | `backend/migrations/` | 使用递增数字前缀 `NNNNNN_说明.up.sql`。增量变更新增版本，已发布迁移作为历史记录保存。 |
| 配置样例 | `backend/configs/` | YAML 模板为 `config.example.yaml`，环境变量样例为 `.env.example`。实际值通过环境变量或外部文件提供，启动可通过 `--config`、`--env-file` 或对应的 `XH_CONFIG_FILE`、`XH_ENV_FILE` 显式选择文件。 |
| 环境部署文件 | `backend/deployments/<environment>/` | 当前环境为 `production`，目录中包含 Dockerfile 和 Compose 清单。Compose 构建上下文指向 `backend/`，通过 `XH_BUILD_CONTEXT` 可显式覆盖。环境文件 `.env` 由部署环境提供。 |
| 构建、生成和检查脚本 | `backend/scripts/` | 当前发布入口为 `deploy.sh`。从脚本位置定位仓库和后端目录，所需工具及配置明确声明，支持干净检出环境运行。 |
| Go 测试夹具 | `backend/tests/testdata/` | 公共 API 的固定请求与预期响应位于 `api/binding.json`、`api/responses.json`。测试显式读取夹具，Go 工具忽略该目录的包发现。 |
| 后端设计文档与决策记录 | `backend/docs/` | 数据库设计位于 `数据库/`。新增架构决策归入 `decisions/`，用日期及递增编号记录后续决策与取代关系。 |

Go 路由装配位于 `backend/internal/router/`，公共 HTTP 实现位于 `backend/internal/api/`。修改路径时同步核对 Go 导入、Docker COPY、Compose 相对路径、脚本取码范围和文档链接。

发布脚本使用 `XH_DEPLOY_ENV` 选择环境目录，默认 `production`，使用 `XH_ENV_FILE` 覆盖环境文件路径。仓库模式和服务器独立部署模式见 `backend/README.md`。

## Go 接口

- 接口由使用方在自己的包内定义，方法集表达调用方需要的行为。提供方维护具体实现，通过 Go 的隐式实现满足调用方契约，构造函数接收消费方定义的接口。
- 接口定义靠近消费它的代码。实现与使用方同包时，也由消费逻辑确定接口。跨包协作按调用方所需行为声明最小接口，导出范围取决于装配和调用需求。
- 每个接口围绕一个明确能力。方法数超过 3 个时，先检查是否有实际使用方需要全部方法。使用方只需要其中一部分时，按消费场景拆成更小的接口；确有完整需求时保留该方法集。
- 当前 `router.Pinger` 由就绪探针消费，只要求 `PingContext`。`photos.objectDeleter` 由回收流程消费，只要求 `Name` 和 `Delete`。`photos.Storage` 定义在图片 `service.go`，上传授权与确认流程共同使用 `Name`、`ReadURL`、`Authorize`、`Stat` 四个方法。

## 显式依赖注入

- 数据库、日志、HTTP 客户端、校验器及配置等运行时依赖由实例字段持有，通过构造函数或装配参数显式传入。包级定义用于常量、哨兵错误和只读编译规则，可变运行时状态由各实例管理。
- `cmd/app` 创建应用日志、HTTP 客户端及数据库连接池，配置并管理其生命周期。业务组件接收已装配的依赖，数据库和外部 HTTP 调用沿用调用方的 `context.Context`。
- `router.Business` 可显式接收 DB、Logger、HTTPClient 和图片存储。路由装配创建当前路由实例的公共校验器，并传给各领域 handler。便捷入口采用该次装配独有的默认实例。
- `api.NewValidator` 返回配置好的校验器，handler 将消费方的 `api.Validator` 传入 `api.BindJSON(c, &input, h.validator)`。校验规则在服务接收请求前完成注册，再在实例内复用。
- 微信换码入口消费自身定义的 `session.HTTPClient`，访问日志中间件和图片回收 worker 接收应用日志实例。测试通过构造参数传入 fake、测试数据库和缓冲日志，各测试持有自己的依赖。

## 错误语义与分层

- 业务哨兵错误和结构化错误类型统一定义在 `backend/internal/apperr`，领域与 HTTP 层共同复用。同一业务语义对应一个定义，领域返回该定义的错误。
- 业务分支通过 `errors.Is` 判断哨兵错误，通过 `errors.As` 提取结构化错误的字段。校验错误使用 `apperr.ValidationError{Field, Reason}`，Reason 为可公开提示。
- 为已有错误添加操作上下文时使用 `fmt.Errorf("操作: %w", err)` 保留错误链。底层错误在能够确定业务语义的 service 边界转换，例如 `sql.ErrNoRows` 根据当前操作转换为资源不存在、会话失效或邀请失效。错误文本用于诊断，控制流按错误身份或类型分支。
- HTTP 层通过 `api.FailError` 将语义错误映射为 R01 状态码、公开提示及字段详情。请求格式错误继续使用公共绑定与校验函数。当前字段错误为 HTTP 400，未知错误为 500，内部错误链仅用于诊断。
- 新增错误时同步核对 `apperr` 定义、`internal/api` 的错误映射及 R01 契约。回归测试覆盖多层 `%w` 包装后的识别、字段提取和公开响应。

## HTTP 与 REST 契约

- 路径以 `/api/v1` 开头，集合使用小写复数资源名词，资源 ID 放路径，筛选和分页放查询串。GET 查询、POST 创建、PUT 完整替换或设置单例子资源、PATCH 部分更新、DELETE 删除。家庭私有资源从 `/households/{household_id}` 进入。
- 会话使用 `POST /sessions` 与 `GET /sessions/current`。个人模式自动初始化专属厨房使用 `GET /personal/kitchen`。邀请使用 `POST /households/{household_id}/invites`、`GET /invites/{token}`，接受邀请使用 `POST /invites/{token}/memberships`。选择家庭、退出家庭、解散家庭和确认图片分别使用 `PUT /households/{household_id}/selection`、`DELETE /households/{household_id}/members/current`、`DELETE /households/{household_id}`、`PUT /images/{id}/completion`。家庭菜谱使用 `/households/{household_id}/recipes` 及 `/favorite-recipes`；共享点菜草稿使用 `/households/{household_id}/draft`（及 `/drafts/{draft_id}`），餐次安排、手动完成快照、统计与餐后记录卡使用 `/households/{household_id}/meals`、`/meals/{meal_id}/completion`、`/meals/{meal_id}/shares`、`/stats` 及 `/meal-shares/{token}`；采购清单、人数调整、常备、勾选、顺便带与采购分享使用 `/households/{household_id}/shopping`、`/shopping/checks`、`/draft/diners`、`/meals/diners`、`/meals/{meal_id}/diners`、`/pantry`、`/meals/{meal_id}/extras`、`/shopping-shares` 及 `/shopping-shares/{token}`。
- 原 `GET /session`、`POST /invites/preview`、`POST /invites/join` 作为 v1 兼容别名。新调用使用资源路径。变更已有路径、字段和语义时按 R01 处理兼容，并同步需求契约、请求/响应样例、服务端、小程序调用和受影响测试。
- 公共包 `internal/api` 提供 `BindJSON`、`PathID`、`PageBounds`、`CursorPage`、`OK`、`Created`、`Fail`、`FailError` 和 `Page`。绑定失败或调用 `Fail`、`FailError` 后立即返回。新增公共错误码时在 `response.go` 定义 HTTP 状态及公开提示，同步 R01。
- 用户身份来自认证会话。家庭 service 通过 `household.WithMember` 在同一事务中锁定有效成员，再按已校验的家庭 ID 访问资源。其他家庭资源领域复用这一公开权限入口及 `apperr.ErrForbidden`、`apperr.ErrNotFound`。本家路径下的外家资源返回 404，失效成员返回 403。创建家庭和接受邀请通过用户行锁串行化，重试沿用既有业务结果。
- ID 使用正十进制整数字符串，业务日期按上海时区解释，时间点返回 UTC，MySQL `DATETIME(6)` 按 UTC 写入。分页绑定查询范围并采用稳定排序。请求号去重、版本冲突和唯一结算遵守 R01。
- 所有数据库和外部服务调用传递请求上下文。业务请求默认 10 秒期限，日志记录请求标识、路由模板、状态及耗时，过滤令牌、微信凭据和敏感字段。

## 配置与运行入口

| 行为 | 入口和约定 |
| --- | --- |
| 配置、启动和退出 | `backend/cmd/app/` 管理服务及连接池生命周期，SIGINT/SIGTERM 后有 10 秒完成 HTTP 优雅关闭。监听地址按显式 `--addr`、`XH_ADDR`、外部 YAML `addr`、默认 `:8080` 依次选择。启动默认读取环境变量，显式选择 YAML 时才加载文件。 |
| 数据库 | `internal/database/database.go` 的 `Store.SQL` 和 `Store.ORM` 共享同一 database/sql 连接池。`database.InTx` 在提交成功后才交付结果。通过 `XH_MYSQL_DSN` 注入凭据，DSN 留空允许仅运行 HTTP；配置后启动时先通过 `database.Migrate` 执行待应用 SQL，成功后才监听 HTTP 和启动 worker。迁移使用临时连接，失败或 dirty 时应用退出。 |
| 探针 | `GET /healthz` 检查 HTTP 存活。`GET /readyz` 未配置数据库时返回 200，已配置时在请求上下文内用 2 秒超时探测，故障返回 503。沿用探针响应协议。 |
| 图片 | `internal/photos` 内维护七牛适配和回收 worker，`cmd/app` 负责生命周期。回收先持久化认领再删存储对象，数据库触发器保护并发引用。 |
| 打包和发布 | `backend/deployments/production/Dockerfile` 以 `backend/` 为上下文，编译时复制 `cmd/` 和 `internal/`，运行镜像包含 `migrations/`。数据库迁移随应用启动自动执行，`app --migrate` 可仅执行迁移后退出，`--migrations-path` 可覆盖 SQL 目录。目标为 MySQL 8.4。 |

设置 `XH_ENV=production` 启用 Logrus JSON 日志。配置和部署细节见 `backend/README.md`。仅在用户明确要求时启动本地预览或开发服务器。

## 测试文件与验证

- Go 测试代码统一放在 `backend/tests/<module>/`，以 `*_test.go` 命名，使用 `<module>_test` 包调用组件公开入口，由 `go test ./...` 自动发现执行。当前模块为 `api`、`app`、`config`、`database`、`household`、`logging`、`meal`、`photos`、`recipe`、`router`、`session`。
- 生产组件通过公开的配置加载、微信换码、存储构造及单批图片回收入口支持独立调用。集中测试通过这些入口或 HTTP handler 验证可观察行为，依赖由构造参数或调用参数传入。
- 固定请求、预期响应及其他数据夹具放在 `backend/tests/testdata/`，按能力分子目录，由测试代码加载。迁移夹具时核对迁移前后的用例数量，并让文件缺失或解析失败显式导致测试失败。
- 小程序的 JavaScript 测试位于 `miniprogram/tests/`，使用 Node 测试入口执行。

- 对改动的 Go 文件运行 `gofmt`，在 `backend/` 运行 `go test ./...` 和 `go vet ./...`。用 httptest 验证公共 HTTP 行为和路由装配。
- MySQL 集成测试使用迁移到最新版本的专用可丢弃测试库，通过 `XH_TEST_DSN` 指定。迁移测试在同一实例创建并删除独立临时库，账号需具备 CREATE/DROP DATABASE 权限。验证权限、回滚、重试和并发只产生一次业务效果。缺少测试库时，在交付中说明被跳过的验证。
- 涉及小程序调用时，在仓库根目录运行 `node --test miniprogram/tests/*.test.js`，按 R01 样例核对状态码、JSON 字段和客户端错误处理。

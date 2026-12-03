# 星禾小灶项目约定

## 开发环境

- 仅在用户明确要求时启动本地预览或开发服务器。
- Maven 命令使用 `D:\conf\settings.xml`，例如 `mvn -s D:\conf\settings.xml test`。

## 非 Go 文件

- 后端资源统一放在 `backend/` 下。接口描述放 `backend/api/`，生成的 Go 代码放 `backend/internal/` 对应包，Go 路由装配位于 `backend/internal/router/`。
- 数据库迁移位于 `backend/migrations/`，配置样例位于 `backend/configs/`，环境部署文件按 `backend/deployments/<environment>/` 组织，脚本放 `backend/scripts/`，测试夹具放 `backend/tests/testdata/`。Go 的 `*_test.go` 测试代码集中到 `backend/tests/<module>/`，通过公开入口测试，由 `go test ./...` 执行。
- 小程序的 JavaScript 测试集中到 `miniprogram/tests/`，使用 Node 测试入口执行，并在小程序打包配置中排除该目录。
- 后端设计与决策记录归入 `backend/docs/`，需求单位于 `doc/需求单/`。目录职责及路径联动要求见 [项目级后端 skill](.agents/skills/xh-kit-backend/SKILL.md)。

## Go 与小程序业务接口

- 开发或评审业务接口前先查 [R01 统一业务接口约定](doc/需求单/R01-统一业务接口约定.md) 和对应业务需求。新增或变更接口时，同步更新受影响的契约、请求和响应样例、Go 处理逻辑及小程序调用。公共字段、状态和错误码以 R01 为准。
- Go 业务 handler 统一调用 [api 响应函数](backend/internal/api/response.go) 的 `OK`、`Created`、`Fail`，语义错误使用 `FailError` 映射，分页数据用 `Page`。调用 `Fail`、`FailError` 后立即 `return`。新增公共错误码时，在同一处定义 HTTP 状态、公开提示，并同步 R01。
- Go 按领域边界划分模块，一个包对应一个可以独立演化的业务能力。`backend/internal/<domain>/` 包内维护 `handler.go`、`service.go`、`repo.go` 和领域模型。handler 负责 HTTP 绑定、校验和响应，service 负责权限、状态及事务，repo 负责参数化持久化访问。
- Go 接口由使用方按需定义，以最小方法集表达依赖行为。方法超过 3 个时，检查是否有实际使用方需要全部方法，按消费场景决定拆分。
- Go 运行时依赖通过构造函数和实例字段显式注入。数据库、日志、HTTP 客户端和校验器由装配入口创建及管理生命周期，测试注入独立实例或 fake。包级定义用于常量、哨兵错误和只读元数据。
- Go 业务错误统一定义在 `backend/internal/apperr`。使用 `errors.Is`、`errors.As` 按语义判断，使用 `%w` 包装已有错误以保留错误链。service 负责将底层错误转换为业务语义，HTTP 层通过 `api.FailError` 映射 R01 状态码、公开提示及字段详情。
- `backend/internal/router/router.go` 负责装配领域 handler、注册路由及探针。`backend/internal/api` 维护请求、响应、分页、身份上下文等公共 HTTP 能力。接口按 REST 风格使用资源名词与 HTTP 方法，路径以 `/api/v1` 开头。具体目录和扩展方式见 [项目级后端 skill](.agents/skills/xh-kit-backend/SKILL.md)。
- 数据库访问复用现有连接池。将请求上下文传到数据库和外部服务，支持超时、取消和日志关联。探针继续遵循现有协议。
- 在服务端校验输入类型、长度、范围、枚举和资源归属；查询参数化，动态排序字段用允许列表。用户身份取自会话，按有效成员关系及家庭范围访问私有资源。日志记录请求标识、路由、状态和耗时，过滤令牌、微信凭据及其他敏感数据。
- 客户端通过公共请求层附带会话、解析业务码和字段错误。ID 保留为字符串，日期按上海时区处理，分页沿用服务端游标。写入重试、多人编辑和结算分别遵守 R01 的请求号、版本及唯一结算规则。
- 提交 Go 接口改动前，对改动的 Go 文件运行 `gofmt`，在 `backend/` 执行 `go test ./...` 和 `go vet ./...`。涉及协议改动时，用 R01 样例核对 HTTP 状态、JSON 字段及客户端处理；涉及重试或并发时，验证同一操作只产生一次业务效果。

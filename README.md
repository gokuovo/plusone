# PlusOne

中文 | [English](README_EN.md)

PlusOne 是一个基于 Gin 和 GORM 的 Go Web 后端脚手架，提供配置加载、数据库访问、统一响应、日志、定时任务及优雅退出等基础能力。当前仓库主要用于展示清晰的 Handler / Service / Model 分层，内置的 `demo` 模块是可替换的开发示例，并非完整业务产品。

## 功能特性

- Gin HTTP 服务与清晰的分层结构
- MySQL + GORM 数据访问，以及独立、显式的数据库迁移
- 可选的 Redis 客户端与连接池
- 统一 JSON 响应、业务错误码和 HTTP 状态映射
- Request ID、访问日志、CORS 与 panic 恢复中间件
- 按自然日切分、按保留天数自动清理的结构化日志
- 使用标准五段式表达式的 Cron 定时任务
- SIGINT / SIGTERM 信号监听与优雅退出
- 健康检查及示例数据创建、查询接口

## 技术栈

| 组件 | 用途 |
| --- | --- |
| Go 1.25+ | 开发语言与运行环境 |
| Gin | HTTP 路由与请求处理 |
| GORM | ORM 与数据库迁移 |
| MySQL Driver | MySQL 连接驱动 |
| go-redis/v9 | 可选 Redis 客户端 |
| Viper | YAML 配置加载 |
| robfig/cron/v3 | 后台定时任务 |
| `log/slog` | 结构化日志 |

## 项目结构

```text
.
├── cmd/server/              # 服务入口与命令行参数
├── conf/                    # YAML 配置文件
├── internal/
│   ├── app/                 # 应用装配、生命周期、数据库与迁移
│   │   ├── app.go           # 应用依赖装配、运行生命周期与资源释放
│   │   ├── database.go      # MySQL、Redis 初始化、连通性检查与关闭
│   │   ├── migrate.go       # 独立执行数据库结构迁移
│   │   └── modules.go       # Model、Service、Handler 与 Router 依赖装配
│   ├── common/
│   │   ├── apperror/        # 业务错误及错误码
│   │   ├── logger/          # 按日日志与保留期清理
│   │   ├── response/        # 统一 HTTP 响应
│   │   └── util/            # 通用工具
│   ├── config/              # 配置结构、加载与校验
│   ├── cron/                # 定时任务管理与示例任务
│   ├── handler/             # HTTP 参数解析与响应
│   ├── middleware/          # Request ID、日志、恢复与 CORS
│   ├── model/               # GORM 模型及数据访问
│   ├── router/              # Gin 路由注册
│   └── service/             # 业务逻辑
├── web/                     # 独立前端项目预留目录
├── bin/                     # 构建产物预留目录
├── sbin/                    # 服务启动、停止与重启脚本
└── scripts/                 # 构建与项目重命名脚本
```

`bin/` 和 `web/` 是构建产物与独立前端项目的预留目录；`sbin/` 提供服务启停脚本，`scripts/` 提供构建与项目重命名脚本。

## 快速开始

### 1. 准备环境

- Go 1.25 或更高版本
- 一个可访问的 MySQL 实例
- Redis（可选，默认关闭）

下载 Go 依赖：

```bash
go mod download
```

### 2. 创建数据库

迁移程序会创建或更新数据表，但不会创建数据库。先在 MySQL 中创建与配置一致的数据库：

```sql
CREATE DATABASE IF NOT EXISTS plusone
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_bin;
```

随后修改 [`conf/config.yaml`](conf/config.yaml) 中的 MySQL 地址、用户名和密码。示例配置中的密码仅用于本地演示，生产环境必须替换并妥善保护配置文件。

### 3. 执行迁移

```bash
go run ./cmd/server -migrate
```

迁移当前会创建或更新 `demos` 表。服务启动时不会自动迁移数据库。

### 4. 启动服务

```bash
go run ./cmd/server
```

默认监听 `http://localhost:8323`。启动时会检查 MySQL 连通性；启用 Redis 后也会在启动阶段检查 Redis 连通性。

程序未指定配置路径时，会从当前工作目录逐级向上查找 `conf/config.yaml`。也可以显式指定配置文件：

```bash
go run ./cmd/server -c ./conf/config.yaml
# -config 与 -c 等价
```

### 5. 验证服务

```bash
curl http://localhost:8323/api/health
```

示例响应：

```json
{
  "code": 0,
  "message": "ok",
  "data": {
    "name": "plusone",
    "status": "ok",
    "started_at": "2026-07-22T23:00:00+08:00"
  },
  "request_id": "8b1efef0-4d84-4e76-a4ab-9d31a3f71d65"
}
```

## API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/health` | 获取应用名称、状态和启动时间 |
| `POST` | `/api/demo` | 创建示例记录，`name` 必填且最长 64 个字符 |
| `GET` | `/api/demo/:id` | 按正整数 ID 查询示例记录 |

创建一条示例记录：

```bash
curl -X POST http://localhost:8323/api/demo \
  -H "Content-Type: application/json" \
  -d '{"name":"first demo"}'
```

成功后可使用返回的 ID 查询：

```bash
curl http://localhost:8323/api/demo/1
```

所有接口都使用以下响应外壳：

```json
{
  "code": 0,
  "message": "ok",
  "data": {},
  "request_id": "..."
}
```

客户端可以通过 `X-Request-ID` 请求头传入链路标识；未传入时服务会自动生成。该标识会同时写入响应头、响应体和访问日志，便于排查问题。

内置业务错误码采用五位数字：`40000`、`40100`、`40300`、`40400`、`40500`、`40900`、`50000` 和 `50300`，并分别映射到对应的 HTTP 状态码。

## 配置说明

配置入口为 [`conf/config.yaml`](conf/config.yaml)：

当前配置直接从 YAML 文件读取，尚未提供环境变量覆盖机制。不同环境建议使用独立配置文件，并通过 `-c` / `-config` 选择。

| 配置段 | 说明 |
| --- | --- |
| `app` | 应用名称、Gin 模式和监听端口 |
| `server` | HTTP 读取、写入及空闲超时 |
| `log` | 日志目录、级别、控制台输出、源码位置和保留天数 |
| `mysql` | MySQL 地址、凭据、驱动参数及连接池 |
| `redis` | Redis 开关、地址、认证、逻辑库及连接池 |
| `cors` | 允许的浏览器来源及凭证策略 |
| `cron` | 各定时任务的启用状态和五段式表达式 |

相对日志目录会基于项目目录解析，默认写入 `logs/plusone-YYYY-MM-DD.log`。`log.retention_days` 为 `0` 时关闭自动清理。

Redis 默认通过 `redis.enabled: false` 关闭。启用前请填写有效的连接信息。前端开发服务器的 origin 也需要加入 `cors.allowed_origins`；该列表不接受路径或通配符。

## 构建与检查

```bash
# 编译检查；当前仓库尚未包含测试用例
go test ./...

# 静态检查
go vet ./...

# 构建 Linux/macOS 可执行文件
go build -o bin/plusone ./cmd/server

# Windows
go build -o bin/plusone.exe ./cmd/server
```

构建后的程序支持与 `go run` 相同的参数：

```text
-c, -config <path>  指定配置文件
-migrate            执行数据库迁移后退出
```

## 扩展开发

新增业务模块时，可以沿用示例模块的依赖方向：

```text
router → handler → service → model → MySQL
```

1. 在 `internal/model` 定义模型和数据访问，并将新模型加入 `AutoMigrate`。
2. 在 `internal/service` 编写业务规则。
3. 在 `internal/handler` 处理 HTTP 输入输出。
4. 在 `internal/router` 注册路由，并在 `internal/app/modules.go` 完成依赖装配。

新增定时任务时，在 `internal/cron` 注册任务，并在配置文件的 `cron` 段加入同名配置。

## 前端与部署

当前 Go 服务只提供 JSON API，不托管 HTML 或静态资源，根路径 `/` 会返回 JSON 404。`web/` 仅用于预留独立前端项目；前端需要自行开发、构建和部署。

生产环境可通过 CDN 或静态站点服务部署前端，并由 Nginx/API 网关将 `/api` 反向代理到本服务。部署时还应注意：

- 将 `app.mode` 设置为 `release`，保持 `mysql.log_sql: false`，并限制配置文件访问权限。
- 服务默认监听所有网络接口上的 `app.port`，应配合防火墙或网关控制访问范围。
- 日志目录会自动创建，运行用户需要拥有对应目录的写权限。
- 收到 SIGINT 或 SIGTERM 后，服务会在最长 15 秒内等待 HTTP 请求和定时任务退出。

当前示例接口没有登录鉴权，也没有列表、更新或删除能力；仓库也未提供 Docker、CI、systemd、Nginx 或打包配置，接入真实业务前应按实际环境补充。

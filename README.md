# 离线培训资料包中心

这是一个完全离线可运行的培训资料包分发与空间治理示例。Go 后端用 Gin 提供 `/api/v1`，默认使用并发安全的内存适配器；生产部署可以把同一仓储接口替换为 PostgreSQL/pgx 实现。前端位于 `web/`，不依赖 CDN。

## 目录职责

- `cmd/server`：进程入口、优雅停机。
- `internal/domain`：资料包、版本、领取、配额和清理状态机。
- `internal/application`：组合服务和幂等边界。
- `internal/repository`：内存事务仓储，模拟 PostgreSQL 的唯一约束和乐观版本。
- `internal/service`：制作发布、领取校验、空间清理、审计服务。
- `internal/transport/http`：Gin 路由与统一错误响应。
- `internal/middleware`：request_id、恢复、安全响应头和本地 token。
- `internal/platform`：Viper 配置、Zap 日志、pgx 连接工厂和种子数据。
- `migrations`、`api/openapi`：数据库迁移与 API 契约。
- `web`：Vue 3 + TypeScript + Pinia 的离线管理台静态骨架。

## 启动与测试

```bash
go test ./...
go test -race ./...
go vet ./...
go run ./cmd/server
```

启动后访问 `GET /healthz`、`GET /readyz`。演示账号 `admin@example.test`，本地 token 可直接使用 `X-User-ID: admin`。资料包生命周期为草稿→待审批→已发布→已撤回/已过期；只有已发布且未超过保留期限的版本可以领取。清理是两阶段操作：先生成预览，再带预览令牌确认，确认后保留可恢复元数据。

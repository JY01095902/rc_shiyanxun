# rc_shiyanxun — API 通知投递服务

一个内部服务，接收业务系统提交的外部 HTTP 通知请求，并异步、可靠地投递到目标地址。

---

## 问题理解

多个业务系统在关键事件发生时需要通知外部供应商。核心约束是：

- 业务系统**不关心投递结果**，只要求通知最终被送达
- 不同供应商的 URL 和 Body 格式各不相同
- 外部 API 可能临时不可用，需要重试

这本质上是一个**异步可靠 HTTP 转发器**，核心挑战是解耦与可靠性，不是功能复杂性。

---

## 架构

```
业务系统
  │
  │  POST /notifications
  ▼
┌─────────────────────────────────┐
│  API Handler                    │  接收请求，返回 202
├─────────────────────────────────┤
│  NotificationUseCase            │  持久化 + 起 goroutine 投递
├─────────────────────────────────┤
│  NotificationRepository (接口)  │  持久化抽象
├─────────────────────────────────┤
│  infra（Repository 实现）       │  in-memory（默认）或 MongoDB
└─────────────────────────────────┘
  │
  │  HTTP POST（指数退避重试）
  ▼
外部供应商 API
```

**目录结构：**

```
domain/       — 核心实体与状态流转（Notification、Repository 接口）
usecase/      — 业务逻辑（Submit、RecoverPending、投递与重试）
api/          — HTTP Handler（Fiber v3）
infra/        — Repository 实现（in-memory 和 MongoDB）
main.go       — 组装与启动
```

---

## API

### 提交通知

```
POST /notifications
Content-Type: application/json

{
  "url": "https://vendor.example.com/webhook",
  "payload": { ...任意 JSON... }
}
```

响应：`202 Accepted`
```json
{ "id": "uuid" }
```

`payload` 原封不动转发给 vendor，服务不做任何字段解析或映射。

### 查询投递状态

```
GET /notifications/:id
```

响应：
```json
{
  "id": "uuid",
  "url": "https://vendor.example.com/webhook",
  "status": "pending | delivering | done | dead",
  "attempt_count": 2,
  "last_error": "vendor returned status 503",
  "next_retry_at": "2026-04-01T12:00:00Z",
  "created_at": "2026-04-01T11:59:00Z"
}
```

### 手动重试

用于人工介入：先通过查询接口确认根因，修复后触发重试。只有 `status=dead` 的通知可以重试。

```
POST /notifications/:id/retry
```

响应：`202 Accepted`

---

## 设计说明

### 1. 系统边界

**选择解决的问题：**
- 异步接收并持久化通知请求，业务系统只需提交，无需等待结果
- 指数退避自动重试，保证最终投递
- 进程崩溃后启动恢复，不丢失 pending 中的通知
- 失败超限后告警，支持人工介入
- 提供投递状态查询接口，方便排查问题

**明确不解决的问题：**

| 问题 | 原因 |
|------|------|
| 幂等 / 去重 | 外部供应商的责任；服务侧去重需要全局 ID 协议，引入业务耦合 |
| Vendor 凭据管理（Header Token） | 由调用方在 payload 中处理，或未来引入 Vendor 配置层；MVP 不需要 |
| 调用方认证 | 服务部署在内网，无对外接口，风险可控；后续可加 API Key |
| 供应商级限流 | 客户端限流需要知道每个供应商的速率上限，必须引入 Vendor 配置层；当前架构不感知 Vendor，没有合适的挂载点 |

### 2. 可靠性与失败处理

**投递语义：At-least-once（至少一次）**

服务保证通知最终被投递，但重试场景下可能重复发送。重复处理的责任在外部供应商：供应商 API 应自行实现幂等（如按业务 ID 去重）。服务侧若要实现 exactly-once，需要在投递成功的瞬间原子性地标记"已投递且不再重试"，而网络层面无法区分"已送达但响应丢失"和"未送达"，这个问题在分布式系统中没有低成本的解法。

**外部系统失败或长期不可用的处理策略：**

失败分两种场景：

- **短暂失败**（网络抖动、临时 5xx）：指数退避自动重试。等待时间 = `baseInterval × 2^attempt_count`，baseInterval = 10s，最大重试 5 次。失败序列示例：10s → 20s → 40s → 80s → dead。
- **长期不可用**（供应商宕机数小时、数据/配置错误）：5 次重试耗尽后标记为 `dead`，触发告警，由人工排查根因。确认恢复后直接在 DB 将记录重置为 `pending`，服务启动恢复机制会自动重新投递。

不提供自动重新入队：根因未确认前重新入队只会制造无效重试。

### 3. 取舍与演进

**关于开源中间件与基础设施：**

持久化使用 **MongoDB**，选型原因：
- 需求不稳定，通知字段可能频繁变动，文档模型无需 migration 即可适应
- Vendor 的参数多样化，`payload` 本身是任意 JSON，文档模型天然契合，无需预定义 schema
- 操作都是单文档级别（Save、FindByID、Update），不需要关系型数据库的 JOIN 或事务
- 不使用 MongoDB 的替代方案是 PostgreSQL + JSONB 字段，同样能存储任意 JSON，但需要预先建表，变更成本更高

没有引入消息队列（如 Kafka、RabbitMQ）或调度框架：可靠投递通常会联想到 MQ，但引入 MQ 意味着额外的部署依赖和运维成本。本项目用 goroutine + MongoDB 实现了同等的异步投递和持久化，进程崩溃通过启动恢复兜底。当并发量增长到 goroutine 不可控时，再引入 MQ 是自然的演进路径。

**主动识别并控制的复杂度：**

设计过程中识别到以下几处容易失控的复杂度，主动选择不引入：

- **Vendor 抽象**：引入 Vendor 实体意味着服务需要管理字段映射规则，职责扩散。明确边界：业务侧按 Vendor 文档组装 payload，服务只转发。
- **消息队列**：可靠投递容易联想到 MQ，但 goroutine + DB 已满足需求，不引入额外部署依赖。
- **接口过度抽象**：AI 生成的代码为 `*http.Client` 定义了 `HTTPClient` 接口，`MarkFailed` 方法混入了重试配置和退避计算逻辑。两处均被识别并修正：直接用 `*http.Client`，domain 方法只记录失败状态，重试策略移到 use case 层显式控制。

**AI 建议中认为"过度"而未采纳的设计：**

- **Vendor 动态配置（DB + 管理 API）**：当前场景配置与运维同责、供应商变更频率低，动态配置引入的复杂度高于收益。
- **自动重新入队**：dead 后自动重新入队，根因未确认时只会制造无效重试。改为由人工确认后通过 `POST /notifications/:id/retry` 显式触发。
- **HTTPClient 接口抽象**：`*http.Client` 直接使用即可，为不需要替换的依赖抽象接口是过度设计。

**未来流量或复杂度增长时的演进方向：**

| 触发条件 | 演进方向 |
|---------|---------|
| 上生产前 | 在 `main.go` 将 `MemoryNotificationRepository` 替换为 `MongoNotificationRepository`，接口不变，其余代码无需修改 |
| 并发通知量大，goroutine 数量不可控 | 引入 worker pool 限制并发数，防止资源耗尽 |
| 需要量化系统健康状态 | 接入 metrics（投递成功率、延迟分布、dead count），作为告警和扩容依据 |
| 多个业务系统需要隔离（互不影响投递速率或优先级） | 在 `Notification` 上增加 `source` 字段，按来源隔离队列或限速 |
| 告警需要触达具体人员 | 实现新的 `Alerter`（Slack、PagerDuty 等），`main.go` 换注入点即可 |

---

## 运行

```bash
go run main.go
# 服务启动在 :8080
```

> 当前使用 in-memory 存储，进程重启后数据会丢失。切换 MongoDB 只需在 `main.go` 将 `infra.NewMemoryNotificationRepository()` 替换为 `infra.NewMongoNotificationRepository(ctx, "mongodb://localhost:27017")`。

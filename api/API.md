# API 文档

Base URL: `http://localhost:8080`

---

## POST /notifications

提交一条通知，服务异步投递到目标地址。

**Request**

```
POST /notifications
Content-Type: application/json
```

```json
{
  "url": "https://httpbin.org/post",
  "payload": {
    "event": "user.registered",
    "user_id": "12345"
  }
}
```

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `url` | string | ✅ | 目标 Vendor 地址 |
| `payload` | object | ✅ | 原封不动转发给 Vendor 的 JSON 内容 |

**Response `202 Accepted`**

```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000"
}
```

**错误响应**

```
400 Bad Request  — url 或 payload 缺失
500 Internal Server Error  — 持久化失败
```

---

## GET /notifications/:id

查询通知的投递状态。

**Request**

```
GET /notifications/550e8400-e29b-41d4-a716-446655440000
```

**Response `200 OK`**

```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "url": "https://httpbin.org/post",
  "status": "done",
  "attempt_count": 1,
  "last_error": "",
  "next_retry_at": "2026-04-01T12:00:00Z",
  "created_at": "2026-04-01T11:59:00Z"
}
```

| 字段 | 说明 |
|------|------|
| `status` | `pending` / `delivering` / `done` / `dead` |
| `attempt_count` | 已尝试次数 |
| `last_error` | 最后一次失败原因，成功时为空 |
| `next_retry_at` | 下次重试时间，仅 `pending` 状态有意义 |

**错误响应**

```
404 Not Found  — 通知不存在
```

---

## POST /notifications/:id/retry

将 `dead` 状态的通知重新投递。用于人工介入：先通过查询接口确认根因，修复后触发重试。

**Request**

```
POST /notifications/550e8400-e29b-41d4-a716-446655440000/retry
```

**Response `202 Accepted`** — 重新投递已触发

**错误响应**

```
404 Not Found   — 通知不存在
409 Conflict    — 通知状态不是 dead，无法重试
```

---

## 测试用例

### 1. 正常投递

```
POST /notifications
Content-Type: application/json

{
  "url": "https://httpbin.org/post",
  "payload": {
    "event": "user.registered",
    "user_id": "12345"
  }
}
```

预期：`202` + 返回 `id`。复制 `id` 用于后续查询。

---

### 2. 查询投递状态

```
GET /notifications/{上一步返回的 id}
```

预期：`200`，`status` 为 `done`（投递成功）或 `pending`（仍在重试中）。

---

### 3. 投递失败场景（触发重试）

```
POST /notifications
Content-Type: application/json

{
  "url": "https://httpbin.org/status/503",
  "payload": { "event": "test" }
}
```

预期：`202`。多次查询状态可观察到 `attempt_count` 递增，最终进入 `dead`。

---

### 4. 手动重试

先执行用例 3 等通知进入 `dead`，再：

```
POST /notifications/{id}/retry
```

预期：`202`。再次查询状态，`attempt_count` 重新递增。

---

### 5. 参数缺失

```
POST /notifications
Content-Type: application/json

{ "url": "https://httpbin.org/post" }
```

预期：`400 Bad Request`。

---

### 6. 查询不存在的通知

```
GET /notifications/nonexistent-id
```

预期：`404 Not Found`。

---

### 7. 对非 dead 通知执行 retry

```
POST /notifications/{pending 状态的 id}/retry
```

预期：`409 Conflict`。

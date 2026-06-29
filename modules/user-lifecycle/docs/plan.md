# User Lifecycle — 实现规划 & 编码指导

## 数据库表

```sql
-- 用户基础信息
CREATE TABLE users (
    id TEXT PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    username TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',  -- pending | active | suspended | deleted
    suspension_type TEXT,                     -- temporary | permanent
    suspension_until DATETIME,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

-- 注销申请记录
CREATE TABLE deletion_requests (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id),
    workflow_run_id TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',   -- pending | confirmed | canceled | completed
    reason TEXT,
    confirmed_at DATETIME,
    scheduled_purge_at DATETIME,
    created_at DATETIME NOT NULL
);

-- 封禁记录
CREATE TABLE suspension_records (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id),
    workflow_run_id TEXT NOT NULL,
    reason TEXT NOT NULL,
    evidence_snapshot TEXT,                   -- JSON 快照
    suspension_type TEXT NOT NULL,            -- temporary | permanent
    suspended_until DATETIME,
    lifted_at DATETIME,
    created_at DATETIME NOT NULL
);
```

---

## Go 包结构

```
internal/
└── modules/
    └── user_lifecycle/
        ├── handler.go          HTTP 处理器（注册到 chi router）
        ├── repository.go       users / deletion_requests / suspension_records 的 CRUD
        ├── executor/
        │   ├── create_profile.go      Executor: 创建用户记录
        │   ├── send_email.go          Executor: 发验证/通知邮件（HTTP executor 封装）
        │   ├── await_verification.go  Executor: 轮询验证状态（带超时）
        │   ├── init_credit.go         Executor: 调用 credits 模块 API 初始化账户
        │   ├── freeze_account.go      Executor: 更新 users.status
        │   ├── archive_data.go        Executor: 归档用户数据
        │   └── purge_data.go          Executor: 清空敏感字段
        └── workflow/
            ├── activation.json        workflow 定义（注册到 DurableFlow）
            ├── deletion.json
            ├── suspension.json
            └── reinstatement.json
```

---

## Executor 实现模式

每个 Executor 实现 `executor.Executor` 接口：

```go
// internal/modules/user_lifecycle/executor/freeze_account.go

type FreezeAccountExecutor struct {
    repo UserRepository
}

func (e *FreezeAccountExecutor) Execute(
    ctx context.Context,
    step model.WorkflowStep,
    attempt int,
) executor.ExecutionResult {
    var cfg struct {
        UserID string `json:"userId"`
    }
    if err := json.Unmarshal([]byte(step.ConfigJSON), &cfg); err != nil {
        return executor.ExecutionResult{Success: false, Error: err.Error()}
    }

    if err := e.repo.UpdateStatus(ctx, cfg.UserID, "suspended"); err != nil {
        return executor.ExecutionResult{Success: false, Error: err.Error()}
    }
    return executor.ExecutionResult{Success: true, Output: "account frozen"}
}
```

在 `main.go` 中注册：

```go
registry.Register("freeze-account", &user_lifecycle_executor.FreezeAccountExecutor{repo: userRepo})
```

---

## Workflow 定义示例

`workflow/activation.json`（通过 `POST /api/workflows` 注册到引擎）：

```json
{
  "name": "user-activation",
  "description": "新用户激活全流程",
  "steps": [
    {
      "name": "create-profile",
      "type": "create-user-profile",
      "timeoutSeconds": 10,
      "maxAttempts": 3,
      "backoffSeconds": 5
    },
    {
      "name": "send-verify-email",
      "type": "send-email",
      "timeoutSeconds": 15,
      "maxAttempts": 3,
      "backoffSeconds": 10,
      "config": { "template": "email-verification" }
    },
    {
      "name": "await-verification",
      "type": "await-email-verification",
      "timeoutSeconds": 86400,
      "maxAttempts": 2,
      "backoffSeconds": 86400,
      "config": { "pollIntervalSeconds": 30 }
    },
    {
      "name": "init-credit-account",
      "type": "init-credit-account",
      "timeoutSeconds": 10,
      "maxAttempts": 5,
      "backoffSeconds": 30
    },
    {
      "name": "grant-welcome-credits",
      "type": "grant-credits",
      "timeoutSeconds": 10,
      "maxAttempts": 3,
      "backoffSeconds": 30,
      "config": { "amount": 100, "reason": "welcome_bonus" }
    },
    {
      "name": "send-welcome-notify",
      "type": "send-notification",
      "timeoutSeconds": 10,
      "maxAttempts": 2,
      "backoffSeconds": 5,
      "config": { "template": "welcome-message" }
    }
  ]
}
```

---

## 实现里程碑

**M1 — 数据层**
- [ ] 创建 `users`、`deletion_requests`、`suspension_records` 表（追加到 migration.go）
- [ ] 实现 `UserRepository` CRUD

**M2 — Executor 实现**
- [ ] `FreezeAccountExecutor`、`RestoreAccountExecutor`（最简单，先实现）
- [ ] `SendEmailExecutor`（封装 HTTP 请求到邮件服务）
- [ ] `AwaitVerificationExecutor`（轮询数据库字段，有超时）
- [ ] `InitCreditAccountExecutor`（调用 credits 模块 REST API）

**M3 — Workflow 注册**
- [ ] 编写 4 个 workflow JSON 定义
- [ ] 在服务启动时通过 `POST /api/workflows` 自动注册（idempotent）

**M4 — HTTP Handler**
- [ ] 实现 `/modules/user-lifecycle/*` 路由
- [ ] 在 main.go 中挂载

**M5 — 测试**
- [ ] `activation` E2E 测试（mock executor）
- [ ] `deletion` 流程测试（含 7 天等待的 mock）
- [ ] `suspension` + `reinstatement` 测试

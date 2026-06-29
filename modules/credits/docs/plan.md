# Credits — 实现规划 & 编码指导

## 数据库表

```sql
-- 用户积分账户（余额）
CREATE TABLE credit_accounts (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL UNIQUE,
    balance INTEGER NOT NULL DEFAULT 0,    -- 当前可用余额
    total_earned INTEGER NOT NULL DEFAULT 0,
    total_spent INTEGER NOT NULL DEFAULT 0,
    chat_quota INTEGER NOT NULL DEFAULT 0, -- 当月对话额度剩余（-1=无限）
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

-- 账变流水（每次变动一条记录）
CREATE TABLE credit_transactions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    type TEXT NOT NULL,                    -- 见上方账变类型列表
    amount INTEGER NOT NULL,               -- 正数=收入，负数=支出
    balance_after INTEGER NOT NULL,        -- 变动后余额快照
    source_id TEXT,                        -- 关联的 order_id / workflow_run_id
    idempotency_key TEXT UNIQUE,           -- 防重 key
    note TEXT,
    expires_at DATETIME,                   -- 该笔积分的过期时间（仅收入有效）
    created_at DATETIME NOT NULL
);

-- 积分充值包定义
CREATE TABLE credit_packages (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    price_cents INTEGER NOT NULL,
    credits INTEGER NOT NULL,
    bonus_credits INTEGER NOT NULL DEFAULT 0,
    valid_days INTEGER NOT NULL DEFAULT 365,
    is_active INTEGER NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL
);

-- 充值订单
CREATE TABLE credit_recharge_orders (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    package_id TEXT NOT NULL REFERENCES credit_packages(id),
    workflow_run_id TEXT NOT NULL,
    amount_cents INTEGER NOT NULL,
    credits_granted INTEGER NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending', -- pending | paid | credited | refunded
    refund_eligible_until DATETIME,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);
```

---

## Go 包结构

```
internal/
└── modules/
    └── credits/
        ├── handler.go
        ├── repository.go
        ├── credit_service.go       原子性的 Deduct/Grant 方法（带行锁）
        └── executor/
            ├── validate_recharge.go
            ├── create_recharge_order.go
            ├── await_payment.go
            ├── credit_account.go       原子写账变 + 更新余额
            ├── deduct_credits.go       原子扣减（余额不足返回 error）
            ├── check_idempotency.go    查询 idempotency_key 是否存在
            ├── scan_expiring.go        扫描即将过期记录
            ├── execute_expiry.go       批量清零
            └── reset_quota.go          重置 chat_quota
```

---

## 积分原子操作（核心）

积分增减必须是原子操作，防止并发导致余额错误。SQLite 单写串行，通过 transaction + SELECT 余额 + UPDATE 实现：

```go
// credit_service.go
func (s *CreditService) Grant(ctx context.Context, req GrantRequest) error {
    tx, err := s.db.BeginTx(ctx, nil)
    if err != nil {
        return err
    }
    defer tx.Rollback()

    // 检查幂等
    var count int
    tx.QueryRowContext(ctx,
        "SELECT COUNT(*) FROM credit_transactions WHERE idempotency_key = ?",
        req.IdempotencyKey,
    ).Scan(&count)
    if count > 0 {
        return nil // 已处理，直接返回
    }

    // 获取当前余额
    var balance int
    tx.QueryRowContext(ctx,
        "SELECT balance FROM credit_accounts WHERE user_id = ?", req.UserID,
    ).Scan(&balance)

    newBalance := balance + req.Amount

    // 写账变记录
    tx.ExecContext(ctx, `
        INSERT INTO credit_transactions (id, user_id, type, amount, balance_after, 
            source_id, idempotency_key, expires_at, created_at)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
        uuid.New().String(), req.UserID, req.Type, req.Amount, newBalance,
        req.SourceID, req.IdempotencyKey, req.ExpiresAt, time.Now(),
    )

    // 更新余额
    tx.ExecContext(ctx,
        "UPDATE credit_accounts SET balance = ?, updated_at = ? WHERE user_id = ?",
        newBalance, time.Now(), req.UserID,
    )

    return tx.Commit()
}
```

---

## 对外接口（供其他模块调用）

```go
// 其他模块通过 HTTP 调用，不直接依赖包
// POST /modules/credits/grant
// {
//   "userId": "xxx",
//   "amount": 100,
//   "type": "task_reward",
//   "sourceId": "task-run-id-xxx",
//   "idempotencyKey": "task-reward-task-run-id-xxx"
// }
```

---

## 实现里程碑

**M1 — 数据层**
- [ ] 创建 4 张表，插入默认积分包数据
- [ ] 实现 `CreditService.Grant` 和 `CreditService.Deduct`（含幂等和事务）

**M2 — 充值 Workflow**
- [ ] `CreateRechargeOrderExecutor`
- [ ] `AwaitPaymentExecutor`（复用 membership 模块的 mock 支付）
- [ ] `CreditAccountExecutor`（调用 CreditService.Grant）
- [ ] `credit-recharge` workflow 注册

**M3 — 退款 Workflow**
- [ ] `ValidateRefundEligibilityExecutor`（7 天窗口 + 未消耗比例计算）
- [ ] `ProcessPaymentRefundExecutor`（mock 退款）
- [ ] `credit-refund` workflow 注册

**M4 — 过期 & 重置**
- [ ] `ScanExpiringCreditsExecutor`（查询 credit_transactions.expires_at）
- [ ] `ExecuteExpiryExecutor`（批量写 expiry 账变）
- [ ] `ResetQuotaExecutor`（按 user_subscriptions.plan_id 更新 chat_quota）

**M5 — HTTP Handler**
- [ ] `/modules/credits/*` 路由
- [ ] `POST /modules/credits/grant` 内部接口（无鉴权，仅限内网调用）

**M6 — 测试**
- [ ] 并发 Grant 幂等测试（同一 idempotencyKey 多次调用只生效一次）
- [ ] Deduct 余额不足返回 error 测试
- [ ] 过期清零 E2E 测试

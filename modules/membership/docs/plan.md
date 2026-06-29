# Membership — 实现规划 & 编码指导

## 数据库表

```sql
-- 套餐定义
CREATE TABLE membership_plans (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    level INTEGER NOT NULL UNIQUE,        -- 0=Free, 1=Standard, 2=Pro
    price_cents INTEGER NOT NULL DEFAULT 0,
    monthly_credits INTEGER NOT NULL DEFAULT 0,
    monthly_chat_quota INTEGER NOT NULL DEFAULT -1,  -- -1 = unlimited
    features_json TEXT,                   -- JSON 数组，功能标识
    is_active INTEGER NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL
);

-- 用户订阅记录
CREATE TABLE user_subscriptions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL UNIQUE,
    plan_id TEXT NOT NULL REFERENCES membership_plans(id),
    status TEXT NOT NULL DEFAULT 'active', -- active | canceled | expired | suspended
    current_period_start DATETIME NOT NULL,
    current_period_end DATETIME NOT NULL,
    cancel_at_period_end INTEGER NOT NULL DEFAULT 0,
    workflow_run_id TEXT,                  -- 最近一次操作的 run_id
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

-- 支付订单
CREATE TABLE payment_orders (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    subscription_id TEXT REFERENCES user_subscriptions(id),
    workflow_run_id TEXT NOT NULL,
    amount_cents INTEGER NOT NULL,
    currency TEXT NOT NULL DEFAULT 'CNY',
    status TEXT NOT NULL DEFAULT 'pending', -- pending | paid | failed | refunded
    payment_channel TEXT,                   -- mock | alipay | wechat
    external_order_id TEXT,
    paid_at DATETIME,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

-- 用户功能权益表
CREATE TABLE user_entitlements (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    feature TEXT NOT NULL,                 -- 功能标识，如 rare_lottery | unlimited_chat
    granted_at DATETIME NOT NULL,
    expires_at DATETIME,
    UNIQUE(user_id, feature)
);
```

---

## Go 包结构

```
internal/
└── modules/
    └── membership/
        ├── handler.go
        ├── repository.go
        ├── scheduler.go          每月定时触发续费的 goroutine
        └── executor/
            ├── validate_plan.go
            ├── create_payment_order.go
            ├── await_payment.go          轮询 payment_orders.status
            ├── upgrade_membership.go
            ├── grant_monthly_credits.go  调用 credits 模块 API
            ├── unlock_features.go        写 user_entitlements
            ├── auto_charge.go            调用支付渠道（mock 实现）
            ├── downgrade_membership.go
            └── send_notify.go
```

---

## 支付 Executor 实现（Mock）

```go
// executor/auto_charge.go
type AutoChargeExecutor struct {
    orderRepo PaymentOrderRepository
}

func (e *AutoChargeExecutor) Execute(
    ctx context.Context,
    step model.WorkflowStep,
    attempt int,
) executor.ExecutionResult {
    var cfg struct {
        UserID    string `json:"userId"`
        AmountCNY int    `json:"amountCents"`
        OrderID   string `json:"orderId"`
    }
    json.Unmarshal([]byte(step.ConfigJSON), &cfg)

    // Mock: 80% 成功率模拟真实支付
    if attempt == 1 && rand.Intn(10) < 2 {
        e.orderRepo.UpdateStatus(ctx, cfg.OrderID, "failed")
        return executor.ExecutionResult{Success: false, Error: "payment_declined"}
    }

    e.orderRepo.UpdateStatus(ctx, cfg.OrderID, "paid")
    return executor.ExecutionResult{Success: true, Output: cfg.OrderID}
}
```

---

## 续费定时触发器

```go
// scheduler.go
func StartRenewalScheduler(ctx context.Context, subRepo SubscriptionRepository, df DurableFlowClient) {
    ticker := time.NewTicker(1 * time.Hour)
    defer ticker.Stop()
    for {
        select {
        case <-ticker.C:
            subs, _ := subRepo.ListDueForRenewal(ctx, time.Now().Add(3*24*time.Hour))
            for _, sub := range subs {
                df.StartRun(ctx, "subscription-renewal", map[string]any{
                    "userId":         sub.UserID,
                    "subscriptionId": sub.ID,
                })
            }
        case <-ctx.Done():
            return
        }
    }
}
```

---

## 实现里程碑

**M1 — 数据层**
- [ ] 创建 4 张表，插入默认套餐数据（Free/Standard/Pro）
- [ ] 实现 `SubscriptionRepository`、`PaymentOrderRepository`

**M2 — Mock 支付**
- [ ] `CreatePaymentOrderExecutor` — 写入 payment_orders 表
- [ ] `AwaitPaymentExecutor` — 轮询订单状态（mock 支付回调：POST /modules/membership/payment/callback）
- [ ] `AutoChargeExecutor` — mock 80% 成功率

**M3 — 权益管理**
- [ ] `UpgradeMembershipExecutor`
- [ ] `GrantMonthlyCreditsExecutor`（调用 credits 模块 `POST /modules/credits/grant`）
- [ ] `UnlockFeaturesExecutor`、`RevokeFeaturesExecutor`

**M4 — Workflow 注册 & Handler**
- [ ] 5 个 workflow JSON 定义
- [ ] HTTP Handler 实现

**M5 — 续费调度**
- [ ] `StartRenewalScheduler` goroutine
- [ ] 集成到 main.go

**M6 — 测试**
- [ ] 开通 → 成功路径 E2E
- [ ] 续费 → 扣款失败 → 重试 → 降级 路径
- [ ] 升降级差价计算测试

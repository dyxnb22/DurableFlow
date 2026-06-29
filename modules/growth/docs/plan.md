# Growth — 实现规划 & 编码指导

## 数据库表

```sql
-- 邀请码
CREATE TABLE referral_codes (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL UNIQUE,
    code TEXT NOT NULL UNIQUE,
    total_invited INTEGER NOT NULL DEFAULT 0,
    total_rewarded INTEGER NOT NULL DEFAULT 0,
    max_reward_count INTEGER NOT NULL DEFAULT 20,
    created_at DATETIME NOT NULL
);

-- 邀请记录
CREATE TABLE referral_records (
    id TEXT PRIMARY KEY,
    inviter_user_id TEXT NOT NULL,
    invitee_user_id TEXT NOT NULL UNIQUE,  -- 每个被邀请人只能被邀请一次
    workflow_run_id TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending', -- pending | triggered | completed | expired
    triggered_at DATETIME,                  -- 触发条件完成时间
    completed_at DATETIME,
    expires_at DATETIME NOT NULL,           -- 30天后过期
    created_at DATETIME NOT NULL
);

-- 分享记录
CREATE TABLE share_records (
    id TEXT PRIMARY KEY,
    sharer_user_id TEXT NOT NULL,
    share_type TEXT NOT NULL,              -- conversation | activity | invite
    target_id TEXT,                        -- 分享内容 ID
    share_token TEXT NOT NULL UNIQUE,
    workflow_run_id TEXT,
    conversions INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active', -- active | expired | rewarded
    expires_at DATETIME NOT NULL,
    created_at DATETIME NOT NULL
);

-- 推广活动定义
CREATE TABLE promotions (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    type TEXT NOT NULL,              -- instant | ranking | milestone
    config_json TEXT NOT NULL,       -- 活动规则 JSON
    eligibility_json TEXT,           -- 参与条件 JSON
    start_at DATETIME NOT NULL,
    end_at DATETIME NOT NULL,
    status TEXT NOT NULL DEFAULT 'draft', -- draft | active | ended | settled
    created_at DATETIME NOT NULL
);

-- 推广参与记录
CREATE TABLE promotion_participations (
    id TEXT PRIMARY KEY,
    promotion_id TEXT NOT NULL REFERENCES promotions(id),
    user_id TEXT NOT NULL,
    workflow_run_id TEXT NOT NULL,
    score INTEGER NOT NULL DEFAULT 0,  -- 用于排行榜
    reward_status TEXT DEFAULT 'pending', -- pending | granted | skipped
    joined_at DATETIME NOT NULL,
    UNIQUE(promotion_id, user_id)
);
```

---

## Go 包结构

```
internal/
└── modules/
    └── growth/
        ├── handler.go
        ├── repository.go
        ├── code_generator.go          邀请码生成（6位字母+数字，无歧义字符）
        └── executor/
            ├── validate_referral.go
            ├── await_trigger_condition.go  轮询 referral_records.status
            ├── validate_trigger_event.go   防刷校验
            ├── grant_referral_reward.go    调用 credits 模块
            ├── generate_share_token.go
            ├── await_share_conversion.go
            ├── validate_promotion_eligibility.go
            ├── batch_grant_rewards.go      分批发放（每批 100 人，循环）
            └── publish_results.go
```

---

## 防刷设计

```go
// executor/validate_trigger_event.go
type ValidateTriggerEventExecutor struct {
    paymentRepo PaymentRepository
    referralRepo ReferralRepository
}

func (e *ValidateTriggerEventExecutor) Execute(
    ctx context.Context,
    step model.WorkflowStep,
    attempt int,
) executor.ExecutionResult {
    var cfg struct {
        InviteeUserID string `json:"inviteeUserId"`
        OrderID       string `json:"orderId"`
    }
    json.Unmarshal([]byte(step.ConfigJSON), &cfg)

    // 校验 1：订单确实存在且已支付
    order, err := e.paymentRepo.GetByID(ctx, cfg.OrderID)
    if err != nil || order.Status != "paid" {
        return executor.ExecutionResult{Success: false, Error: "payment_not_confirmed"}
    }

    // 校验 2：订单属于被邀请人
    if order.UserID != cfg.InviteeUserID {
        return executor.ExecutionResult{Success: false, Error: "order_user_mismatch"}
    }

    // 校验 3：是被邀请人的首笔订单
    count, _ := e.paymentRepo.CountPaidOrders(ctx, cfg.InviteeUserID)
    if count > 1 {
        return executor.ExecutionResult{Success: false, Error: "not_first_payment"}
    }

    return executor.ExecutionResult{Success: true}
}
```

---

## 批量发奖 Executor

```go
// executor/batch_grant_rewards.go
// 单步 Executor 内部循环分批，避免超时
func (e *BatchGrantRewardsExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
    var cfg struct {
        PromotionID string `json:"promotionId"`
        BatchSize   int    `json:"batchSize"`
    }
    json.Unmarshal([]byte(step.ConfigJSON), &cfg)

    offset := 0
    for {
        participants, _ := e.repo.ListPendingReward(ctx, cfg.PromotionID, cfg.BatchSize, offset)
        if len(participants) == 0 {
            break
        }
        for _, p := range participants {
            // 调用 credits 模块 grant API
            e.creditsClient.Grant(ctx, GrantRequest{
                UserID:         p.UserID,
                Amount:         calculateReward(p),
                IdempotencyKey: "promotion-" + cfg.PromotionID + "-" + p.UserID,
            })
            e.repo.MarkRewarded(ctx, p.ID)
        }
        offset += cfg.BatchSize
    }
    return executor.ExecutionResult{Success: true}
}
```

---

## 实现里程碑

**M1 — 数据层**
- [ ] 5 张表，邀请码生成器

**M2 — 邀请返利 Workflow**
- [ ] `ValidateReferralExecutor`（邀请码校验 + 上限检查）
- [ ] `AwaitTriggerConditionExecutor`（轮询首次付费，30天超时）
- [ ] `ValidateTriggerEventExecutor`（防刷多重校验）
- [ ] `GrantReferralRewardExecutor`（幂等调用 credits 模块）

**M3 — 分享返利 Workflow**
- [ ] `GenerateShareTokenExecutor`
- [ ] `AwaitShareConversionExecutor`（7 天超时）

**M4 — 推广活动**
- [ ] 活动 CRUD（管理接口）
- [ ] `ValidatePromotionEligibilityExecutor`
- [ ] `BatchGrantRewardsExecutor`（分批 100 人）

**M5 — 测试**
- [ ] 邀请完整链路 E2E（注册 → 等待付费 → 双方获奖）
- [ ] 防刷校验：重复邀请同一人 → 拒绝
- [ ] 超额邀请（第 21 人）→ 触发但不发奖

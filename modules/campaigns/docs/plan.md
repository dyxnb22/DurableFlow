# Campaigns — 实现规划 & 编码指导

## 数据库表

```sql
-- 活动定义
CREATE TABLE campaigns (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    type TEXT NOT NULL,              -- instant_reward | ranking | milestone | lottery
    status TEXT NOT NULL DEFAULT 'draft',
    -- draft | scheduled | active | settling | settled | aborted
    config_json TEXT NOT NULL,       -- 奖励规则、参与条件
    target_audience_json TEXT,       -- 目标用户筛选条件
    launch_at DATETIME,              -- 定时上线时间（NULL=立即）
    end_at DATETIME NOT NULL,
    workflow_run_id TEXT,
    created_by TEXT NOT NULL,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

-- 活动参与记录
CREATE TABLE campaign_participations (
    id TEXT PRIMARY KEY,
    campaign_id TEXT NOT NULL REFERENCES campaigns(id),
    user_id TEXT NOT NULL,
    score INTEGER NOT NULL DEFAULT 0,
    reward_status TEXT DEFAULT 'pending', -- pending | granted | skipped
    joined_at DATETIME NOT NULL,
    UNIQUE(campaign_id, user_id)
);

-- 通知任务（供 batch-notification 记录进度）
CREATE TABLE notification_tasks (
    id TEXT PRIMARY KEY,
    campaign_id TEXT REFERENCES campaigns(id),
    workflow_run_id TEXT NOT NULL,
    total_targets INTEGER NOT NULL DEFAULT 0,
    processed_offset INTEGER NOT NULL DEFAULT 0,  -- 断点续传关键字段
    success_count INTEGER NOT NULL DEFAULT 0,
    failure_count INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'running',        -- running | completed | failed
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL
);

-- 通知记录（每条推送）
CREATE TABLE notification_records (
    id TEXT PRIMARY KEY,
    task_id TEXT NOT NULL REFERENCES notification_tasks(id),
    user_id TEXT NOT NULL,
    channel TEXT NOT NULL,           -- inapp | push | email
    status TEXT NOT NULL DEFAULT 'sent', -- sent | failed
    error TEXT,
    sent_at DATETIME NOT NULL
);
```

---

## Go 包结构

```
internal/
└── modules/
    └── campaigns/
        ├── handler.go
        ├── repository.go
        └── executor/
            ├── validate_campaign_config.go
            ├── initialize_campaign_data.go
            ├── await_launch_time.go         轮询当前时间 >= launch_at
            ├── activate_campaign.go
            ├── build_target_user_list.go    按条件查用户，写 notification_tasks
            ├── process_batch_loop.go        读 offset，发送，更新 offset（最重要）
            ├── verify_delivery_stats.go
            ├── freeze_campaign_data.go
            ├── calculate_final_rankings.go
            ├── execute_batch_reward.go      分批调 credits 模块
            └── deactivate_campaign.go
```

---

## 断点续传 Executor（核心设计）

批量通知的核心挑战是：如果中途崩溃，重启后不能重发已处理的用户。通过 `processed_offset` 实现断点续传：

```go
// executor/process_batch_loop.go
func (e *ProcessBatchLoopExecutor) Execute(
    ctx context.Context,
    step model.WorkflowStep,
    attempt int,
) executor.ExecutionResult {
    var cfg struct {
        TaskID    string `json:"taskId"`
        BatchSize int    `json:"batchSize"`
    }
    json.Unmarshal([]byte(step.ConfigJSON), &cfg)

    task, _ := e.repo.GetNotificationTask(ctx, cfg.TaskID)

    // 从上次中断的位置继续
    offset := task.ProcessedOffset

    for {
        users, _ := e.userRepo.ListTargetUsers(ctx, task.CampaignID, cfg.BatchSize, offset)
        if len(users) == 0 {
            break
        }

        for _, user := range users {
            err := e.notify(ctx, task.ID, user)
            if err != nil {
                e.repo.IncrementFailure(ctx, task.ID)
            } else {
                e.repo.IncrementSuccess(ctx, task.ID)
            }
        }

        offset += len(users)
        // 每批处理后立即持久化 offset（崩溃后从这里恢复）
        e.repo.UpdateOffset(ctx, task.ID, offset)

        // 检查 context 是否已取消（服务关闭信号）
        select {
        case <-ctx.Done():
            return executor.ExecutionResult{
                Success: false,
                Error:   "interrupted, will retry from offset " + strconv.Itoa(offset),
            }
        default:
        }
    }

    e.repo.UpdateStatus(ctx, task.ID, "completed")
    return executor.ExecutionResult{Success: true, Output: fmt.Sprintf("offset=%d", offset)}
}
```

---

## 实现里程碑

**M1 — 数据层**
- [ ] 4 张表

**M2 — 活动 CRUD**
- [ ] Handler：创建/查询/更新活动
- [ ] `ValidateCampaignConfigExecutor`

**M3 — 活动上线 Workflow**
- [ ] `AwaitLaunchTimeExecutor`（30s 轮询，等待 launch_at）
- [ ] `ActivateCampaignExecutor`
- [ ] `campaign-launch` workflow 注册

**M4 — 批量通知（最核心）**
- [ ] `BuildTargetUserListExecutor`（按条件筛选写 notification_tasks）
- [ ] `ProcessBatchLoopExecutor`（含断点续传）
- [ ] `VerifyDeliveryStatsExecutor`
- [ ] `batch-notification` workflow 注册

**M5 — 活动结算**
- [ ] `FreezeCampaignDataExecutor`
- [ ] `CalculateFinalRankingsExecutor`
- [ ] `ExecuteBatchRewardExecutor`（幂等，分批 100 人）
- [ ] `campaign-settlement` workflow 注册

**M6 — 测试**
- [ ] 批量通知中途中断 → 重启从 offset 继续 → 不重复发送测试
- [ ] 活动结算幂等测试（重复触发结算不重复发奖）
- [ ] 定时上线测试

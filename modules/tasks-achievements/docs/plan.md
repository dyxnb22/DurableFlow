# Tasks & Achievements — 实现规划 & 编码指导

## 数据库表

```sql
-- 任务定义
CREATE TABLE task_definitions (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    type TEXT NOT NULL,              -- daily | weekly | achievement | onboarding
    trigger_event TEXT NOT NULL,     -- 触发的行为事件类型
    condition_json TEXT NOT NULL,    -- 完成条件 {"count": 3}
    reward_json TEXT NOT NULL,       -- 奖励 {"credits": 10}
    reset_cron TEXT,                 -- 重置周期，如 "0 0 * * *"（每日）
    is_active INTEGER NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL
);

-- 用户任务进度
CREATE TABLE user_task_progress (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    task_id TEXT NOT NULL REFERENCES task_definitions(id),
    period_key TEXT NOT NULL,        -- 日任务: "2025-01-15"，周任务: "2025-W03"，成就: "lifetime"
    progress INTEGER NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'active', -- active | completed | rewarded
    completed_at DATETIME,
    rewarded_at DATETIME,
    created_at DATETIME NOT NULL,
    updated_at DATETIME NOT NULL,
    UNIQUE(user_id, task_id, period_key)
);

-- 签到记录
CREATE TABLE checkin_records (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    checkin_date TEXT NOT NULL,       -- "2025-01-15"
    streak_count INTEGER NOT NULL,    -- 当前连续天数
    workflow_run_id TEXT NOT NULL,
    created_at DATETIME NOT NULL,
    UNIQUE(user_id, checkin_date)
);

-- 成就解锁记录
CREATE TABLE achievement_records (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    achievement_id TEXT NOT NULL,    -- 对应 task_definitions.id（type=achievement）
    workflow_run_id TEXT NOT NULL,
    unlocked_at DATETIME NOT NULL,
    UNIQUE(user_id, achievement_id)
);

-- 新手任务记录
CREATE TABLE onboarding_records (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL UNIQUE,
    workflow_run_id TEXT NOT NULL,
    profile_completed INTEGER NOT NULL DEFAULT 0,
    first_chat_done INTEGER NOT NULL DEFAULT 0,
    first_checkin_done INTEGER NOT NULL DEFAULT 0,
    completed_at DATETIME,
    created_at DATETIME NOT NULL
);
```

---

## Go 包结构

```
internal/
└── modules/
    └── tasks_achievements/
        ├── handler.go
        ├── repository.go
        ├── event_processor.go    接收行为事件，决定触发哪个 workflow
        ├── milestone_checker.go  定时轮询成就条件（或事件驱动）
        └── executor/
            ├── validate_task_event.go
            ├── update_task_progress.go
            ├── check_task_completion.go
            ├── grant_task_reward.go    调用 credits 模块
            ├── check_achievement_unlock.go
            ├── validate_checkin.go
            ├── record_checkin.go       维护 streak_count
            ├── check_streak_bonus.go
            ├── await_onboarding_step.go  轮询特定字段
            └── grant_achievement.go
```

---

## 事件驱动设计

用户行为通过统一事件接口上报，`EventProcessor` 决定触发哪些任务检查：

```go
// event_processor.go

type UserEvent struct {
    UserID    string          `json:"userId"`
    EventType string          `json:"eventType"`  // chat_sent | share | checkin | profile_updated
    Metadata  map[string]any  `json:"metadata"`
    OccurredAt time.Time      `json:"occurredAt"`
}

func (p *EventProcessor) Process(ctx context.Context, event UserEvent) error {
    // 查找该事件类型对应的所有活跃任务
    tasks, _ := p.repo.ListTasksByTriggerEvent(ctx, event.EventType)

    for _, task := range tasks {
        periodKey := periodKeyFor(task.Type)
        // 检查是否已完成（避免重复触发 workflow）
        progress, _ := p.repo.GetProgress(ctx, event.UserID, task.ID, periodKey)
        if progress != nil && progress.Status == "rewarded" {
            continue
        }
        // 触发 daily-task-complete workflow
        p.dfClient.StartRun(ctx, "daily-task-complete", map[string]any{
            "userId":   event.UserID,
            "taskId":   task.ID,
            "periodKey": periodKey,
        })
    }
    return nil
}
```

---

## Streak 计算逻辑

```go
// executor/record_checkin.go
func (e *RecordCheckinExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
    var cfg struct{ UserID string `json:"userId"` }
    json.Unmarshal([]byte(step.ConfigJSON), &cfg)

    today := time.Now().Format("2006-01-02")
    yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")

    // 查询昨天是否签到
    yesterdayRecord, _ := e.repo.GetCheckin(ctx, cfg.UserID, yesterday)

    streak := 1
    if yesterdayRecord != nil {
        streak = yesterdayRecord.StreakCount + 1
    }

    e.repo.CreateCheckin(ctx, CheckinRecord{
        ID:           uuid.New().String(),
        UserID:       cfg.UserID,
        CheckinDate:  today,
        StreakCount:  streak,
        CreatedAt:    time.Now(),
    })

    return executor.ExecutionResult{
        Success: true,
        Output:  fmt.Sprintf(`{"streakCount":%d}`, streak),
    }
}
```

---

## 实现里程碑

**M1 — 数据层**
- [ ] 5 张表 + 初始任务定义数据（日常任务、成就定义插入 task_definitions）

**M2 — 签到 Workflow（优先，最基础）**
- [ ] `ValidateCheckinExecutor`（查 checkin_records 今日是否已有记录）
- [ ] `RecordCheckinExecutor`（含 streak 计算）
- [ ] `CheckStreakBonusExecutor`（判断是否达到 3/7/14/30 天节点）
- [ ] `streak-checkin` workflow 注册

**M3 — 任务系统**
- [ ] `EventProcessor` 实现
- [ ] `UpdateTaskProgressExecutor`
- [ ] `CheckTaskCompletionExecutor`
- [ ] `daily-task-complete` workflow 注册
- [ ] `POST /modules/tasks/event` 接口

**M4 — 成就系统**
- [ ] `MilestoneChecker` 定时扫描（每小时检查累计指标）
- [ ] `achievement-unlock` workflow 注册

**M5 — 新手任务**
- [ ] `AwaitOnboardingStepExecutor`（轮询 onboarding_records 字段）
- [ ] `onboarding-tasks` workflow 注册（新用户激活后自动触发）

**M6 — 测试**
- [ ] 连续签到断链测试（签到 3 天 → 跳过 1 天 → 再签 → streak=1）
- [ ] 同一任务重复上报事件 → 只发一次奖励
- [ ] 成就并发解锁幂等测试

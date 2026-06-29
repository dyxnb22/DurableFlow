# Compliance — 实现规划 & 编码指导

## 数据库表

```sql
-- 内容审核记录
CREATE TABLE moderation_records (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    workflow_run_id TEXT NOT NULL,
    content_type TEXT NOT NULL,       -- user_input | ai_output
    content_hash TEXT NOT NULL,       -- SHA256（不存原文，保护隐私）
    keyword_hit INTEGER NOT NULL DEFAULT 0,
    ai_score REAL,                    -- 0.0-1.0，越高越危险
    decision TEXT NOT NULL,           -- pass | human_review | reject
    reviewed_by TEXT,                 -- 人工审核员 ID（如有）
    created_at DATETIME NOT NULL,
    expires_at DATETIME NOT NULL      -- 90 天后可清理
);

-- 违规记录（触发封禁的证据）
CREATE TABLE violation_records (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    moderation_id TEXT REFERENCES moderation_records(id),
    violation_type TEXT NOT NULL,
    severity TEXT NOT NULL DEFAULT 'low', -- low | medium | high | critical
    action_taken TEXT,                -- warn | suspend_7d | suspend_permanent
    created_at DATETIME NOT NULL
);

-- 用户投诉
CREATE TABLE complaints (
    id TEXT PRIMARY KEY,
    complainant_user_id TEXT NOT NULL,
    target_type TEXT NOT NULL,        -- ai_output | user | billing | other
    target_id TEXT,                   -- 被投诉内容的 ID
    category TEXT NOT NULL,           -- ai_quality | privacy | abuse | billing | other
    description TEXT NOT NULL,
    evidence_json TEXT,               -- 截图等（存 URL）
    status TEXT NOT NULL DEFAULT 'pending',
    -- pending | assigned | resolved | rejected | escalated
    assigned_to TEXT,
    resolution TEXT,
    workflow_run_id TEXT,
    created_at DATETIME NOT NULL,
    resolved_at DATETIME
);

-- 数据导出申请
CREATE TABLE data_export_requests (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL,
    workflow_run_id TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    -- pending | collecting | packaging | ready | downloaded | expired
    download_token TEXT UNIQUE,
    file_path TEXT,
    expires_at DATETIME,
    created_at DATETIME NOT NULL,
    completed_at DATETIME
);
```

---

## Go 包结构

```
internal/
└── modules/
    └── compliance/
        ├── handler.go
        ├── repository.go
        ├── violation_tracker.go    统计违规次数，触发封禁
        └── executor/
            ├── keyword_precheck.go      本地词库检查（同步，不调 DurableFlow）
            ├── ai_moderation_api.go     调用外部 API（HTTP executor 封装）
            ├── evaluate_moderation.go   评分决策
            ├── handle_high_risk.go      拒绝 + 写违规记录
            ├── queue_human_review.go    写人工审核队列
            ├── validate_complaint.go
            ├── auto_classify_complaint.go
            ├── assign_to_handler.go
            ├── await_handler_decision.go  轮询 complaints.status
            ├── execute_decision.go
            ├── collect_user_data.go       跨模块收集数据
            ├── package_export_file.go     ZIP 打包
            └── schedule_link_expiry.go    写延时任务（7天后删除）
```

---

## 内容审核 Executor（关键设计）

审核 Executor 有严格超时要求，用 `context.WithTimeout` 控制：

```go
// executor/ai_moderation_api.go
type AIModerationAPIExecutor struct {
    apiURL string
    apiKey string
}

func (e *AIModerationAPIExecutor) Execute(
    ctx context.Context,
    step model.WorkflowStep,
    attempt int,
) executor.ExecutionResult {
    var cfg struct {
        ContentHash string `json:"contentHash"`
        ContentType string `json:"contentType"`
    }
    json.Unmarshal([]byte(step.ConfigJSON), &cfg)

    // 严格 500ms 超时，不阻塞用户
    callCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
    defer cancel()

    req, _ := http.NewRequestWithContext(callCtx, "POST", e.apiURL+"/moderate", nil)
    req.Header.Set("Authorization", "Bearer "+e.apiKey)

    resp, err := http.DefaultClient.Do(req)
    if err != nil {
        // 超时或失败 → 放行（不阻塞用户）
        return executor.ExecutionResult{
            Success: true,
            Output:  `{"score": 0.0, "decision": "pass", "reason": "api_timeout"}`,
        }
    }
    defer resp.Body.Close()

    // 解析评分并返回
    var result struct{ Score float64 `json:"score"` }
    json.NewDecoder(resp.Body).Decode(&result)

    decision := "pass"
    if result.Score > 0.7 {
        decision = "reject"
    } else if result.Score > 0.3 {
        decision = "human_review"
    }

    return executor.ExecutionResult{
        Success: true,
        Output:  fmt.Sprintf(`{"score": %.2f, "decision": "%s"}`, result.Score, decision),
    }
}
```

---

## 数据收集 Executor（跨模块）

```go
// executor/collect_user_data.go
// 通过 HTTP 调用各模块的数据导出接口，聚合到一个 map 中
func (e *CollectUserDataExecutor) Execute(ctx context.Context, step model.WorkflowStep, attempt int) executor.ExecutionResult {
    var cfg struct{ UserID string `json:"userId"` }
    json.Unmarshal([]byte(step.ConfigJSON), &cfg)

    data := map[string]any{}

    // 调用各模块的内部数据导出接口
    endpoints := []string{
        "/modules/user-lifecycle/export/" + cfg.UserID,
        "/modules/credits/export/" + cfg.UserID,
        "/modules/tasks-achievements/export/" + cfg.UserID,
        "/modules/growth/export/" + cfg.UserID,
    }

    for _, ep := range endpoints {
        resp, err := e.httpClient.Get(ctx, ep)
        if err != nil {
            continue // 单个模块失败不影响整体
        }
        // 合并到 data map
        mergeInto(data, resp)
    }

    jsonBytes, _ := json.Marshal(data)
    return executor.ExecutionResult{Success: true, Output: string(jsonBytes)}
}
```

---

## 实现里程碑

**M1 — 数据层**
- [ ] 4 张表

**M2 — 内容审核 Workflow**
- [ ] `KeywordPrecheckExecutor`（内置 50 个测试敏感词）
- [ ] `AIModerationAPIExecutor`（调用外部 API，超时放行）
- [ ] `EvaluateModerationExecutor`
- [ ] `content-moderation` workflow 注册
- [ ] `ViolationTracker` 统计超阈值自动触发封禁

**M3 — 投诉处理 Workflow**
- [ ] `AutoClassifyComplaintExecutor`（关键词分类）
- [ ] `AwaitHandlerDecisionExecutor`（72h 超时自动升级）
- [ ] `ExecuteDecisionExecutor`（积分补偿调 credits 模块）
- [ ] `complaint-handling` workflow 注册
- [ ] 处理人操作接口：`PUT /modules/compliance/complaints/{id}/resolve`

**M4 — 数据导出 Workflow**
- [ ] `CollectUserDataExecutor`（跨模块数据聚合）
- [ ] `PackageExportFileExecutor`（ZIP 打包，存本地 /tmp/exports/）
- [ ] `ScheduleLinkExpiryExecutor`（写 expires_at，定时任务扫描删除）
- [ ] `data-export` workflow 注册

**M5 — 测试**
- [ ] 内容审核 API 超时 → 不阻塞用户，返回 pass
- [ ] 投诉 72h 无响应 → 自动升级测试
- [ ] 数据导出完整性测试（覆盖所有模块数据）

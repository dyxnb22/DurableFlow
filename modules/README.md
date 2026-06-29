# DurableFlow Business Modules

本目录包含基于 DurableFlow 工作流引擎构建的七个独立业务模块。

每个模块是一套完整的业务工作流实现：包含工作流定义、自定义 Executor、数据模型和 REST API。
模块之间相互独立，可单独部署，也可组合使用。

---

## 模块总览

| 目录 | 模块名 | 核心职责 |
|---|---|---|
| `user-lifecycle/` | 用户生命周期 | 注册激活、账户注销、封禁管理 |
| `membership/` | 会员 & 订阅 | 订阅开通、自动续费、套餐变更 |
| `credits/` | 积分 & 额度 | 积分充值、退款、过期清理、月度重置 |
| `growth/` | 增长 & 裂变 | 邀请返利、分享返利、限时推广 |
| `tasks-achievements/` | 任务 & 成就 | 日常任务、连续签到、成就解锁、新手引导 |
| `campaigns/` | 营销活动 | 活动上线、批量通知、活动结算 |
| `compliance/` | 内容 & 合规 | AI 审核、投诉处理、数据导出 |

---

## 架构定位

```
┌───────────────────────────────────────────────────────┐
│                   业务模块层 (modules/)                  │
│                                                         │
│  user-lifecycle  membership  credits  growth  ...      │
│  每个模块 = 工作流定义 + 自定义 Executor + 业务数据表    │
└──────────────────────────┬────────────────────────────┘
                           │ 调用
┌──────────────────────────▼────────────────────────────┐
│              DurableFlow 引擎层 (internal/)             │
│                                                         │
│  WorkflowEngine  StateMachine  RetryPolicy  Scheduler  │
│  ExecutorRegistry  RunRepository  EventRepository      │
└───────────────────────────────────────────────────────┘
```

业务模块**不修改引擎层代码**，只通过以下方式扩展：
1. 实现新的 `Executor` 并注册到 `ExecutorRegistry`
2. 通过 `POST /api/workflows` 注册工作流定义
3. 在迁移文件中追加业务专属数据表

---

## 技术约束

所有模块遵循与 DurableFlow 主体相同的约束：

```
语言：Go
数据库：SQLite（同一个 DB 实例，追加表）
HTTP：net/http / chi
测试：Go 标准 testing
```

---

## 模块间关系

```
user-lifecycle ──→ credits       新用户激活后发新手积分
membership     ──→ credits       订阅开通后发权益积分包
growth         ──→ credits       邀请完成后发积分奖励
tasks-achievements → credits    任务完成后发积分奖励
campaigns      ──→ credits       活动结算后批量发奖
compliance     ──→ user-lifecycle 严重违规触发封禁流程
```

各模块通过 HTTP 调用对方的 REST API，不直接依赖内部包。

---

## 快速导航

- 新手从 `tasks-achievements/` 开始 — 逻辑最独立、复杂度最低
- 商业化从 `membership/` 开始 — 订阅制是核心收入来源
- 增长从 `growth/` 开始 — 邀请裂变是最高 ROI 的拉新手段

# Module: Tasks & Achievements（任务 & 成就）

通过日常任务、连续签到和里程碑成就提升用户活跃度和留存率。每完成一个任务节点，自动触发 DurableFlow workflow 校验并发放奖励。

---

## 包含的工作流

| Workflow | 触发时机 | 步骤数 |
|---|---|---|
| `daily-task-complete` | 用户完成一次行为后 | 5 |
| `streak-checkin` | 用户每日签到时 | 5 |
| `achievement-unlock` | 里程碑检测到达成 | 4 |
| `onboarding-tasks` | 新用户注册后 | 7 |

---

## 任务体系设计

### 日常任务（每日刷新）

| 任务 ID | 名称 | 完成条件 | 奖励 |
|---|---|---|---|
| `daily-chat-3` | 今日对话 | 发送 3 条消息 | +10 积分 |
| `daily-chat-10` | 深度对话 | 发送 10 条消息 | +30 积分 |
| `daily-share` | 每日分享 | 分享 1 次内容 | +15 积分 |
| `daily-checkin` | 每日签到 | 签到 1 次 | +5 积分 |

### 周任务（每周刷新）

| 任务 ID | 名称 | 完成条件 | 奖励 |
|---|---|---|---|
| `weekly-checkin-5` | 本周签到 5 天 | 签到 5 次 | +100 积分 |
| `weekly-invite` | 本周邀请好友 | 邀请 1 人注册 | +50 积分 + 1 次抽奖 |

### 成就（永久）

| 成就 ID | 名称 | 解锁条件 | 奖励 |
|---|---|---|---|
| `chat-100` | 对话达人 | 累计对话 100 次 | 称号 + 200 积分 |
| `chat-1000` | 深度用户 | 累计对话 1000 次 | 称号 + 1000 积分 |
| `streak-7` | 连续 7 天签到 | 连续签到 7 天 | 50 积分 |
| `streak-30` | 月度坚持 | 连续签到 30 天 | 200 积分 + 抽奖次数 |
| `referral-5` | 邀请大使 | 成功邀请 5 人付费 | 称号 + 500 积分 |
| `first-recharge` | 首充会员 | 首次充值任意金额 | 额外 100 积分 |

---

## 工作流详情

### 1. 日常任务完成 `daily-task-complete`

用户完成某个可追踪行为后（发送消息、分享等），由事件驱动触发。

```
步骤 1  validate-task-event      校验触发事件合法（事件类型、userId、时间戳）
步骤 2  update-task-progress     更新任务进度（当日完成次数 +1）
步骤 3  check-task-completion    检查是否达到完成条件
步骤 4  grant-task-reward        达成：发放积分奖励（幂等）
步骤 5  check-achievement-unlock 检查是否同时解锁了某个成就（触发子 workflow）
```

**关键业务规则：**
- 同一任务每日最多完成一次（幂等校验：date + userId + taskId）
- 步骤 4 失败重试，步骤 5 失败不影响主任务（非关键路径）

---

### 2. 连续签到奖励 `streak-checkin`

每次签到时触发，维护连续天数状态并在关键节点发放额外奖励。

```
步骤 1  validate-checkin       校验今日未签到（防重）
步骤 2  record-checkin         写签到记录，计算连续天数
步骤 3  grant-base-reward      发放基础签到积分（+5）
步骤 4  check-streak-bonus     判断是否达到连续签到节点（3/7/14/30 天）
步骤 5  grant-streak-bonus     达到节点：发放额外奖励
```

**连续签到断签规则：**
- 前一天未签到 → 连续天数归零，从 1 开始
- 补签（如有付费补签功能）不计入连续签到

---

### 3. 成就解锁 `achievement-unlock`

里程碑检测服务发现用户达成某成就时触发。

```
步骤 1  validate-achievement-condition  再次确认成就条件真实达成（防重触发）
步骤 2  mark-achievement-unlocked       写成就解锁记录
步骤 3  grant-achievement-reward        发放成就奖励（积分 + 称号）
步骤 4  send-achievement-notify         推送解锁通知（弹窗 + 站内信）
```

---

### 4. 新手任务链 `onboarding-tasks`

新用户注册后自动触发，顺序引导完成关键动作，全部完成后发大礼包。

```
步骤 1  create-onboarding-record   创建新手任务记录（7 个子任务，初始 pending）
步骤 2  await-complete-profile     等待用户完善个人资料（超时 7 天）
步骤 3  grant-step1-reward         完成后发 +20 积分
步骤 4  await-first-chat           等待用户首次 AI 对话（超时 14 天）
步骤 5  grant-step2-reward         完成后发 +30 积分
步骤 6  await-first-checkin        等待用户首次签到（超时 14 天）
步骤 7  grant-completion-bonus     全部完成：发新手礼包（+100 积分 + 1 次抽奖）
```

**关键业务规则：**
- 新手任务超时不取消，允许用户日后完成（但过了引导期不再提醒）
- 每个子任务各自幂等，不因前一步重试影响后续

---

## REST API 设计

```
POST   /modules/tasks/event                      上报用户行为事件（触发任务检查）
GET    /modules/tasks/daily/{userId}             查询当日任务列表及完成状态
GET    /modules/tasks/weekly/{userId}            查询本周任务列表及完成状态
GET    /modules/tasks/onboarding/{userId}        查询新手任务进度

GET    /modules/achievements/list/{userId}       查询用户已解锁和未解锁的成就
GET    /modules/achievements/leaderboard         全站成就排行（按解锁数量）

POST   /modules/checkin/{userId}                 执行签到（触发 streak-checkin workflow）
GET    /modules/checkin/calendar/{userId}        查询签到日历（当月）
GET    /modules/checkin/streak/{userId}          查询当前连续签到天数
```

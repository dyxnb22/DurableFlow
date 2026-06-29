# Module: Campaigns（营销活动）

支持运营人员创建和管理批量营销活动：定时上线、分批推送通知、活动结算。所有批量操作通过 DurableFlow 编排，支持中断恢复，避免大批量操作因服务重启而丢失进度。

---

## 包含的工作流

| Workflow | 触发时机 | 步骤数 |
|---|---|---|
| `campaign-launch` | 运营发布活动 / 定时上线 | 5 |
| `batch-notification` | 运营触发 / 活动上线联动 | 6 |
| `campaign-settlement` | 活动结束时触发 | 5 |
| `campaign-abort` | 运营紧急下线活动 | 3 |

---

## 活动类型

| 类型 | 说明 | 适用场景 |
|---|---|---|
| `instant_reward` | 参与即得奖励 | 签到活动、分享活动 |
| `ranking` | 按排名发奖 | 对话榜、邀请榜 |
| `milestone` | 达到目标发奖 | 消费满额返积分 |
| `lottery` | 参与后抽奖 | 节日福袋 |

---

## 工作流详情

### 1. 活动上线 `campaign-launch`

```
步骤 1  validate-campaign-config   校验活动配置完整性（奖励规则、参与条件、时间范围）
步骤 2  initialize-campaign-data   初始化活动数据（排行榜、参与计数器等缓存结构）
步骤 3  await-launch-time          等待上线时间到达（如果是定时上线）
步骤 4  activate-campaign          将活动状态更新为 active
步骤 5  trigger-launch-notification 触发上线通知 workflow（给符合条件的用户推送）
```

**关键业务规则：**
- 步骤 3 中活动如被运营下架，取消等待，workflow 结束
- 步骤 5 是异步的，触发另一个 `batch-notification` workflow，不阻塞本 workflow

---

### 2. 批量通知下发 `batch-notification`

向大量用户发送站内信、Push 或邮件，支持分批处理，崩溃后可从上次进度继续。

```
步骤 1  build-target-user-list   构建目标用户列表（按条件筛选：等级、注册时间、地区等）
步骤 2  estimate-batch-count     计算分批数量（每批 500 人），写入任务元数据
步骤 3  process-batch-loop       循环处理每批：
         - 拉取当前批次用户
         - 逐个发送通知（站内信写 DB，Push 调外部 API）
         - 记录已处理偏移量（offset）
步骤 4  verify-delivery-stats    统计发送成功率、失败原因
步骤 5  generate-delivery-report 生成推送报告（成功数、失败数、触达率）
步骤 6  notify-operator          将报告发送给运营人员
```

**关键业务规则：**
- 步骤 3 记录 offset，服务重启后从 offset 继续（不重发已处理的用户）
- 单用户发送失败不影响整批，记录失败 userId 到日志
- Push 发送失败率超过 20% 时，暂停并告警

---

### 3. 活动结算 `campaign-settlement`

活动结束后对排行榜型或里程碑型活动进行结算。

```
步骤 1  freeze-campaign-data        冻结参与数据（将活动状态改为 settling，拒绝新参与）
步骤 2  calculate-final-rankings    计算最终排名 / 达标情况
步骤 3  generate-reward-distribution 生成奖励发放清单（哪个用户发什么奖励）
步骤 4  execute-batch-reward        批量发放奖励（调用 credits 模块，分批，每批 100 人）
步骤 5  publish-settlement-results  公布结果：更新活动状态为 settled，推送获奖通知
```

**关键业务规则：**
- 步骤 4 完全幂等（每个 userId + campaignId 的奖励只发一次）
- 结算期间活动对外展示"结算中"状态，禁止参与
- 结算完成后 30 天内可查询历史排名和奖励记录

---

### 4. 活动紧急下线 `campaign-abort`

运营发现异常时紧急中止活动。

```
步骤 1  deactivate-campaign     立即将活动状态改为 aborted
步骤 2  cancel-pending-rewards  取消所有未发出的奖励（pending 状态）
步骤 3  notify-participants     通知已参与用户活动已结束
```

---

## REST API 设计

```
POST   /modules/campaigns                        创建活动
GET    /modules/campaigns                        查询活动列表（支持状态筛选）
GET    /modules/campaigns/{id}                   查询活动详情
PUT    /modules/campaigns/{id}                   更新活动配置（仅 draft 状态可编辑）
POST   /modules/campaigns/{id}/launch            发布活动（触发 campaign-launch workflow）
POST   /modules/campaigns/{id}/abort             紧急下线（触发 campaign-abort workflow）

POST   /modules/campaigns/{id}/notify            触发批量通知（触发 batch-notification workflow）
GET    /modules/campaigns/{id}/notify/{runId}    查询通知进度

POST   /modules/campaigns/{id}/settle            触发结算（触发 campaign-settlement workflow）
GET    /modules/campaigns/{id}/leaderboard       查询排行榜
GET    /modules/campaigns/{id}/participants      查询参与用户列表（分页）
```

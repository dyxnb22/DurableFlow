# Module: Membership（会员 & 订阅）

管理用户订阅的完整生命周期：开通、续费、升降级、取消。所有涉及支付和权益变更的节点都通过 DurableFlow 编排，确保支付结果和权益发放严格一致。

---

## 包含的工作流

| Workflow | 触发时机 | 步骤数 |
|---|---|---|
| `subscription-activate` | 用户选择套餐并支付 | 7 |
| `subscription-renewal` | 每月定期自动触发 | 6 |
| `subscription-cancel` | 用户申请取消 | 4 |
| `plan-upgrade` | 用户升级套餐 | 5 |
| `plan-downgrade` | 用户降级套餐 | 4 |

---

## 套餐定义

| 等级 | 名称 | 月费 | 每月积分包 | AI 对话额度 | 专属抽奖 |
|---|---|---|---|---|---|
| 0 | Free | 0 | 仅签到获取 | 受积分限制 | 无 |
| 1 | Standard | ¥19 | 500 积分 | 200 条/月 | 标准池 |
| 2 | Pro | ¥49 | 1500 积分 | 无限 | 稀有池 |

---

## 工作流详情

### 1. 订阅开通 `subscription-activate`

```
步骤 1  validate-plan          校验套餐合法性、用户当前状态（不重复订阅）
步骤 2  create-payment-order   创建支付订单（生成 orderId）
步骤 3  await-payment          等待支付回调确认（超时 30min）
步骤 4  upgrade-membership     更新用户会员等级
步骤 5  grant-monthly-credits  发放本月积分包
步骤 6  unlock-features        解锁套餐对应功能（写权益表）
步骤 7  send-activation-notify 发送开通成功通知（邮件 + 站内信）
```

**关键业务规则：**
- 步骤 3 超时 30min 未支付 → 取消订单，workflow 结束
- 步骤 4-6 支付成功后必须全部完成，任何步骤失败都重试（不允许"付款了但没给权益"）
- 步骤 5 积分发放幂等：同一 orderId 只发一次

---

### 2. 订阅自动续费 `subscription-renewal`

每月由定时任务批量触发（每个活跃订阅用户各一个 run）。

```
步骤 1  check-subscription-status  检查订阅是否有效、是否需要续费
步骤 2  send-renewal-reminder      提前 3 天发续费提醒通知
步骤 3  execute-auto-charge        到期日执行自动扣款
步骤 4  handle-charge-result       根据扣款结果分支：
         成功 → 步骤 5a；失败 → 重试（最多 3 次，间隔 24h）→ 仍失败 → 步骤 5b
步骤 5a renew-subscription         续期：更新到期日、发放新月积分包
步骤 5b downgrade-on-failure       降级：降回 Free、通知用户、保留数据
```

**关键业务规则：**
- 扣款失败重试间隔：1 天 / 2 天 / 3 天（阶梯退避）
- 3 次均失败后降级，但保留用户历史数据 30 天
- 续期后积分包补发逻辑：本月剩余天数 / 30 × 月度配额

---

### 3. 订阅取消 `subscription-cancel`

```
步骤 1  record-cancel-request  记录取消申请，设置生效日期（到当前周期结束）
步骤 2  preserve-until-expiry  保留权益至到期日（不立即降级）
步骤 3  on-expiry-downgrade    到期后执行降级：回收专属权益、积分不退
步骤 4  send-cancel-notify     发送取消确认通知
```

**关键业务规则：**
- 取消后权益保留至本周期结束，不立即失效（行业惯例）
- 积分不退款，但在到期前可正常使用

---

### 4. 套餐升级 `plan-upgrade`

```
步骤 1  calculate-proration    计算本月剩余天数差价（升级需补差价）
步骤 2  charge-proration       收取差价
步骤 3  upgrade-membership     升级会员等级
步骤 4  grant-upgrade-credits  补发升级后的积分差额
步骤 5  send-upgrade-notify    通知升级成功
```

---

### 5. 套餐降级 `plan-downgrade`

```
步骤 1  record-downgrade-request  记录申请，生效日期设为下个周期开始
步骤 2  schedule-downgrade        写定时任务：下个周期到期时执行
步骤 3  execute-downgrade         到期后降级：调整等级、调整权益
步骤 4  send-downgrade-notify     通知降级生效
```

---

## REST API 设计

```
POST   /modules/membership/subscribe              开通订阅（创建 activation workflow）
GET    /modules/membership/status/{userId}         查询当前订阅状态
POST   /modules/membership/cancel/{userId}         申请取消订阅
POST   /modules/membership/upgrade/{userId}        申请升级套餐
POST   /modules/membership/downgrade/{userId}      申请降级套餐

POST   /modules/membership/renewal/trigger         触发批量续费（定时任务调用）
GET    /modules/membership/renewal/{runId}         查询续费 workflow 状态

GET    /modules/membership/plans                   获取所有套餐列表
```

# Module: Credits（积分 & 额度）

管理用户积分的全生命周期：获取、消耗、充值、退款、过期清理和月度重置。积分是产品的核心货币，所有变更操作必须有完整的账变记录。

---

## 包含的工作流

| Workflow | 触发时机 | 步骤数 |
|---|---|---|
| `credit-recharge` | 用户购买积分包 | 5 |
| `credit-refund` | 用户申请退款 | 6 |
| `credit-expiry-batch` | 每天定时执行 | 5 |
| `monthly-quota-reset` | 每月 1 日触发 | 4 |
| `credit-grant` | 其他模块调用 | 3 |

---

## 积分账变类型

| 类型 | 方向 | 来源 |
|---|---|---|
| `welcome_bonus` | + | 新用户激活 |
| `daily_checkin` | + | 每日签到 |
| `task_reward` | + | 任务完成 |
| `referral_reward` | + | 邀请好友 |
| `monthly_subscription` | + | 订阅月度权益 |
| `recharge` | + | 用户充值 |
| `chat_deduct` | - | AI 对话消耗 |
| `lottery_deduct` | - | 抽奖消耗 |
| `sku_exchange` | - | 积分兑换商品 |
| `expiry` | - | 到期清零 |
| `refund` | - | 退款扣减 |

---

## 工作流详情

### 1. 积分充值 `credit-recharge`

用户购买积分包，支付成功后积分到账。

```
步骤 1  validate-recharge-request  校验充值包合法性
步骤 2  create-payment-order       创建支付订单
步骤 3  await-payment              等待支付完成（超时 30min）
步骤 4  credit-account             积分到账（写账变记录）
步骤 5  send-recharge-receipt      发送充值成功通知 + 收据
```

**充值包配置（可动态调整）：**
| 包名 | 售价 | 积分 | 赠送 |
|---|---|---|---|
| 体验包 | ¥6 | 100 | 0 |
| 标准包 | ¥18 | 350 | 50 |
| 大额包 | ¥48 | 1000 | 200 |

---

### 2. 积分退款 `credit-refund`

用户申请退回已充值但未消耗的积分（对应金额退款）。

```
步骤 1  validate-refund-eligibility  校验退款资格：
         - 充值时间在 7 天内
         - 充值积分未全部消耗
步骤 2  calculate-refund-amount      计算可退金额（充值积分 - 已消耗积分，按比例退款）
步骤 3  deduct-refund-credits        扣除对应积分
步骤 4  process-payment-refund       执行退款到原支付渠道
步骤 5  update-credit-account        更新积分账户余额
步骤 6  send-refund-notify           通知退款成功
```

**关键业务规则：**
- 退款窗口期 7 天（可配置）
- 退款金额 = 充值金额 × (未消耗积分 / 充值积分)
- 签到、任务等免费获得的积分不可退款，只有充值积分可退

---

### 3. 积分过期批量处理 `credit-expiry-batch`

每天凌晨 2 点运行，批量处理即将过期和已过期的积分。

```
步骤 1  scan-expiring-credits   扫描 7 天内到期的积分批次
步骤 2  send-expiry-warnings    发送到期预警通知（7 天前、3 天前、1 天前）
步骤 3  scan-expired-credits    扫描已过期的积分批次
步骤 4  execute-expiry          执行清零，写账变记录（类型: expiry）
步骤 5  send-expiry-notify      通知积分已过期
```

**积分过期规则：**
- 充值积分：自充值日起 365 天有效
- 签到积分：30 天有效
- 任务奖励积分：90 天有效
- 订阅月度积分：当月有效，月末清零

---

### 4. 月度额度重置 `monthly-quota-reset`

每月 1 日触发，重置订阅用户的月度对话额度。

```
步骤 1  list-active-subscribers  查询所有活跃订阅用户
步骤 2  archive-last-month-quota 归档上月未使用额度数据
步骤 3  reset-monthly-quota      按套餐等级重置对话额度
步骤 4  send-reset-notify        通知用户月度额度已刷新
```

---

### 5. 积分发放 `credit-grant`（内部调用接口）

供其他模块调用的原子积分发放流程，确保发放幂等。

```
步骤 1  validate-grant-request  校验发放参数（userId, amount, reason, idempotencyKey）
步骤 2  check-idempotency       检查是否已发放（防重）
步骤 3  credit-account          写账变记录，更新余额
```

---

## REST API 设计

```
POST   /modules/credits/recharge               发起积分充值
POST   /modules/credits/refund                 申请积分退款
GET    /modules/credits/balance/{userId}        查询积分余额
GET    /modules/credits/transactions/{userId}   查询账变流水（分页）

POST   /modules/credits/grant                  发放积分（内部接口，供其他模块调用）
POST   /modules/credits/deduct                 扣减积分（内部接口）

POST   /modules/credits/expiry/trigger         触发过期批处理（定时任务调用）
POST   /modules/credits/quota/reset            触发月度额度重置（定时任务调用）
```

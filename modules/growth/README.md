# Module: Growth（增长 & 裂变）

通过邀请返利、分享激励和限时推广活动驱动用户增长。所有奖励发放通过 DurableFlow 编排，确保奖励条件严格校验、奖励发放可追溯、防止刷奖。

---

## 包含的工作流

| Workflow | 触发时机 | 步骤数 |
|---|---|---|
| `referral-reward` | 被邀请人完成触发条件 | 6 |
| `share-reward` | 被分享者完成指定行为 | 5 |
| `promotion-join` | 用户参与限时推广活动 | 4 |
| `promotion-settlement` | 推广活动结束时批量触发 | 5 |

---

## 工作流详情

### 1. 邀请好友返利 `referral-reward`

邀请链路：用户 A 分享邀请码 → 用户 B 注册 → B 完成首次付费 → AB 各得奖励。

```
步骤 1  validate-referral-relationship  校验邀请关系：
         - 邀请码有效
         - B 是新用户（注册时间在邀请码创建后）
         - A 和 B 不是同一人
         - A 的邀请次数未超上限
步骤 2  await-trigger-condition         等待触发条件：B 完成首次付费（轮询，超时 30 天）
步骤 3  validate-trigger-event          二次确认触发条件真实完成（防刷）
步骤 4  grant-referee-reward            给被邀请人 B 发奖励（积分 + 首月折扣）
步骤 5  grant-inviter-reward            给邀请人 A 发奖励（积分）
步骤 6  record-referral-completion      写邀请完成记录，更新邀请统计
```

**关键业务规则：**
- 每人最多邀请 20 人获得奖励（防刷号）
- 邀请奖励只在 B 付费后发放，纯注册不奖励
- 步骤 4、5 使用幂等 Key，防止网络重试导致重复发奖
- 邀请关系在注册时绑定，30 天内完成付费有效

---

### 2. 分享返利 `share-reward`

用户分享对话内容或活动页面，被分享者产生指定行为后，分享者获得奖励。

```
步骤 1  record-share-event         记录分享行为（userId + shareType + targetId）
步骤 2  generate-share-token       生成唯一分享 token（防重放）
步骤 3  await-share-conversion     等待转化：被分享者点击 + 完成指定行为（超时 7 天）
步骤 4  validate-conversion        校验转化真实性（IP 去重、设备指纹）
步骤 5  grant-share-reward         给分享者发奖励
```

**分享类型 & 奖励配置：**
| 分享类型 | 触发条件 | 奖励 |
|---|---|---|
| 分享对话 | 被分享者注册 | +20 积分 |
| 分享活动页 | 被分享者参与活动 | +50 积分 |
| 分享邀请码 | 被邀请者付费（走 referral-reward） | — |

---

### 3. 参与限时推广 `promotion-join`

用户参与运营配置的限时推广活动（如双11 积分翻倍活动）。

```
步骤 1  validate-promotion-eligibility  校验活动资格：
         - 活动在有效期内
         - 用户符合参与条件（会员等级、注册时间等）
         - 用户未超过参与次数上限
步骤 2  record-participation            写参与记录
步骤 3  execute-promotion-benefit       执行活动利益（积分倍率、抽奖加成等）
步骤 4  send-join-notify               通知用户参与成功
```

---

### 4. 推广活动结算 `promotion-settlement`

活动结束后，对排行榜型或目标达成型活动进行统一结算。

```
步骤 1  freeze-participation-data  冻结参与数据（防止结算期间数据变动）
步骤 2  calculate-rankings         计算排名 / 达标情况
步骤 3  generate-reward-list       生成奖励发放清单
步骤 4  batch-grant-rewards        批量发放奖励（分批，每批 100 人）
步骤 5  publish-results            公布活动结果、通知获奖用户
```

---

## REST API 设计

```
POST   /modules/growth/referral/generate-code     生成邀请码
GET    /modules/growth/referral/code/{userId}      获取我的邀请码
GET    /modules/growth/referral/records/{userId}   查询我的邀请记录（谁注册、奖励状态）

POST   /modules/growth/share/record               记录分享行为（触发 share-reward workflow）
GET    /modules/growth/share/token/{token}         分享链接落地（记录被分享者点击）

GET    /modules/growth/promotions                  查询当前有效推广活动列表
POST   /modules/growth/promotions/{id}/join       参与推广活动
GET    /modules/growth/promotions/{id}/leaderboard 查询活动排行榜

POST   /modules/growth/promotions/{id}/settle     触发活动结算（管理员调用）
```

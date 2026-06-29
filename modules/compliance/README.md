# Module: Compliance（内容 & 合规）

处理 AI 内容审核、用户投诉和数据合规请求（GDPR/个人信息保护法）。通过 DurableFlow 确保审核流程有完整的操作记录，每个决策可追溯。

---

## 包含的工作流

| Workflow | 触发时机 | 步骤数 |
|---|---|---|
| `content-moderation` | 用户发送 AI 对话前 / 后 | 5 |
| `complaint-handling` | 用户提交投诉 | 6 |
| `data-export` | 用户申请数据导出（GDPR）| 6 |
| `data-deletion-verify` | 账户注销前的合规校验 | 3 |

---

## 工作流详情

### 1. AI 内容审核 `content-moderation`

对用户输入（或 AI 输出）进行安全校验，决定是否允许通过。

```
步骤 1  keyword-precheck          关键词预检（本地敏感词库，<5ms）
步骤 2  ai-moderation-api         调用外部 AI 审核 API（色情/暴力/政治分类）
步骤 3  evaluate-moderation-result 综合评分决策：
         - 分数 < 0.3：通过
         - 分数 0.3-0.7：进入人工复核队列
         - 分数 > 0.7：直接拒绝
步骤 4  handle-high-risk          高风险内容：拒绝响应 + 记录违规 + 通知用户
步骤 5  queue-for-human-review    中风险内容：写入人工审核队列，异步处理
```

**关键业务规则：**
- 步骤 1、2 有严格超时（分别 10ms、500ms），超时直接通过（不阻塞用户）
- 多次被拒的用户自动触发 `account-suspension` workflow（超过 N 次）
- 审核记录保留 90 天

---

### 2. 用户投诉处理 `complaint-handling`

用户对 AI 回答、其他用户行为或平台规则提出投诉。

```
步骤 1  validate-complaint         校验投诉内容完整性（类型、描述、附件）
步骤 2  auto-classify-complaint    自动分类：
         - ai_quality（AI 回答质量差）
         - privacy（隐私问题）
         - abuse（滥用 / 骚扰）
         - billing（账单争议）
         - other
步骤 3  assign-to-handler          按分类分配处理人（写到处理队列）
步骤 4  await-handler-decision     等待处理人操作（超时 72h 自动升级）
步骤 5  execute-decision           执行决策结果：
         - 投诉成立：奖励用户积分补偿 + 对被投诉方采取措施
         - 投诉不成立：通知申诉渠道
步骤 6  send-complaint-result      通知投诉人处理结果
```

**自动升级规则：**
- 72h 未处理 → 自动分配给高级处理人
- 120h 未处理 → 自动通知管理员
- billing 类型投诉优先级最高，24h 内必须处理

---

### 3. 用户数据导出 `data-export`（GDPR）

用户申请导出个人数据，30 天内必须响应（中国个人信息保护法同样要求）。

```
步骤 1  validate-export-request    校验申请（用户身份确认、防刷：同一用户 30 天内只能申请 1 次）
步骤 2  notify-request-received    通知用户申请已受理（告知预计完成时间）
步骤 3  collect-user-data          异步收集所有相关数据：
         - 账户信息、对话历史、交易记录、任务记录、签到记录
步骤 4  package-export-file        打包为 ZIP 文件（JSON 格式），生成下载 token
步骤 5  send-download-link         发送包含下载链接的邮件（链接 7 天有效）
步骤 6  schedule-link-expiry       7 天后自动删除导出文件和 token
```

**关键业务规则：**
- 响应时间不超过 30 天（法规要求）
- 下载链接仅对本人有效（需登录后验证 token 归属）
- 导出文件不含密码、支付卡号等高度敏感字段

---

### 4. 注销前合规校验 `data-deletion-verify`

账户注销流程的前置校验步骤（由 `user-lifecycle` 模块的 `account-deletion` workflow 调用）。

```
步骤 1  check-pending-complaints   是否有未结投诉（被投诉未处理完，不允许注销）
步骤 2  check-active-subscription  是否有活跃订阅（需先取消订阅，或等到期）
步骤 3  check-unredeemed-rewards   是否有未领取奖励（提醒用户领取，给 7 天窗口）
```

---

## REST API 设计

```
POST   /modules/compliance/moderation              触发内容审核（AI 服务调用）
GET    /modules/compliance/moderation/{runId}      查询审核结果

POST   /modules/compliance/complaints              提交投诉
GET    /modules/compliance/complaints/{userId}     查询我的投诉记录
PUT    /modules/compliance/complaints/{id}/resolve 处理人提交处理结果（内部）

POST   /modules/compliance/data-export             申请数据导出
GET    /modules/compliance/data-export/{token}     下载导出文件（需登录验证）
GET    /modules/compliance/data-export/status/{userId} 查询申请状态

GET    /modules/compliance/violations/{userId}     查询用户违规记录（管理员接口）
```

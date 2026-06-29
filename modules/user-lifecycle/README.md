# Module: User Lifecycle（用户生命周期）

管理用户从注册到注销的完整生命周期。确保每个关键节点（激活、封禁、注销）都有持久化状态和可审计的执行历史。

---

## 包含的工作流

| Workflow | 触发时机 | 步骤数 |
|---|---|---|
| `user-activation` | 新用户注册后 | 6 |
| `account-deletion` | 用户申请注销 | 7 |
| `account-suspension` | 系统/管理员触发 | 4 |
| `account-reinstatement` | 封禁解除 | 3 |

---

## 工作流详情

### 1. 新用户激活 `user-activation`

用户注册后自动触发，确保账户初始化的每一步都可追溯、可重试。

```
步骤 1  create-profile        创建用户基础信息记录
步骤 2  send-verify-email     发送邮箱验证邮件（含验证链接）
步骤 3  await-verification    等待用户点击验证（轮询 or webhook 通知，超时 24h）
步骤 4  init-credit-account   初始化积分账户（余额=0）
步骤 5  grant-welcome-credits 发放新手积分礼包
步骤 6  send-welcome-notify   推送欢迎通知（站内信 + Push）
```

**关键业务规则：**
- 步骤 3 超时 24h 未验证 → 发送提醒邮件，再等 24h → 仍未验证 → 标记为待激活，允许重新发送验证邮件
- 步骤 5 失败（积分服务不可用）→ 最多重试 3 次，间隔 30s
- 步骤 6 失败不阻塞整体流程（通知是非关键路径）

---

### 2. 账户注销 `account-deletion`

用户主动申请删除账户，需要二次确认和数据归档，不可逆操作严格保序。

```
步骤 1  validate-deletion-request  校验申请合法性（账户状态正常、无未结订单）
步骤 2  send-confirm-email         发送注销确认邮件（用户需在 7 天内点击确认）
步骤 3  await-user-confirm         等待用户确认（超时 7 天自动取消申请）
步骤 4  freeze-account             冻结账户（禁止登录、不可新增操作）
步骤 5  archive-user-data          归档用户数据（导出到冷存储）
步骤 6  purge-personal-data        删除个人敏感信息（姓名、手机、邮箱置空）
步骤 7  send-deletion-complete     发送注销完成通知
```

**关键业务规则：**
- 步骤 1 如有未结订单（未完成的订阅扣款等）→ 拒绝申请，返回原因
- 步骤 5 和 步骤 6 之间有 30 天冷静期（可配置），期间可撤销
- 步骤 5、6 失败必须重试，不允许跳过（数据合规要求）

---

### 3. 账户封禁 `account-suspension`

管理员或系统风控触发，对违规用户执行封禁流程。

```
步骤 1  record-suspension-reason  记录封禁原因和证据快照
步骤 2  suspend-account           更新账户状态为 suspended（禁止登录）
步骤 3  revoke-active-sessions    撤销所有有效 JWT / Session
步骤 4  send-suspension-notify    通知用户（邮件 + 站内信，含申诉渠道）
```

**关键业务规则：**
- 封禁分级：临时（N 天）/ 永久，配置在 workflow input 里
- 临时封禁到期后自动触发 `account-reinstatement` workflow
- 步骤 2、3 必须原子完成，不允许只封号不撤 Session

---

### 4. 账户解封 `account-reinstatement`

临时封禁到期或管理员审核通过后触发。

```
步骤 1  validate-reinstatement  校验解封条件（到期或审核通过）
步骤 2  restore-account         恢复账户状态为 active
步骤 3  send-reinstatement-notify 通知用户账户已恢复
```

---

## REST API 设计

```
POST   /modules/user-lifecycle/activation          触发新用户激活 workflow
GET    /modules/user-lifecycle/activation/{runId}  查询激活状态

POST   /modules/user-lifecycle/deletion            发起账户注销申请
PUT    /modules/user-lifecycle/deletion/{runId}/confirm  用户确认注销
DELETE /modules/user-lifecycle/deletion/{runId}    撤销注销申请

POST   /modules/user-lifecycle/suspension          触发账户封禁
POST   /modules/user-lifecycle/reinstatement       触发账户解封
```

所有接口返回 `runId`，调用方通过 `GET /api/runs/{runId}` 查询执行进度。

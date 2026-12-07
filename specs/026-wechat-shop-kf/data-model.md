# Data Model: 微信小店自研客服接入

## WeChatShopAccount

表：`wechat_shop_accounts`，迁移 106，运行期 AutoMigrate 同步登记。

| 字段 | 类型 / 约束 | 说明 |
|---|---|---|
| id | uint，主键自增 | 回调 URL 的 account_id，全局定位账号 |
| tenant_id | uint，非空，索引 | 权威租户归属；沿用当前账号表默认租户兼容口径 |
| owner_user_id | uint，默认 0 | 负责人 |
| account_name | varchar(100)，非空 | 店铺显示名 |
| app_id | varchar(64)，非空，索引 | 小店 AppID；解密尾部必须与此一致 |
| app_secret | varchar(200)，非空，JSON 不返回 | stable_token 凭证密钥 |
| token | varchar(200)，非空，JSON 不返回 | 回调 Token |
| aes_key | varchar(200)，非空，JSON 不返回 | 43 位 EncodingAESKey |
| ai_agent_enabled | bool，默认 false | AI 双守门控依据 |
| status | int，默认 1 | 账号启停；回调读取要求启用 |
| created_at / updated_at | timestamptz | 审计时间 |

### 校验与关系

- 一个账号必须归属一个租户；未知 ID、非法 ID 或停用账号 fail-closed。
- 不与 `wecom_cs_accounts`、`wechat_accounts` 或 `integration_accounts` 共用密钥。
- AppID 只用于身份与凭证；消息中的 `ToUserName` 是另一语义，不互相替代。
- 真实密钥不进入 fixture、日志和 API 响应。

## 入站 MessageEvent / MessageHub（复用现有模型）

- `Channel = wechatshop`，`AccountID = 账号主键字符串`。
- `EventID / MsgID = wechatshop_<官方 msg_id>`。
- `SenderID = FromUserName`，`ConversationID = FromUserName`，`IsGroup = false`。
- `EventType = message.received` 仅限 `EVENT_TYPE_SEND_MSG`。
- `MsgType` 映射：text→text；image→image；video→video；file→file；voice→audio；product_share/order_share/reference→card 或 text（reference 有正文时保留正文）。
- `Extra` 保存原始类型、union_id、小店 UserName、cos_url、product_id、order_id、语音翻译状态等已取证字段。
- 缺 `msg_id`、缺 OpenID、外层事件不匹配、非客户事件均不得伪造客户消息。

## 出站事实（复用现有模型）

- 请求：`request_id` 由出站记录稳定派生，保证同一出站记录重试时复用；`open_id` 从入站 SenderID 或显式 ReceiverID 获取。
- 成功：平台 `errcode=0` 且返回 `msg_id` 时记录平台消息 ID。
- 失败：窗口／次数／会话结束为不可重试；鉴权、参数、风控不可盲目重试；网络和平台系统错误按既有分类恢复。

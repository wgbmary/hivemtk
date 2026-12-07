# Tasks: 微信小店自研客服接入

**Input**: Design documents from `/specs/026-wechat-shop-kf/`

**Prerequisites**: `spec.md`、`plan.md`、`research.md`、`data-model.md`、`contracts/callback-and-send.md`、`quickstart.md`

**Constraint**: `tasks.md` 是唯一施工清单；每个任务按规格／上下文／数据结构／架构／数据流向／逻辑图／验收七字段执行。所有 Go 命令在 `user-server/` 下执行；本轮不部署、不提交、不推送、不切正式店铺。

## Phase 1: Setup

- [x] T001 固化官方契约与功能规格，文件 `specs/026-wechat-shop-kf/{spec.md,research.md,plan.md,data-model.md,contracts/callback-and-send.md,quickstart.md}`
  - 规格：明确入站、人工文本出站、幂等、租户隔离、AI 默认关闭和真实验收边界。
  - 上下文：小店与企微客服协议独立，正式店铺当前仍为平台客服工具模式。
  - 数据结构：账号、客户消息、人工回复三类业务实体。
  - 架构：复用现有 webhook ingress 与 sender，不新建消息中台。
  - 数据流向：官方文档 → 规格 → 契约 → 可测试任务。
  - 逻辑图：`协议证据 → 业务场景 → 功能要求 → 验收判据`。
  - 验收：规格质量清单全勾，无未解决澄清项；不切换店铺、不部署。

## Phase 2: Foundational

- [x] T002 新增小店账号模型、迁移与仓储，文件 `user-server/internal/model/wechat_shop.go`、`user-server/internal/repository/wechat_shop_account.go`、`migrations/106_wechat_shop_accounts.sql`、`migrations/047_pg_enums.sql`、`user-server/internal/pkg/db/migrate.go`、`user-server/internal/model/module_tables.go`
  - 规格：独立保存租户、店铺名、AppID、AppSecret、Token、EncodingAESKey、状态和默认 false 的 AI 开关；密钥 JSON 不回显。
  - 上下文：不得复用 `wecom_cs_accounts`；当前最大迁移号为 105。
  - 数据结构：`wechat_shop_accounts` 字段及约束严格按 `data-model.md`。
  - 架构：Model 纯结构；Repository 提供 Create/GetByID/Update；AutoMigrate 与模块表登记齐全。
  - 数据流向：配置记录 → 账号表 → Service 按全局 ID 读取 → 回调租户反查。
  - 逻辑图：`账号 ID → 独立账号表 → tenant_id / 密钥`。
  - 验收：模型／迁移一致，枚举含 `wechatshop`，无 Secret fixture 或真实密钥；对应模型迁移检查通过。

## Phase 3: User Story 1 - 店铺客户消息进入统一接待 (P1) 🎯 MVP

**Goal**: 安全接收小店客户消息并进入统一收件箱。

**Independent Test**: 固定密文与模拟 HTTP 请求证明验签、解密、归属、过滤和幂等，无需出站或 AI。

- [x] T003 [US1] 先写并运行失败的协议安全测试，文件 `user-server/internal/channelbot/wechatshop/wechatshop_test.go`、`user-server/internal/channelbot/wechatshop/inbound_test.go`
  - 规格：覆盖 GET 三字段官方案例、POST 四字段、错签、AES 解密、错误 AppID、非法填充、缺 msg_id/OpenID、非客户事件和全消息类型。
  - 上下文：GET `signature` 与 POST `msg_signature` 不可混用；只认 `EVENT_TYPE_SEND_MSG`。
  - 数据结构：全部使用虚构密钥与 OpenID；测试内构造 AES 向量。
  - 架构：只测协议包，不依赖 Service、DB 或真实微信。
  - 数据流向：密文 fixture → 验签／解密 → 客户消息归一结果。
  - 逻辑图：`伪造/合法报文 → 拒绝或 InboundMessage`。
  - 验收：实现前测试因包／函数缺失而失败；记录 RED 输出。

- [x] T004 [US1] 实现回调协议与入站归一，文件 `user-server/internal/channelbot/wechatshop/wechatshop.go`、`user-server/internal/channelbot/wechatshop/inbound.go`
  - 规格：SHA-1 常量时间验签；Base64(EncodingAESKey+"=")；AES-256-CBC/PKCS#7；校验明文长度和尾部 AppID；解析官方事件。
  - 上下文：协议算法取自 `research.md` R1/R2，不能调用企微发送接口。
  - 数据结构：`Envelope`、`Message`、`TextBody`、媒体／卡片结构和 `ToInbound`。
  - 架构：纯协议层仅依赖标准库、`channelbot/core`、`protocolhash` 和 Model。
  - 数据流向：密文 → 明文 JSON → 客户事件白名单 → `core.InboundMessage`。
  - 逻辑图：`签名错→拒绝；AppID 错→拒绝；非客户→nil；客户文本→消息`。
  - 验收：T003 全绿；非客户、未知类型和缺字段无伪造消息。

- [x] T005 [US1] 先写并运行失败的回调与统一入站测试，文件 `user-server/internal/service/webhook_channel_wechatshop_test.go`、`user-server/internal/controller/webhook_wechatshop_test.go`
  - 规格：有效客户消息进 ingress；重投幂等；错误签名、错误 AppID、未知账号、跨租户、停用账号均不落库；成功 POST 正文为 `success`。
  - 上下文：复用 `WebhookTenantBinding` 与 `bindCallbackTenant`，不回落默认租户。
  - 数据结构：账号 ID 为数值主键；消息 ID 为 `wechatshop_<msg_id>`；会话与 Sender 均为 OpenID。
  - 架构：Controller→Service→Repository；Controller 不访问 DB。
  - 数据流向：GET/POST→租户绑定→Receive 持久化→队列→dispatch→InboxIngress。
  - 逻辑图：`非法请求→4xx/零写入；合法请求→durable event→ingress→success`。
  - 验收：实现前 RED 有记录；DB-gated 用例若缺密码明确 skipped，不冒充通过。

- [x] T006 [US1] 接通小店 webhook、显式 GET/POST 路由与统一 ingress，文件 `user-server/internal/service/webhook_channel_wechatshop.go`、`user-server/internal/service/webhook.go`、`user-server/internal/controller/webhook.go`、`user-server/internal/router/route_policy_gate_test.go`、`user-server/internal/router/cross_tenant_scan_test.go`
  - 规格：显式 `/api/webhook/wechatshop/:account_id`；GET 原样 echostr；POST 按平台协议回 `success`；能力、验签、解析、分发、账号表五处登记一致。
  - 上下文：通用 `response.Envelope` 不符合小店成功回包，必须在专用 Controller 方法短路。
  - 数据结构：`ChannelWeChatShop = "wechatshop"`，账号权威表 `wechat_shop_accounts`。
  - 架构：Controller 仅绑定参数和响应；Service 做解密、过滤和 `ingressPlatformInbound`。
  - 数据流向：平台→持久化队列→解密→客户事件→统一收件箱；失败保持未处理供恢复。
  - 逻辑图：`Receive→ParsePayload(信封)→dispatchWeChatShop(解密)→Ingress`。
  - 验收：T005 可用测试全绿；路由策略／跨租户扫描登记完整；无内联 handler。

## Phase 4: User Story 2 - 人工文本回复送达店铺客户 (P2)

**Goal**: 人工回复正确定向客户，成功有回执，失败不伪装成功。

**Independent Test**: `httptest` 假微信同时模拟 stable_token 与 sendmsg，无需真实客户。

- [x] T007 [US2] 先写并运行失败的凭证与发送测试，文件 `user-server/internal/channelbot/wechatshop/client_test.go`、`user-server/internal/service/outbound_impl_wechatshop_test.go`
  - 规格：验证 `client_credential`、`force_refresh=false`、缓存一次、稳定 request_id、open_id、text.content、msg_id 和业务码错误分类。
  - 上下文：48h／5 条／结束会话／风控不可重试；网络与系统错误按现有退避。
  - 数据结构：`SendMsgReq{RequestID,OpenID,MsgType,Text}`；`Error{ErrCode,ErrMsg,Op}`。
  - 架构：协议 Client 返回结构化事实，Service sender 映射 ChannelError。
  - 数据流向：人工回复→账号凭证→stable_token→sendmsg→OutboundResult/Fail。
  - 逻辑图：`有效 token 缓存→发送；errcode=0→回执；非零→分类失败`。
  - 验收：实现前 RED 有记录；覆盖 10190008/09/10/13、鉴权、网络和 HTTP 200 业务失败。

- [x] T008 [US2] 实现 AccessToken 客户端和人工文本 sender，文件 `user-server/internal/channelbot/wechatshop/client.go`、`user-server/internal/service/outbound_sender_wechatshop.go`、`user-server/internal/service/outbound_impl_wechatshop.go`、`user-server/internal/service/channel_error.go`
  - 规格：POST `/cgi-bin/stable_token` 与 `/channels/ec/commkf/sendmsg`；有效缓存提前 5 分钟失效；出站 request_id 对同一 Hub 稳定。
  - 上下文：官方发送字段不是企微 `touser/open_kfid/msgtype`；不能只按 HTTP 状态判成功。
  - 数据结构：按 `contracts/callback-and-send.md`；支持 text 即可，不猜富媒体出站。
  - 架构：注册 `ChannelWeChatShop` sender；缺账号、Secret、OpenID 时调用平台前失败。
  - 数据流向：`sendOutbound→wechatshopSender→GetToken→SendMsg→msg_id`。
  - 逻辑图：`缓存命中→复用；未命中→普通模式取凭证；窗口错→window_expired`。
  - 验收：T007 全绿；连续两次发送只取一次 token；错误码表和重试语义有测试。

## Phase 5: User Story 3 - 安全接入现有私域运营流程 (P3)

**Goal**: 复用线索、待办与人工运营，AI 默认关闭，能力声明真实。

**Independent Test**: 默认开关不触发 AI，直连发掘集合和能力注册表覆盖新渠道。

- [x] T009 [US3] 先写并运行失败的 AI 与能力一致性测试，文件 `user-server/internal/service/webhook_wechatshop_ai_test.go`、`user-server/internal/channelcaps/channelcaps_test.go`、`user-server/internal/channelgw/normalize_test.go`、`user-server/internal/service/outbound_registry_parity_test.go`、`user-server/internal/service/webhook_batchc_d03_route_contract_test.go`
  - 规格：AI 默认关闭且显式开启才放行；model／manifest／capregistry／DirectMineChannels／sender 五处一致。
  - 上下文：`shouldTriggerAI` 默认分支当前会放行，新渠道必须显式加入两个开关函数。
  - 数据结构：`AIAgentEnabled=false`、`Status=1`、渠道 canonical `wechatshop`。
  - 架构：只登记实际实现的入站类型与文本出站，不宣称评论或富媒体出站。
  - 数据流向：客户消息→账号 AI 门控→人工／现有线索待办；能力表由 manifest 生成。
  - 逻辑图：`AI=false→不回复；AI=true+Status=1→沿用既有触发`。
  - 验收：实现前新增断言 RED；登记后 parity、normalize、manifest 测试转绿。

- [x] T010 [US3] 实现 AI 双守门控和渠道能力登记，文件 `user-server/internal/service/webhook_ai.go`、`user-server/internal/channelcaps/manifests.go`、`user-server/internal/capregistry/channels.go`、`user-server/internal/channelgw/registry.go`、`user-server/docs/channel-capabilities.md`
  - 规格：小店账号 AI 默认关闭；加入 DirectMineChannels；manifest 注明 48h／5 条与只人工文本出站。
  - 上下文：线索发掘、统一收件箱与待办复用既有接缝，不复制业务管线。
  - 数据结构：入站 text/image/audio/video/file/card，出站 text；附件只透传 URL，未下载。
  - 架构：声明包只描述代码事实；文档由 `UPDATE_GOLDEN=1 go test ./internal/channelcaps/` 生成。
  - 数据流向：manifest/capregistry→能力文档；账号开关→AI 触发判定。
  - 逻辑图：`统一入站→人工接待/线索待办；AI 开关→既有 SalesEngine`。
  - 验收：T009 全绿；能力文档新鲜度通过；不新增厂商域名到扩展源码。

## Phase 6: Polish & Cross-Cutting

- [ ] T011 运行并记录完整本地门禁，文件 `specs/026-wechat-shop-kf/converge.md`
  - 规格：对应包测试、`go build ./...`、`go vet ./...`、gofmt、layer/model/enum、`make lint`、API 验证脚本存在性与结果全部实测。
  - 上下文：测试库缺密码属于环境门， skipped 不得写成通过；API 脚本缺失不得静默跳过。
  - 数据结构：逐条记录命令、退出码、关键输出、skipped 和真实未执行项。
  - 架构：检查五层边界、租户隔离、业务码和回包协议。
  - 数据流向：代码→包测→跨包测→构建／静态门→收敛报告。
  - 逻辑图：`任一失败→修复后重跑；环境缺项→显式保留`。
  - 验收：本地可执行项全绿或明确阻断原因；没有真实收发不得宣称生产验收。

- [ ] T012 更新部署记录和两份操作说明书，文件 `HiveMtk 阿里云试点部署记录.md`、`交付资料/贵捷销冠图文说明书_2026-11-19/贵捷销冠_HiveMtk图文操作说明书_2026-11-19.md`、`_staging_manual/贵捷销冠_HiveMtk图文操作说明书_2026-11-19.md`
  - 规格：写明本地适配范围、独立凭证、回调路径、AI 默认关闭、正式店铺切换风险和真实验收缺口。
  - 上下文：工作区文档在仓库外；两份 Markdown 必须一致，HTML 由 `_staging_manual/build_html.py` 重建。
  - 数据结构：不包含 AppSecret、Token、EncodingAESKey、AccessToken。
  - 架构：只更新成品文档，不把 `.build` 或 `_staging_manual` 作为交付链接。
  - 数据流向：实测结果→部署记录→说明书→HTML→一致性校验。
  - 逻辑图：`事实→文档→构建→cmp`。
  - 验收：构建成功、`cmp` 一致、新限制和接入状态可检索；不宣称已上线。

- [ ] T013 真实店铺部署与端到端验收，文件 `specs/026-wechat-shop-kf/converge.md`
  - 规格：另获授权后在备用／测试店铺部署迁移、配置真实回调、完成地址验证、客户入站与人工回复，再决定正式店铺切换。
  - 上下文：本轮无部署、真实回调配置和真实客户消息授权。
  - 数据结构：记录 account_id、官方 msg_id、回包 msg_id、时间与证据；密钥脱敏。
  - 架构：不改变代码，只执行发布／配置／验收并保留回滚方案。
  - 数据流向：测试微信→小店→HiveMtk→人工回复→测试微信。
  - 逻辑图：`部署→GET 验证→POST 入站→人工出站→真实收件确认`。
  - 验收：未实际执行为 `not-run`；完成前功能状态保持“本地适配及测试完成”。

## Dependencies & Execution Order

- T001→T002→T003→T004→T005→T006→T007→T008→T009→T010→T011→T012；T013 为外部验收门。
- 每个故事先测试 RED 后实现 GREEN；共享文件按任务顺序串行修改。
- MVP 为 T001–T006；完整本地范围为 T001–T012；生产完成必须另有 T013 证据。

## Parallel Opportunities

- 本任务由主执行者串行完成，不使用子智能体。
- T003 的两个协议测试文件、T005 的 Service／Controller 测试文件、T007 的 Client／Service 测试文件可在不同编辑会话并行；本执行不并行，避免共享夹具漂移。

## Implementation Strategy

1. 先完成账号与协议底座，再交付可独立验证的入站 MVP。
2. 加入人工文本出站并验证窗口／额度错误。
3. 最后接 AI 默认关闭、能力声明和全量门禁。
4. 本地收敛后更新文档；真实店铺上线单独验收，不与本地结果混淆。

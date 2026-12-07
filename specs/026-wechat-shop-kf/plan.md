# Implementation Plan: 微信小店自研客服接入

**Branch**: `026-wechat-shop-kf`（规格标识；不新建或切换 git 分支） | **Date**: 2026-11-30 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/026-wechat-shop-kf/spec.md`

## Summary

新增独立 `wechatshop` 直连渠道：协议层实现微信小店 GET 地址验证、POST 四字段验签、AES-256-CBC 解密与 AppID 校验、稳定版 AccessToken 缓存及客服文本发送；服务层把 `EVENT_TYPE_SEND_MSG` 客户事件归一到既有 `InboxIngressService`，复用统一收件箱、线索与待办流程，并注册人工文本 sender。独立账号表和迁移保存店铺凭证，AI 默认关闭。正式店铺模式切换、生产部署和真实客户验收不在本轮授权内。

## Technical Context

**Language/Version**: Go 1.26.0，toolchain go1.26.11

**Primary Dependencies**: Gin、GORM、既有 `channelbot/core`、`InboxIngressService`、`RegisterChannelSender`；协议密码学仅使用标准库和既有 `protocolhash`

**Storage**: PostgreSQL；新增 `wechat_shop_accounts`，迁移 106；运行期模型登记到 AutoMigrate

**Testing**: Go 包级 `httptest`／固定加密向量、Service 分发与错误分类测试、Controller 路由契约测试、DB-gated 全链路测试；`go build ./...`、`go vet ./...`、架构与迁移门禁

**Target Platform**: 现有 Linux 服务端；本轮只改本地工作副本

**Project Type**: 现有 Web 服务的后端渠道适配

**Performance Goals**: 有效 AccessToken 缓存复用，提前 5 分钟过期；回调沿用既有持久化队列与恢复扫描，不新增轮询或常驻 goroutine

**Constraints**: 五层架构、多租户 fail-closed、POST 只认安全模式、按业务码判成败、密钥不回显、AI 默认关闭、不得向真实客户发测试消息、不得部署或提交推送

**Scale/Scope**: 单渠道入站全类型识别与人工文本出站；不做评论采集、富媒体出站、账号管理前端、生产切换

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **五层架构**：协议在 `channelbot/wechatshop`；Controller 只处理 HTTP；Service 编排；Repository 只访问账号表；Model 纯结构。Router 仅登记显式 GET/POST 路由。
- **多租户**：沿用 `WebhookTenantBinding` 与 `bindCallbackTenant`，账号表是权威归属源，未知账号拒绝。
- **外部业务码**：`stable_token` 与 `sendmsg` 都解析 `errcode`，HTTP 200 不等于成功。
- **验证纪律**：模拟平台与真实店铺验收分开记录；DB 环境缺失明确 skipped，不冒充全绿。
- **API 契约**：显式回调路径遵循 `/api/webhook/wechatshop/:account_id`；成功响应按微信平台协议返回 `success`，失败保持非 2xx。
- **提交约束冲突**：仓库自动提交／推送条款与本轮用户授权边界冲突时，本轮不 commit、不 push、不部署。
- **无违规豁免**：无需 Complexity Tracking。

## Project Structure

### Documentation (this feature)

```text
specs/026-wechat-shop-kf/
├── spec.md
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   └── callback-and-send.md
├── checklists/requirements.md
├── tasks.md
└── converge.md
```

### Source Code (repository root)

```text
migrations/
├── 047_pg_enums.sql
└── 106_wechat_shop_accounts.sql
user-server/internal/
├── channelbot/wechatshop/
│   ├── wechatshop.go
│   ├── inbound.go
│   └── *_test.go
├── channelcaps/manifests.go
├── channelgw/registry.go
├── capregistry/channels.go
├── controller/
│   ├── webhook.go
│   └── webhook_wechatshop_*_test.go
├── model/
│   ├── message_event.go
│   ├── module_tables.go
│   └── wechat_shop.go
├── repository/wechat_shop_account.go
├── router/{route_policy_gate_test.go,cross_tenant_scan_test.go}
├── service/
│   ├── webhook.go
│   ├── webhook_ai.go
│   ├── webhook_channel_wechatshop.go
│   ├── outbound_sender_wechatshop.go
│   ├── outbound_impl_wechatshop.go
│   └── *_wechatshop*_test.go
└── pkg/db/migrate.go
```

**Structure Decision**: 复用当前产品仓既有后端结构；没有前端、移动端、新服务或独立部署单元。

## Phase 0 / Phase 1 结论

官方协议、事件过滤、凭证、发送窗口和模式互斥均已取得官方文档证据；没有未解决的 `NEEDS CLARIFICATION`。详见 [research.md](research.md)、[data-model.md](data-model.md)、[contracts/callback-and-send.md](contracts/callback-and-send.md) 与 [quickstart.md](quickstart.md)。

## 回滚与上线边界

- 代码回滚可移除显式路由与 sender 注册；账号表和枚举增量保留，不删历史业务数据。
- 生产上线必须先部署并迁移，再在备用／测试店铺配置回调和验证；正式店铺切换需超级管理员另行执行。
- 未做真实验收前只能宣称“本地适配及测试完成”，不能宣称生产链路已上线。

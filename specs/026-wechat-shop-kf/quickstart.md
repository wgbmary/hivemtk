# Quickstart: 微信小店自研客服本地验证

## 前置

- 只使用虚构 AppID、AppSecret、Token、EncodingAESKey、OpenID 和 msg_id。
- 不连接真实微信小店，不向真实客户发消息，不切换正式店铺模式。
- 所有 Go 命令在 `user-server/` 下执行；需要真实 PostgreSQL 的全链路用例必须显式提供 `POSTGRES_TEST_PASSWORD`，否则按环境门记录 skipped。

## 1. 协议与安全

运行：

```bash
go test ./internal/channelbot/wechatshop/ -count=1
```

预期：GET 三字段官方案例、POST 四字段签名、错误签名、AES 解密、错误 AppID、非法填充、事件解析、非客户过滤、文本／媒体／卡片映射全部通过。

## 2. 入站接缝与租户拒绝

运行：

```bash
go test ./internal/service/ -run 'WeChatShop|WebhookInbound|EveryInboundChannelHasSender' -count=1
go test ./internal/controller/ -run 'WeChatShop' -count=1
```

预期：有效客户事件进入统一 ingress；同 msg_id 重投幂等；未知账号／跨租户 fail-closed；非客户事件无客户消息副作用；AI 默认关闭；成功 POST 正文为 `success`。

## 3. 人工出站

协议包与 Service 测试中的模拟平台应断言：

- stable_token 请求使用 `client_credential` 且 `force_refresh=false`。
- 两次发送只取一次有效凭证。
- sendmsg 携带正确 open_id、稳定 request_id 和文本。
- 成功保存 msg_id；48h、5 条、结束会话、风控、鉴权和网络错误分类正确。

## 4. 跨包与架构门

```bash
gofmt -l internal/channelbot/wechatshop internal/model/wechat_shop.go internal/repository/wechat_shop_account.go internal/service/webhook_channel_wechatshop.go internal/service/outbound_sender_wechatshop.go internal/service/outbound_impl_wechatshop.go internal/controller/webhook.go
go test ./internal/channelcaps/ ./internal/capregistry/ ./internal/channelgw/ -count=1
go build ./...
go vet ./...
python3 scripts/check-layer-boundary.py
python3 scripts/check_model_migration.py
bash scripts/check-enum-consistency.sh
make lint
```

任一命令未执行或失败必须如实记录；不得以局部测试代替完整门禁。

## 5. 真实验收（本轮不执行）

另行获得部署与正式变更授权后：先在备用／测试店铺部署迁移、配置消息推送、完成地址验证，再由测试微信发一条消息并由人工回复。记录店铺、账号 ID、官方 msg_id、回包 msg_id、时间和截图；随后才由超级管理员决定是否切换正式店铺。未做这些步骤时状态只能是“本地适配及测试完成”。

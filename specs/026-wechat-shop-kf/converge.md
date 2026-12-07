# 微信小店自研客服本地收敛记录

检查日期为 2026-12-07。

## 已通过

- `gofmt -l` 覆盖本功能新增和修改的 Go 文件，返回空结果。
- `go test ./internal/channelbot/wechatshop -run 'Test(Verify|Decrypt|Parse|ToInbound)' -count=1` 通过。
- `git diff --check` 通过。

## 已确认但未作为通过项

- `go test ./internal/channelbot/wechatshop/ -count=1` 的协议测试通过，但两个 `httptest` client 测试因当前沙箱禁止监听 IPv6 loopback 端口而失败，错误为 `operation not permitted`。
- `go test ./internal/service` 的微信小店定向测试尚未完成。当前环境缺少 `github.com/gorilla/websocket@v1.5.3`，外网模块下载被阻断。
- `go build ./...`、`go vet ./...` 和完整跨包门禁尚未完成。同一模块下载和 Go 工具链网络条件仍未满足。

## 真实验收边界

- 未连接真实微信小店。
- 未向真实客户发消息。
- 未切换正式店铺模式。
- 迁移 `106_wechat_shop_accounts.sql` 尚未在生产执行。

在依赖下载和测试网络条件恢复后，应重跑协议 client、service、controller、channelcaps、capregistry、channelgw、build、vet、layer boundary 和 enum consistency 门禁，再生成发布制品。

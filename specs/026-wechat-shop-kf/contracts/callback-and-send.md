# Contracts: 微信小店自研客服回调与发送

## HiveMtk 地址验证

`GET /api/webhook/wechatshop/:account_id?signature=...&timestamp=...&nonce=...&echostr=...`

- 先按 `(wechatshop, account_id)` 绑定租户，未知账号 404。
- 缺少任一参数返回 400；Token 缺失或签名错误返回 401。
- SHA-1(sort(Token, timestamp, nonce) 直接拼接) 与 signature 常量时间比较。
- 成功返回 HTTP 200，正文原样为 echostr，不包 JSON 信封。

## HiveMtk 消息接收

`POST /api/webhook/wechatshop/:account_id?msg_signature=...&timestamp=...&nonce=...`

请求体：`{"Encrypt":"<base64 ciphertext>"}`，字段名大小写按 JSON 解析兼容官方 `Encrypt`。

1. 租户绑定失败：404，不落库。
2. 签名按 SHA-1(sort(Token, timestamp, nonce, Encrypt) 直接拼接) 校验，失败 401，不落库。
3. 解密并验证尾部 AppID 等于账号 AppID；失败 400，不落库。
4. 解析事件 ID 并持久化；重复事件返回成功但不重复分发。
5. 接受并入队后返回 HTTP 200，正文 `success`；限流、队列满或持久化失败返回非 2xx，让平台重试。
6. 队列内只把 `EVENT_TYPE_SEND_MSG` 归一到统一入站；其他事件确认跳过。

## 微信 AccessToken

`POST https://api.weixin.qq.com/cgi-bin/stable_token`

```json
{"grant_type":"client_credential","appid":"APPID","secret":"APPSECRET","force_refresh":false}
```

读取 `access_token/expires_in/errcode/errmsg`；`errcode != 0` 或凭证为空均失败。有效缓存提前 5 分钟过期，不强制刷新。

## 微信人工文本发送

`POST https://api.weixin.qq.com/channels/ec/commkf/sendmsg?access_token=ACCESS_TOKEN`

```json
{
  "request_id":"stable-outbound-id",
  "open_id":"customer-open-id",
  "msg_type":"text",
  "text":{"content":"人工回复"}
}
```

成功响应：`{"errcode":0,"errmsg":"ok","msg_id":"..."}`。任何非零 errcode 都是失败，即使 HTTP 200。

关键错误分类：

| errcode | 分类 | 重试 |
|---|---|---|
| 10190009 | 48 小时窗口关闭 | 否 |
| 10190008 | 本轮 5 条额度耗尽 | 否 |
| 10190013 | 用户结束会话 | 否 |
| 10190010 | 风控拦截 | 否 |
| 10190003 | 未切到 API 模式／配置问题 | 否 |
| 40013 / 40125 / 40001 / 40014 / 42001 | 凭证或鉴权 | 否 |
| -1 / 45011 / 网络超时 | 系统或限流 | 按既有退避 |

## 明确不在契约内

- 视频号评论回调或自动采集。
- 绕过视频号私信处罚。
- 自动 AI 默认开启。
- 富媒体上传和出站。
- 正式店铺模式自动切换。

# Research: 微信小店自研客服接入

## R1 回调协议

- **Decision**: 使用独立 `wechatshop` 协议实现，不复用 `wecomcs`。
- **Evidence**: 官方《消息推送》规定 GET 参数为 `signature/timestamp/nonce/echostr`，验签为 Token、timestamp、nonce 字典序拼接 SHA-1；POST 使用 `msg_signature`，对 Token、timestamp、nonce、包体 Encrypt 四项字典序拼接 SHA-1；安全模式 AESKey 为 Base64 解码 `EncodingAESKey + "="`，AES-256-CBC/PKCS#7，明文为 random(16) + msg_len(4，网络序) + msg + appid。成功回包可为 `success` 或空串。
- **Source**: https://developers.weixin.qq.com/doc/store/API/basics/message_push.html
- **Alternatives**: 复用企微 `kf/sync_msg`／`kf/send_msg` 被拒绝，平台、字段和凭证均不同。

## R2 客户消息识别与幂等

- **Decision**: 只接受外层 `MsgType=event`、`Event=commkf_send_msg_to_kf` 且 `msg_event` 含 `EVENT_TYPE_SEND_MSG` 的事件；以 `msg_id` 为官方幂等键，以 `FromUserName` 为客户 OpenID 和会话键。
- **Evidence**: 官方《客服消息事件》说明客户、接待人员消息和行为都会回调；`EVENT_TYPE_SEND_MSG` 才表示“用户发送消息”。字段含 `ToUserName`、`FromUserName`、`CreateTime`、`msg_id`、`msg_type`、`text/image/video/file/product_share/order_share/voice/reference`、`union_id`。
- **Source**: https://developers.weixin.qq.com/doc/store/shop/notify/kf_callback/kf_msg_event.html
- **Failure behavior**: 非客户事件明确跳过，不产生 message_hub、未读、AI 或线索副作用；处理失败保持可恢复。
- **Retry**: 官方对不符合预期的回包约 3.5 小时内重试 10 次，因此持久化接收与幂等是必需项。

## R3 AccessToken

- **Decision**: 通过 `POST /cgi-bin/stable_token` 获取稳定版凭证，正文为 `grant_type=client_credential`、店铺 `appid/secret`、`force_refresh=false`；按 `expires_in` 缓存并提前 5 分钟失效。
- **Evidence**: 官方《获取稳定版接口调用凭据》明确支持微信小店，有效期不超过 7200 秒，普通模式重复调用不会更新凭证，强制刷新会使旧凭证失效。
- **Source**: https://developers.weixin.qq.com/doc/store/shop/API/apimgnt/common/api_getstableaccesstoken.html
- **Correction**: 官方请求字段是 `client_credential`（单数），实现和测试严格按原文，不写成 `client_credentials`。

## R4 人工文本出站与错误

- **Decision**: 调用 `POST /channels/ec/commkf/sendmsg?access_token=...`，正文含 `request_id/open_id/msg_type=text/text.content`；按 `errcode` 判成败并保存 `msg_id`。
- **Evidence**: 官方《发送消息》给出上述契约；48 小时内且用户下一次发消息前最多 5 条；`10190008` 为次数超限、`10190009` 为超过 48h、`10190013` 为用户结束会话、`10190010` 为风控、`10190003` 为需切换到 API 状态。
- **Source**: https://developers.weixin.qq.com/doc/store/shop/API/kf/send_msg/send_msg_api.html
- **Alternatives**: 不猜测企微 `touser/open_kfid/msgid` 字段，不实现未取证的富媒体上传出站。

## R5 正式店铺边界

- **Decision**: 本轮不切换“汽摩小迪”正式店铺，不提交回调参数，不部署。
- **Evidence**: 官方《自研客服API接入指引》明确平台工具与自研 API 同时只能二选一，切换后新增咨询走 API，聊天记录不互通，并强烈要求先在备用／测试店铺验证。
- **Source**: https://developers.weixin.qq.com/doc/store/shop/product/kf/kf_api_guidelines
- **Current observation**: 店铺当前显示已接入微信小店客服，且暂未绑定视频号；现有企微 `wecomcs` 验证不能证明小店消息接通。

## R6 既有接缝

- **Decision**: 入站复用 `ingressPlatformInbound`，出站复用 `RegisterChannelSender`，租户复用 `webhookAccountTableByChannel` 与 Controller 回调绑定。
- **Rationale**: 避免新写消息中台或回复管线；消息落库、会话、恢复重投、线索、待办和 AI 门控只有一套真值。
- **Required change**: `shouldTriggerAI` 和 `channelHasAIAgentSwitch` 必须显式加入小店；默认分支会放行 AI，不能遗漏。

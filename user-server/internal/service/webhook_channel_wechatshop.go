package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"hivemtk-user/internal/channelbot/wechatshop"
	"hivemtk-user/internal/model"
)

const ChannelWeChatShop WebhookChannel = "wechatshop"

func (s *WebhookService) wechatShopAccount(ctx context.Context, accountID string) *model.WeChatShopAccount {
	if s == nil || s.wechatShopRepo == nil {
		return nil
	}
	id, err := strconv.ParseUint(accountID, 10, 64)
	if err != nil || id == 0 {
		return nil
	}
	account, err := s.wechatShopRepo.GetByID(ctx, uint(id))
	if err != nil || account.Status != 1 {
		return nil
	}
	return account
}

// VerifyWeChatShop 只校验安全模式 POST 的 msg_signature，不复用企微客服协议。
func VerifyWeChatShop(token string, body []byte, query map[string]string) bool {
	var envelope wechatshop.Envelope
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Encrypt == "" {
		return false
	}
	return wechatshop.VerifyMessageSignature(token, query["msg_signature"], query["timestamp"], query["nonce"], envelope.Encrypt)
}

func (s *WebhookService) verifyWeChatShopAccount(ctx context.Context, accountID string, body []byte, query map[string]string) (bool, error) {
	account := s.wechatShopAccount(ctx, accountID)
	if account == nil || account.Token == "" || account.AESKey == "" || account.AppID == "" {
		return false, errors.New("wechatshop 账号不存在、已停用或回调配置不完整")
	}
	return VerifyWeChatShop(account.Token, body, query), nil
}

// HandleWeChatShopVerify 完成 GET 地址验证；小店此处使用 signature 三字段。
func (s *WebhookService) HandleWeChatShopVerify(ctx context.Context, accountID string, query map[string]string) (string, error) {
	account := s.wechatShopAccount(ctx, accountID)
	if account == nil || account.Token == "" {
		return "", errors.New("wechatshop 账号不存在、已停用或 Token 未配置")
	}
	if !wechatshop.VerifyURLSignature(account.Token, query["signature"], query["timestamp"], query["nonce"]) {
		return "", errors.New("wechatshop signature mismatch")
	}
	echo := query["echostr"]
	if echo == "" {
		return "", errors.New("missing echostr")
	}
	return echo, nil
}

func (s *WebhookService) decryptWeChatShop(ctx context.Context, accountID string, raw []byte) (*wechatshop.Message, error) {
	account := s.wechatShopAccount(ctx, accountID)
	if account == nil || account.AESKey == "" || account.AppID == "" {
		return nil, errors.New("wechatshop 账号不存在、已停用或解密配置不完整")
	}
	var envelope wechatshop.Envelope
	if err := json.Unmarshal(raw, &envelope); err != nil || envelope.Encrypt == "" {
		return nil, errors.New("wechatshop 安全模式密文信封无效")
	}
	plain, err := wechatshop.Decrypt(account.AESKey, envelope.Encrypt, account.AppID)
	if err != nil {
		return nil, fmt.Errorf("wechatshop decrypt: %w", err)
	}
	return wechatshop.ParseMessage(plain)
}

// wechatShopPayload 在持久化前完成解密和 AppID 校验，避免伪造事件进入 durable store。
func (s *WebhookService) wechatShopPayload(ctx context.Context, accountID string, raw []byte) (*ParsedPayload, error) {
	message, err := s.decryptWeChatShop(ctx, accountID, raw)
	if err != nil {
		return nil, err
	}
	payload := &ParsedPayload{Sender: message.FromUserName, ChatID: message.FromUserName, EventType: message.Event}
	if message.MsgID != "" {
		payload.EventID = model.ChannelWeChatShop + "_" + message.MsgID
	}
	if inbound := message.ToInbound(accountID); inbound != nil {
		payload.Content = inbound.Content
		payload.EventType = model.EventTypeMessageReceived
	}
	return payload, nil
}

func (s *WebhookService) dispatchWeChatShop(ctx context.Context, accountID string, raw []byte) (*model.MessageHub, error) {
	message, err := s.decryptWeChatShop(ctx, accountID, raw)
	if err != nil {
		return nil, err
	}
	inbound := message.ToInbound(accountID)
	if inbound == nil {
		return nil, nil
	}
	return s.ingressPlatformInbound(ctx, inbound)
}

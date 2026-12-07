package service

import (
	"context"
	"fmt"
	"strconv"
	"sync"

	"hivemtk-user/internal/channelbot/core"
	"hivemtk-user/internal/channelbot/wechatshop"
	"hivemtk-user/internal/model"
)

type weChatShopAccountReader interface {
	GetByID(context.Context, uint) (*model.WeChatShopAccount, error)
}

type WeChatShopOutboundSender struct{ svc *WebhookService }

func (s *WeChatShopOutboundSender) Channel() WebhookChannel { return ChannelWeChatShop }

func (s *WeChatShopOutboundSender) Send(ctx context.Context, request *OutboundRequest) *OutboundResult {
	return s.svc.outboundWeChatShop(ctx, request)
}

type weChatShopClientCache struct {
	mu      sync.Mutex
	clients map[uint]*wechatshop.Client
}

// SetWeChatShopAPIBaseForTest 把协议客户端指向 httptest 假平台，不触达真实微信。
func (s *WebhookService) SetWeChatShopAPIBaseForTest(base string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wechatShopAPIBase = base
	s.wechatShopClients = nil
}

func (s *WebhookService) wechatShopClientFor(accountID uint) *wechatshop.Client {
	s.mu.Lock()
	if s.wechatShopClients == nil {
		s.wechatShopClients = &weChatShopClientCache{clients: map[uint]*wechatshop.Client{}}
	}
	cache := s.wechatShopClients
	base := s.wechatShopAPIBase
	s.mu.Unlock()
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if client := cache.clients[accountID]; client != nil {
		return client
	}
	options := []core.ClientOption{}
	if base != "" {
		options = append(options, core.WithBaseURL(base))
	}
	client := wechatshop.NewClient(options...)
	cache.clients[accountID] = client
	return client
}

func weChatShopTarget(request *OutboundRequest) string {
	if request.Hub != nil {
		if request.Hub.Direction == "outbound" {
			return request.Hub.ReceiverID
		}
		if request.Hub.SenderID != "" {
			return request.Hub.SenderID
		}
	}
	if request.Payload != nil {
		return request.Payload.Sender
	}
	return ""
}

func weChatShopRequestID(request *OutboundRequest) string {
	if request.Hub != nil {
		if request.Hub.ID != 0 {
			return "wechatshop_out_" + strconv.FormatUint(uint64(request.Hub.ID), 10)
		}
		if request.Hub.MsgID != "" {
			return "wechatshop_out_" + request.Hub.MsgID
		}
	}
	if request.Payload != nil && request.Payload.EventID != "" {
		return "wechatshop_out_" + request.Payload.EventID
	}
	return ""
}

func failWeChatShopOutbound(request *OutboundRequest, err error) {
	if request.Fail != nil {
		request.Fail(err)
	}
}

func (s *WebhookService) outboundWeChatShop(ctx context.Context, request *OutboundRequest) *OutboundResult {
	account := s.wechatShopAccount(ctx, request.AccountID)
	if account == nil || account.AppID == "" || account.AppSecret == "" {
		failWeChatShopOutbound(request, preSendFailure(request.Channel, CategoryAuth, "微信小店账号不存在、已停用或 AppSecret 未配置"))
		return &OutboundResult{}
	}
	openID := weChatShopTarget(request)
	if openID == "" {
		failWeChatShopOutbound(request, preSendFailure(request.Channel, CategoryBadRequest, "微信小店出站缺少 open_id"))
		return &OutboundResult{}
	}
	requestID := weChatShopRequestID(request)
	if requestID == "" {
		failWeChatShopOutbound(request, preSendFailure(request.Channel, CategoryBadRequest, "微信小店出站缺少稳定 request_id 来源"))
		return &OutboundResult{}
	}
	if request.Content == "" {
		failWeChatShopOutbound(request, preSendFailure(request.Channel, CategoryBadRequest, "微信小店人工回复正文为空"))
		return &OutboundResult{}
	}
	client := s.wechatShopClientFor(account.ID)
	token, err := client.GetToken(ctx, account.AppID, account.AppSecret)
	if err != nil {
		failWeChatShopOutbound(request, err)
		return &OutboundResult{}
	}
	messageID, err := client.SendMsg(ctx, token, &wechatshop.SendMsgReq{
		RequestID: requestID, OpenID: openID, MsgType: model.MsgTypeText,
		Text: &wechatshop.TextBody{Content: request.Content},
	})
	if err != nil {
		failWeChatShopOutbound(request, err)
		return &OutboundResult{}
	}
	if messageID == "" {
		failWeChatShopOutbound(request, fmt.Errorf("wechatshop sendmsg: empty msg_id"))
		return &OutboundResult{}
	}
	return sentOutboundResult(model.MsgTypeText, messageID)
}

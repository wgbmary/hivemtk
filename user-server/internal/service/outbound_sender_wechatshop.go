package service

func init() {
	RegisterChannelSender(ChannelWeChatShop, func(s *WebhookService) channelSender {
		return &WeChatShopOutboundSender{svc: s}
	})
}

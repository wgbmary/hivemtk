package wechatshop

import (
	"testing"

	"hivemtk-user/internal/model"
)

func customerMessage() *Message {
	m := &Message{
		ToUserName:   "shop-user",
		FromUserName: "customer-open-id",
		CreateTime:   1700000002,
		MsgType:      "event",
		Event:        EventCustomerMessage,
		MsgID:        "official-1",
		UnionID:      "union-1",
	}
	m.MsgEvent.EventType = EventTypeSendMessage
	return m
}

func TestToInboundAcceptsOnlyCustomerMessageEvents(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Message)
	}{
		{"wrong outer type", func(m *Message) { m.MsgType = "text" }},
		{"wrong event", func(m *Message) { m.Event = "other_event" }},
		{"agent message", func(m *Message) { m.MsgEvent.EventType = "EVENT_TYPE_KF_SEND_MSG" }},
		{"missing msg id", func(m *Message) { m.MsgID = "" }},
		{"missing open id", func(m *Message) { m.FromUserName = "" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tcMessage(tc.mutate).ToInbound("9"); got != nil {
				t.Fatalf("非法事件不应伪造入站消息: %+v", got)
			}
		})
	}
}

func tcMessage(mutate func(*Message)) *Message {
	m := customerMessage()
	m.MsgEvent.MsgType.Text = &TextBody{Content: "你好"}
	mutate(m)
	return m
}

func TestToInboundTextIdentityAndIdempotency(t *testing.T) {
	m := customerMessage()
	m.MsgEvent.MsgType.Text = &TextBody{Content: "需要报价"}
	got := m.ToInbound("9")
	if got == nil {
		t.Fatal("客户文本应入站")
	}
	if got.Platform != model.ChannelWeChatShop || got.AccountID != "9" ||
		got.MessageID != "wechatshop_official-1" || got.SenderID != m.FromUserName ||
		got.ConversationID != m.FromUserName || got.Content != "需要报价" ||
		got.MsgType != model.MsgTypeText || got.Timestamp != m.CreateTime || got.IsGroup {
		t.Fatalf("入站映射错误: %+v", got)
	}
	if got.Extra["union_id"] != "union-1" || got.Extra["shop_user_name"] != "shop-user" ||
		got.Extra["shop_msg_type"] != "text" {
		t.Fatalf("店铺元数据丢失: %+v", got.Extra)
	}
}

func TestToInboundMapsAllDocumentedCustomerTypes(t *testing.T) {
	tests := []struct {
		name        string
		configure   func(*Message)
		wantType    string
		wantContent string
		extraKey    string
		extraValue  any
	}{
		{"image", func(m *Message) { m.MsgEvent.MsgType.Image = &MediaBody{CosURL: "cos://image"} }, model.MsgTypeImage, "[图片]", "cos_url", "cos://image"},
		{"video", func(m *Message) { m.MsgEvent.MsgType.Video = &MediaBody{CosURL: "cos://video"} }, model.MsgTypeVideo, "[视频]", "cos_url", "cos://video"},
		{"file", func(m *Message) { m.MsgEvent.MsgType.File = &MediaBody{CosURL: "cos://file", FileName: "报价.pdf"} }, model.MsgTypeFile, "报价.pdf", "cos_url", "cos://file"},
		{"voice", func(m *Message) {
			m.MsgEvent.MsgType.Voice = &VoiceBody{TranslatedMsg: "语音转写", TranslationSucc: 1, PlayLength: 3}
		}, model.MsgTypeAudio, "语音转写", "translated_msg", "语音转写"},
		{"product", func(m *Message) { m.MsgEvent.MsgType.ProductShare = &ProductBody{ProductID: 123} }, model.MsgTypeCard, "[商品卡片]", "product_id", uint64(123)},
		{"order", func(m *Message) { m.MsgEvent.MsgType.OrderShare = &OrderBody{OrderID: 456} }, model.MsgTypeCard, "[订单卡片]", "order_id", uint64(456)},
		{"reference", func(m *Message) {
			m.MsgEvent.MsgType.Reference = &ReferenceBody{Content: "引用回复", Title: "原消息"}
		}, model.MsgTypeText, "引用回复", "reference_title", "原消息"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := customerMessage()
			tc.configure(m)
			got := m.ToInbound("9")
			if got == nil || got.MsgType != tc.wantType || got.Content != tc.wantContent {
				t.Fatalf("映射错误: %+v", got)
			}
			if got.Extra[tc.extraKey] != tc.extraValue {
				t.Fatalf("额外字段 %s = %#v, want %#v", tc.extraKey, got.Extra[tc.extraKey], tc.extraValue)
			}
		})
	}
}

func TestToInboundRejectsUnknownBody(t *testing.T) {
	if got := customerMessage().ToInbound("9"); got != nil {
		t.Fatalf("未知消息体不应按空文本入站: %+v", got)
	}
}

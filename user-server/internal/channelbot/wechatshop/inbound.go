package wechatshop

import (
	"hivemtk-user/internal/channelbot/core"
	"hivemtk-user/internal/model"
)

const (
	EventCustomerMessage = "commkf_send_msg_to_kf"
	EventTypeSendMessage = "EVENT_TYPE_SEND_MSG"
)

// Message 是客服消息事件的明文结构；msg_type 的对象键表示实际消息类型。
type Message struct {
	ToUserName   string   `json:"ToUserName"`
	FromUserName string   `json:"FromUserName"`
	CreateTime   int64    `json:"CreateTime"`
	MsgType      string   `json:"MsgType"`
	Event        string   `json:"Event"`
	MsgID        string   `json:"msg_id"`
	UnionID      string   `json:"union_id"`
	MsgEvent     MsgEvent `json:"msg_event"`
}

type MsgEvent struct {
	EventType string      `json:"event_type"`
	MsgType   MsgTypeBody `json:"msg_type"`
}

type MsgTypeBody struct {
	Text         *TextBody      `json:"text"`
	Image        *MediaBody     `json:"image"`
	Video        *MediaBody     `json:"video"`
	File         *MediaBody     `json:"file"`
	ProductShare *ProductBody   `json:"product_share"`
	OrderShare   *OrderBody     `json:"order_share"`
	Voice        *VoiceBody     `json:"voice"`
	Reference    *ReferenceBody `json:"reference"`
}

type TextBody struct {
	Content string `json:"content"`
}

type MediaBody struct {
	CosURL   string `json:"cos_url"`
	FileName string `json:"file_name"`
}

type ProductBody struct {
	ProductID uint64 `json:"product_id"`
}

type OrderBody struct {
	OrderID uint64 `json:"order_id"`
}

type VoiceBody struct {
	TranslatedMsg   string `json:"translated_msg"`
	TranslationSucc int    `json:"translation_succ"`
	PlayLength      int    `json:"play_length"`
}

type ReferenceBody struct {
	Content string `json:"content"`
	Title   string `json:"title"`
}

// ToInbound 只把客户发送消息归一到统一收件箱，其他客服事件明确跳过。
func (m *Message) ToInbound(accountID string) *core.InboundMessage {
	if m == nil || m.MsgType != "event" || m.Event != EventCustomerMessage ||
		m.MsgEvent.EventType != EventTypeSendMessage || m.MsgID == "" || m.FromUserName == "" {
		return nil
	}
	extra := map[string]any{
		"union_id":       m.UnionID,
		"shop_user_name": m.ToUserName,
	}
	message := &core.InboundMessage{
		Platform:       model.ChannelWeChatShop,
		AccountID:      accountID,
		MessageID:      model.ChannelWeChatShop + "_" + m.MsgID,
		ConversationID: m.FromUserName,
		SenderID:       m.FromUserName,
		EventType:      model.EventTypeMessageReceived,
		Timestamp:      m.CreateTime,
		Extra:          extra,
	}
	body := m.MsgEvent.MsgType
	switch {
	case body.Text != nil:
		message.MsgType, message.Content = model.MsgTypeText, body.Text.Content
		extra["shop_msg_type"] = "text"
	case body.Reference != nil:
		message.MsgType, message.Content = model.MsgTypeText, body.Reference.Content
		extra["shop_msg_type"] = "reference"
		extra["reference_title"] = body.Reference.Title
	case body.Voice != nil:
		message.MsgType, message.Content = model.MsgTypeAudio, body.Voice.TranslatedMsg
		if message.Content == "" {
			message.Content = "[语音]"
		}
		extra["shop_msg_type"] = "voice"
		extra["translated_msg"] = body.Voice.TranslatedMsg
		extra["translation_succ"] = body.Voice.TranslationSucc
		extra["play_length"] = body.Voice.PlayLength
	case body.Image != nil:
		setMediaInbound(message, extra, "image", model.MsgTypeImage, "[图片]", body.Image)
	case body.Video != nil:
		setMediaInbound(message, extra, "video", model.MsgTypeVideo, "[视频]", body.Video)
	case body.File != nil:
		content := body.File.FileName
		if content == "" {
			content = "[文件]"
		}
		setMediaInbound(message, extra, "file", model.MsgTypeFile, content, body.File)
	case body.ProductShare != nil:
		message.MsgType, message.Content = model.MsgTypeCard, "[商品卡片]"
		extra["shop_msg_type"] = "product_share"
		extra["product_id"] = body.ProductShare.ProductID
	case body.OrderShare != nil:
		message.MsgType, message.Content = model.MsgTypeCard, "[订单卡片]"
		extra["shop_msg_type"] = "order_share"
		extra["order_id"] = body.OrderShare.OrderID
	default:
		return nil
	}
	return message
}

func setMediaInbound(message *core.InboundMessage, extra map[string]any, rawType, msgType, content string, body *MediaBody) {
	message.MsgType, message.Content = msgType, content
	extra["shop_msg_type"] = rawType
	extra["cos_url"] = body.CosURL
	if body.FileName != "" {
		extra["file_name"] = body.FileName
	}
}

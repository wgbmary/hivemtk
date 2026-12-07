package service

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"sort"
	"strings"
	"testing"

	"hivemtk-user/internal/channelbot/wechatshop"
	"hivemtk-user/internal/model"
)

func TestVerifyWeChatShopCallback(t *testing.T) {
	body := []byte(`{"Encrypt":"shop-ciphertext"}`)
	query := map[string]string{"timestamp": "1700000000", "nonce": "nonce-shop"}
	parts := []string{"shop-token", query["timestamp"], query["nonce"], "shop-ciphertext"}
	sort.Strings(parts)
	sum := sha1.Sum([]byte(strings.Join(parts, "")))
	query["msg_signature"] = hex.EncodeToString(sum[:])
	if !VerifyWeChatShop("shop-token", body, query) {
		t.Fatal("合法小店回调签名应通过")
	}
	query["msg_signature"] = "bad"
	if VerifyWeChatShop("shop-token", body, query) {
		t.Fatal("错误签名必须拒绝")
	}
}

func TestWeChatShopRegistrationsAndFailClosedAccount(t *testing.T) {
	if !webhookInboundCapable(ChannelWeChatShop) {
		t.Fatal("小店已有适配器，必须加入入站能力表")
	}
	if got := webhookAccountTableByChannel[ChannelWeChatShop]; got != "wechat_shop_accounts" {
		t.Fatalf("账号权威表 = %q", got)
	}
	svc := &WebhookService{}
	if _, err := svc.HandleWeChatShopVerify(context.Background(), "1", map[string]string{
		"signature": "sig", "timestamp": "1", "nonce": "n", "echostr": "echo",
	}); err == nil {
		t.Fatal("账号仓储不可用或账号不存在时必须拒绝地址验证")
	}
	result, err := svc.Receive(context.Background(), &ReceiveRequest{
		Channel: ChannelWeChatShop, AccountID: "1", Body: []byte(`{"Encrypt":"cipher"}`),
		Query: map[string]string{"msg_signature": "bad", "timestamp": "1", "nonce": "n"},
	})
	if err != nil || result.Accepted || !result.VerifyFail {
		t.Fatalf("未知账号不得进入持久化队列: result=%+v err=%v", result, err)
	}
}

func TestWeChatShopProtocolChannelIsDistinct(t *testing.T) {
	if ChannelWeChatShop != WebhookChannel(model.ChannelWeChatShop) || ChannelWeChatShop == ChannelWeComCS {
		t.Fatal("小店与企微客服协议不得混用")
	}
	if wechatshop.EventCustomerMessage == "" || model.ChannelWeChatShop != "wechatshop" {
		t.Fatal("小店渠道常量漂移")
	}
}

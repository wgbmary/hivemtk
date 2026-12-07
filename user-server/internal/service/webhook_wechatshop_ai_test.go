package service

import (
	"context"
	"testing"

	"hivemtk-user/internal/model"
)

// 小店 AI 必须同时受账号开关与启用状态约束，默认配置不得触发自动回复。
func TestWeChatShopAIRequiresExplicitOptIn(t *testing.T) {
	if !channelHasAIAgentSwitch(ChannelWeChatShop) {
		t.Fatal("小店有账号级 AIAgentEnabled 字段，必须纳入双守开关集合")
	}
	for _, tc := range []struct {
		name    string
		account *model.WeChatShopAccount
		want    bool
	}{
		{name: "默认关闭", account: &model.WeChatShopAccount{Status: 1}, want: false},
		{name: "停用账号即使开关为真也拒绝", account: &model.WeChatShopAccount{Status: 0, AIAgentEnabled: true}, want: false},
		{name: "显式开启且账号启用才放行", account: &model.WeChatShopAccount{Status: 1, AIAgentEnabled: true}, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &WebhookService{
				salesEngine:    &SalesEngine{},
				wechatShopRepo: &fakeWeChatShopAccountRepository{account: tc.account},
			}
			if got := svc.shouldTriggerAI(context.Background(), ChannelWeChatShop, "9"); got != tc.want {
				t.Fatalf("shouldTriggerAI=%v，期望 %v", got, tc.want)
			}
		})
	}
}

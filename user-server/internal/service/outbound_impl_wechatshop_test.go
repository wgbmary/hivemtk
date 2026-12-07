package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"hivemtk-user/internal/model"
)

type fakeWeChatShopAccountRepository struct {
	account *model.WeChatShopAccount
}

func (f *fakeWeChatShopAccountRepository) GetByID(context.Context, uint) (*model.WeChatShopAccount, error) {
	if f.account == nil {
		return nil, fmt.Errorf("not found")
	}
	return f.account, nil
}

func TestWeChatShopOutboundStableRequestAndTokenCache(t *testing.T) {
	var tokenCalls int32
	var mu sync.Mutex
	var requests []wechatShopSendRequestFixture
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/stable_token":
			atomic.AddInt32(&tokenCalls, 1)
			fmt.Fprint(w, `{"errcode":0,"access_token":"fixture-token","expires_in":7200}`)
		case "/channels/ec/commkf/sendmsg":
			var request struct {
				RequestID string `json:"request_id"`
				OpenID    string `json:"open_id"`
			}
			_ = json.NewDecoder(r.Body).Decode(&request)
			mu.Lock()
			requests = append(requests, wechatShopSendRequestFixture{RequestID: request.RequestID, OpenID: request.OpenID})
			mu.Unlock()
			fmt.Fprint(w, `{"errcode":0,"errmsg":"ok","msg_id":"platform-reply-1"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	svc := &WebhookService{wechatShopRepo: &fakeWeChatShopAccountRepository{account: &model.WeChatShopAccount{
		ID: 9, AppID: "wx-fixture", AppSecret: "fixture-secret", Token: "token", AESKey: "key", Status: 1,
	}}}
	svc.SetWeChatShopAPIBaseForTest(server.URL)
	var failures []error
	for i := 0; i < 2; i++ {
		result := svc.outboundWeChatShop(context.Background(), &OutboundRequest{
			Channel: ChannelWeChatShop, AccountID: "9", Content: "人工回复",
			Hub:  &model.MessageHub{MsgID: "wechatshop_official-1", Direction: "inbound", SenderID: "customer-open-id"},
			Fail: func(err error) { failures = append(failures, err) },
		})
		if !result.Sent || result.PlatformMsgID != "platform-reply-1" {
			t.Fatalf("人工回复应成功: %+v", result)
		}
	}
	if len(failures) != 0 || atomic.LoadInt32(&tokenCalls) != 1 || len(requests) != 2 {
		t.Fatalf("failures=%v tokenCalls=%d requests=%d", failures, tokenCalls, len(requests))
	}
	if requests[0].RequestID == "" || requests[0].RequestID != requests[1].RequestID || requests[0].OpenID != "customer-open-id" {
		t.Fatalf("request_id/open_id 不稳定: %+v", requests)
	}
}

type wechatShopSendRequestFixture struct {
	RequestID string
	OpenID    string
}

func TestWeChatShopOutboundErrorClassification(t *testing.T) {
	tests := []struct {
		code      int
		category  ChannelErrorCategory
		retryable bool
	}{
		{10190008, CategoryQuotaExhausted, false},
		{10190009, CategoryWindowExpired, false},
		{10190010, CategoryBadRequest, false},
		{10190013, CategoryWindowExpired, false},
		{10190003, CategoryBadRequest, false},
		{40001, CategoryAuth, false},
		{40125, CategoryAuth, false},
		{-1, CategoryNetwork, true},
		{45011, CategoryRateLimited, true},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprint(tc.code), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/cgi-bin/stable_token" {
					fmt.Fprint(w, `{"errcode":0,"access_token":"token","expires_in":7200}`)
					return
				}
				fmt.Fprintf(w, `{"errcode":%d,"errmsg":"fixture failure"}`, tc.code)
			}))
			defer server.Close()
			svc := &WebhookService{wechatShopRepo: &fakeWeChatShopAccountRepository{account: &model.WeChatShopAccount{
				ID: 9, AppID: "wx-fixture", AppSecret: "secret", Status: 1,
			}}}
			svc.SetWeChatShopAPIBaseForTest(server.URL)
			var sendErr error
			result := svc.outboundWeChatShop(context.Background(), &OutboundRequest{
				Channel: ChannelWeChatShop, AccountID: "9", Content: "人工回复",
				Hub:  &model.MessageHub{ID: 42, Direction: "outbound", ReceiverID: "customer-open-id"},
				Fail: func(err error) { sendErr = err },
			})
			channelErr := AsChannelError(sendErr)
			if result.Sent || channelErr == nil || channelErr.Category != tc.category || channelErr.Retryable != tc.retryable {
				t.Fatalf("code=%d result=%+v error=%+v", tc.code, result, channelErr)
			}
		})
	}
}

func TestWeChatShopOutboundFailsBeforePlatformWithoutTarget(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	defer server.Close()
	svc := &WebhookService{wechatShopRepo: &fakeWeChatShopAccountRepository{account: &model.WeChatShopAccount{
		ID: 9, AppID: "wx-fixture", AppSecret: "secret", Status: 1,
	}}}
	svc.SetWeChatShopAPIBaseForTest(server.URL)
	var sendErr error
	result := svc.outboundWeChatShop(context.Background(), &OutboundRequest{
		Channel: ChannelWeChatShop, AccountID: "9", Content: "人工回复",
		Hub: &model.MessageHub{ID: 42, Direction: "outbound"}, Fail: func(err error) { sendErr = err },
	})
	if result.Sent || called || AsChannelError(sendErr).Category != CategoryBadRequest {
		t.Fatalf("缺 open_id 必须在调用平台前失败: result=%+v err=%v called=%v", result, sendErr, called)
	}
}

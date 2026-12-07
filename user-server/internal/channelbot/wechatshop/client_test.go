package wechatshop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"hivemtk-user/internal/channelbot/core"
)

func TestClientStableTokenAndSendText(t *testing.T) {
	var tokenCalls int32
	var sendCalls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/stable_token":
			atomic.AddInt32(&tokenCalls, 1)
			var request map[string]any
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			if request["grant_type"] != "client_credential" || request["appid"] != "wx-fixture" ||
				request["secret"] != "fixture-secret" || request["force_refresh"] != false {
				t.Errorf("stable_token 请求错误: %#v", request)
			}
			fmt.Fprint(w, `{"errcode":0,"errmsg":"ok","access_token":"fixture-token","expires_in":7200}`)
		case "/channels/ec/commkf/sendmsg":
			atomic.AddInt32(&sendCalls, 1)
			if r.URL.Query().Get("access_token") != "fixture-token" {
				t.Errorf("access_token query = %q", r.URL.Query().Get("access_token"))
			}
			var request SendMsgReq
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			if request.RequestID != "wechatshop_out_42" || request.OpenID != "customer-open-id" ||
				request.MsgType != "text" || request.Text == nil || request.Text.Content != "人工回复" {
				t.Errorf("sendmsg 请求错误: %+v", request)
			}
			fmt.Fprint(w, `{"errcode":0,"errmsg":"ok","msg_id":"platform-msg-1"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := NewClient(core.WithBaseURL(server.URL))
	for i := 0; i < 2; i++ {
		token, err := client.GetToken(context.Background(), "wx-fixture", "fixture-secret")
		if err != nil || token != "fixture-token" {
			t.Fatalf("GetToken = %q, %v", token, err)
		}
	}
	if atomic.LoadInt32(&tokenCalls) != 1 {
		t.Fatalf("有效 token 应只取一次，实际 %d", tokenCalls)
	}
	messageID, err := client.SendMsg(context.Background(), "fixture-token", &SendMsgReq{
		RequestID: "wechatshop_out_42", OpenID: "customer-open-id", MsgType: "text",
		Text: &TextBody{Content: "人工回复"},
	})
	if err != nil || messageID != "platform-msg-1" || atomic.LoadInt32(&sendCalls) != 1 {
		t.Fatalf("SendMsg = %q, %v, calls=%d", messageID, err, sendCalls)
	}
}

func TestClientReturnsBusinessAndNetworkErrors(t *testing.T) {
	for _, code := range []int{10190008, 10190009, 10190010, 10190013, 10190003, 40001, 40014, 42001, -1, 45011} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `{"errcode":%d,"errmsg":"fixture failure"}`, code)
			}))
			defer server.Close()
			client := NewClient(core.WithBaseURL(server.URL))
			_, err := client.SendMsg(context.Background(), "token", &SendMsgReq{RequestID: "r", OpenID: "o", MsgType: "text", Text: &TextBody{Content: "x"}})
			var apiError *Error
			if !errors.As(err, &apiError) || apiError.ErrCode != code || apiError.Op != "sendmsg" {
				t.Fatalf("HTTP 200 业务失败必须保留 errcode: %v", err)
			}
		})
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	client := NewClient(core.WithBaseURL(server.URL))
	server.Close()
	if _, err := client.GetToken(context.Background(), "wx-fixture", "fixture-secret"); err == nil {
		t.Fatal("网络失败不得伪装为成功")
	}
}

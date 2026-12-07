package wechatshop

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"hivemtk-user/internal/channelbot/core"
)

const (
	defaultAPIBase   = "https://api.weixin.qq.com"
	tokenCacheMargin = 5 * time.Minute
)

// Error 保留 HTTP 200 内的微信业务错误码。
type Error struct {
	ErrCode    int
	ErrMsg     string
	Op         string
	StatusCode int
}

func (e *Error) Error() string {
	return fmt.Sprintf("wechatshop %s: errcode=%d errmsg=%s", e.Op, e.ErrCode, e.ErrMsg)
}

// Client 小店自研客服 API 客户端；AccessToken 按 AppID/Secret 普通缓存。
type Client struct {
	core.BaseClient
	mu     sync.Mutex
	tokens map[string]cachedToken
}

type cachedToken struct {
	value  string
	expire time.Time
}

func NewClient(options ...core.ClientOption) *Client {
	options = append([]core.ClientOption{core.WithBaseURL(defaultAPIBase)}, options...)
	return &Client{BaseClient: core.NewBaseClient(options...), tokens: map[string]cachedToken{}}
}

type tokenResponse struct {
	ErrCode     int    `json:"errcode"`
	ErrMsg      string `json:"errmsg"`
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

func (c *Client) GetToken(ctx context.Context, appID, appSecret string) (string, error) {
	key := appID + "\x00" + appSecret
	c.mu.Lock()
	if token, ok := c.tokens[key]; ok && time.Now().Before(token.expire) {
		c.mu.Unlock()
		return token.value, nil
	}
	c.mu.Unlock()
	body, _ := json.Marshal(map[string]any{
		"grant_type": "client_credential", "appid": appID, "secret": appSecret, "force_refresh": false,
	})
	raw, status, err := c.DoJSONBytes(ctx, http.MethodPost, c.BaseURL+"/cgi-bin/stable_token", body, nil)
	if err != nil {
		return "", fmt.Errorf("wechatshop stable_token network: %w", err)
	}
	var response tokenResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		return "", fmt.Errorf("wechatshop stable_token decode status=%d: %w", status, err)
	}
	if response.ErrCode != 0 {
		return "", &Error{ErrCode: response.ErrCode, ErrMsg: response.ErrMsg, Op: "stable_token", StatusCode: status}
	}
	if status < 200 || status >= 300 || response.AccessToken == "" {
		return "", &Error{ErrMsg: "empty access_token", Op: "stable_token", StatusCode: status}
	}
	ttl := time.Duration(response.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = time.Hour
	}
	if ttl > tokenCacheMargin {
		ttl -= tokenCacheMargin
	}
	c.mu.Lock()
	c.tokens[key] = cachedToken{value: response.AccessToken, expire: time.Now().Add(ttl)}
	c.mu.Unlock()
	return response.AccessToken, nil
}

// SendMsgReq 是 sendmsg 的官方字段，不是企微客服 touser/open_kfid 契约。
type SendMsgReq struct {
	RequestID string    `json:"request_id"`
	OpenID    string    `json:"open_id"`
	MsgType   string    `json:"msg_type"`
	Text      *TextBody `json:"text,omitempty"`
}

func (c *Client) SendMsg(ctx context.Context, accessToken string, request *SendMsgReq) (string, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return "", err
	}
	endpoint := c.BaseURL + "/channels/ec/commkf/sendmsg?access_token=" + url.QueryEscape(accessToken)
	raw, status, err := c.DoJSONBytes(ctx, http.MethodPost, endpoint, body, nil)
	if err != nil {
		return "", fmt.Errorf("wechatshop sendmsg network: %w", err)
	}
	var response struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
		MsgID   string `json:"msg_id"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return "", fmt.Errorf("wechatshop sendmsg decode status=%d: %w", status, err)
	}
	if response.ErrCode != 0 {
		return "", &Error{ErrCode: response.ErrCode, ErrMsg: response.ErrMsg, Op: "sendmsg", StatusCode: status}
	}
	if status < 200 || status >= 300 || response.MsgID == "" {
		return "", &Error{ErrMsg: "missing msg_id", Op: "sendmsg", StatusCode: status}
	}
	return response.MsgID, nil
}

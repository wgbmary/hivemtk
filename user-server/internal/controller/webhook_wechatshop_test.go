package controller

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"hivemtk-user/internal/model"
	dbutil "hivemtk-user/internal/pkg/db"
	"hivemtk-user/internal/pkg/tenant"
	"hivemtk-user/internal/pkg/testutil"
	"hivemtk-user/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	shopControllerToken  = "shop-controller-token"
	shopControllerAESKey = "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG"
	shopControllerAppID  = "wx-controller-shop"
)

type shopControllerEnv struct {
	db  *gorm.DB
	gin *gin.Engine
}

func newShopControllerEnv(t *testing.T) *shopControllerEnv {
	t.Helper()
	if os.Getenv("POSTGRES_TEST_PASSWORD") == "" && os.Getenv("POSTGRES_PASSWORD") == "" {
		t.Skip("DB-gated: set POSTGRES_TEST_PASSWORD to run WeChat Shop callback integration tests")
	}
	t.Setenv("ALLOW_INSECURE_WEBHOOK", "")
	database := testutil.NewTestDB(t,
		&model.WebhookEvent{}, &model.MessageHub{},
		&model.InboxConversation{}, &model.IntegrationAccount{}, &model.CustomerSession{},
		&model.SessionMessage{}, &model.AgentStatus{}, &model.AISuggestion{}, &model.FAQEntry{},
		&model.SOPTemplate{}, &model.Customer{}, &model.AIAgent{}, &model.ChannelAgentBinding{},
		&model.ChannelEventAudit{}, &model.WeChatShopAccount{},
	)
	dbutil.SetTestDB(database)
	t.Cleanup(func() { dbutil.SetTestDB(nil) })
	svc := service.NewWebhookService()
	t.Cleanup(func() { svc.Stop(context.Background()) })
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	NewWebhookController(svc).RegisterRoutes(engine)
	return &shopControllerEnv{db: database, gin: engine}
}

func shopControllerSignature(parts ...string) string {
	sort.Strings(parts)
	sum := sha1.Sum([]byte(strings.Join(parts, "")))
	return hex.EncodeToString(sum[:])
}

func shopControllerCiphertext(t *testing.T, plain []byte, appID string) string {
	t.Helper()
	key, _ := base64.StdEncoding.DecodeString(shopControllerAESKey + "=")
	buffer := bytes.Repeat([]byte{1}, 16)
	length := make([]byte, 4)
	binary.BigEndian.PutUint32(length, uint32(len(plain)))
	buffer = append(buffer, length...)
	buffer = append(buffer, plain...)
	buffer = append(buffer, appID...)
	padding := aes.BlockSize - len(buffer)%aes.BlockSize
	buffer = append(buffer, bytes.Repeat([]byte{byte(padding)}, padding)...)
	out := make([]byte, len(buffer))
	block, _ := aes.NewCipher(key)
	cipher.NewCBCEncrypter(block, key[:aes.BlockSize]).CryptBlocks(out, buffer)
	return base64.StdEncoding.EncodeToString(out)
}

func shopControllerRequest(t *testing.T, accountID uint, appID, content string) ([]byte, string) {
	t.Helper()
	plain := []byte(fmt.Sprintf(`{"ToUserName":"shop-user","FromUserName":"customer-open-id","CreateTime":1700000000,"MsgType":"event","Event":"commkf_send_msg_to_kf","msg_id":"shop-message-1","msg_event":{"event_type":"EVENT_TYPE_SEND_MSG","msg_type":{"text":{"content":%q}}}}`, content))
	encrypted := shopControllerCiphertext(t, plain, appID)
	body, _ := json.Marshal(map[string]string{"Encrypt": encrypted})
	query := fmt.Sprintf("msg_signature=%s&timestamp=1700000000&nonce=shop-nonce",
		shopControllerSignature(shopControllerToken, "1700000000", "shop-nonce", encrypted))
	return body, fmt.Sprintf("/api/webhook/wechatshop/%d?%s", accountID, query)
}

func (e *shopControllerEnv) post(path string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	e.gin.ServeHTTP(recorder, req)
	return recorder
}

func TestWeChatShopCallbackFullChain(t *testing.T) {
	env := newShopControllerEnv(t)
	account := &model.WeChatShopAccount{AccountName: "模拟小店", AppID: shopControllerAppID,
		AppSecret: "fixture-secret", Token: shopControllerToken, AESKey: shopControllerAESKey, Status: 1}
	if err := env.db.Create(account).Error; err != nil {
		t.Fatal(err)
	}
	body, path := shopControllerRequest(t, account.ID, shopControllerAppID, "小店客户咨询")

	badPath := strings.Replace(path, "msg_signature=", "msg_signature=bad", 1)
	if response := env.post(badPath, body); response.Code != http.StatusUnauthorized {
		t.Fatalf("错签应 401，got %d %s", response.Code, response.Body.String())
	}
	wrongBody, wrongPath := shopControllerRequest(t, account.ID, "wx-wrong-app", "错误店铺")
	if response := env.post(wrongPath, wrongBody); response.Code != http.StatusBadRequest {
		t.Fatalf("错误 AppID 应 400，got %d %s", response.Code, response.Body.String())
	}
	var events int64
	if err := env.db.Model(&model.WebhookEvent{}).Count(&events).Error; err != nil || events != 0 {
		t.Fatalf("错误请求不得落库: events=%d err=%v", events, err)
	}

	if response := env.post(path, body); response.Code != http.StatusOK || response.Body.String() != "success" {
		t.Fatalf("合法 POST 应原样 success，got %d %q", response.Code, response.Body.String())
	}
	deadline := time.Now().Add(8 * time.Second)
	for {
		var hub model.MessageHub
		err := env.db.Where("platform = ? AND content = ?", model.ChannelWeChatShop, "小店客户咨询").First(&hub).Error
		if err == nil {
			if hub.MsgID != "wechatshop_shop-message-1" || hub.SenderID != "customer-open-id" || hub.ConversationID != "customer-open-id" {
				t.Fatalf("入站映射错误: %+v", hub)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待统一入站超时: %v", err)
		}
		time.Sleep(80 * time.Millisecond)
	}
	if response := env.post(path, body); response.Code != http.StatusOK {
		t.Fatalf("重复推送应幂等成功，got %d %s", response.Code, response.Body.String())
	}
	time.Sleep(300 * time.Millisecond)
	var hubs int64
	if err := env.db.Model(&model.MessageHub{}).Where("platform = ? AND content = ?", model.ChannelWeChatShop, "小店客户咨询").Count(&hubs).Error; err != nil || hubs != 1 {
		t.Fatalf("重复推送不得重复入账: hubs=%d err=%v", hubs, err)
	}
}

func TestWeChatShopURLVerifyAndUnknownOrDisabledAccount(t *testing.T) {
	env := newShopControllerEnv(t)
	account := &model.WeChatShopAccount{AccountName: "模拟小店", AppID: shopControllerAppID,
		AppSecret: "fixture-secret", Token: shopControllerToken, AESKey: shopControllerAESKey, Status: 1}
	if err := env.db.Create(account).Error; err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/webhook/wechatshop/%d?signature=%s&timestamp=1700000000&nonce=shop-nonce&echostr=echo-plain",
		account.ID, shopControllerSignature(shopControllerToken, "1700000000", "shop-nonce"))
	req := httptest.NewRequest(http.MethodGet, path, nil)
	recorder := httptest.NewRecorder()
	env.gin.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK || recorder.Body.String() != "echo-plain" {
		t.Fatalf("GET 地址验证失败: %d %q", recorder.Code, recorder.Body.String())
	}

	account.Status = 0
	if err := env.db.Save(account).Error; err != nil {
		t.Fatal(err)
	}
	body, postPath := shopControllerRequest(t, account.ID, shopControllerAppID, "停用账号")
	if response := env.post(postPath, body); response.Code != http.StatusUnauthorized {
		t.Fatalf("停用账号应拒绝，got %d", response.Code)
	}

	oldMode := tenant.CurrentMode()
	tenant.SetMode(tenant.ModeOn)
	t.Cleanup(func() { tenant.SetMode(oldMode) })
	unknownBody, unknownPath := shopControllerRequest(t, 999999, shopControllerAppID, "未知账号")
	if response := env.post(unknownPath, unknownBody); response.Code != http.StatusNotFound {
		t.Fatalf("多租户未知账号应 404，got %d %s", response.Code, response.Body.String())
	}
	var events int64
	if err := env.db.Model(&model.WebhookEvent{}).Count(&events).Error; err != nil || events != 0 {
		t.Fatalf("停用或未知账号不得落库: events=%d err=%v", events, err)
	}
}

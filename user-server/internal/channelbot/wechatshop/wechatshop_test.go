package wechatshop

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

const (
	testToken  = "shop-test-token"
	testAESKey = "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG"
	testAppID  = "wx-test-shop-app"
)

func testSignature(parts ...string) string {
	sort.Strings(parts)
	sum := sha1.Sum([]byte(strings.Join(parts, "")))
	return hex.EncodeToString(sum[:])
}

func TestVerifyURLSignatureUsesThreeOfficialFields(t *testing.T) {
	timestamp, nonce := "1700000000", "nonce-1"
	signature := testSignature(testToken, timestamp, nonce)
	if !VerifyURLSignature(testToken, signature, timestamp, nonce) {
		t.Fatal("合法 GET 三字段签名应通过")
	}
	if VerifyURLSignature(testToken, signature, timestamp, "changed") {
		t.Fatal("篡改 nonce 必须拒绝")
	}
	if VerifyURLSignature("", signature, timestamp, nonce) {
		t.Fatal("空 Token 必须拒绝")
	}
}

func TestVerifyMessageSignatureUsesCiphertext(t *testing.T) {
	timestamp, nonce, encrypted := "1700000001", "nonce-2", "ciphertext"
	signature := testSignature(testToken, timestamp, nonce, encrypted)
	if !VerifyMessageSignature(testToken, signature, timestamp, nonce, encrypted) {
		t.Fatal("合法 POST 四字段签名应通过")
	}
	if VerifyMessageSignature(testToken, signature, timestamp, nonce, "changed") {
		t.Fatal("篡改密文必须拒绝")
	}
	if VerifyMessageSignature(testToken, signature, timestamp, nonce, "") {
		t.Fatal("空密文必须拒绝")
	}
}

func encryptTestMessage(t *testing.T, message []byte, appID string, mutate func([]byte)) string {
	t.Helper()
	key, err := base64.StdEncoding.DecodeString(testAESKey + "=")
	if err != nil {
		t.Fatal(err)
	}
	plain := bytes.Repeat([]byte{0x7a}, 16)
	length := make([]byte, 4)
	binary.BigEndian.PutUint32(length, uint32(len(message)))
	plain = append(plain, length...)
	plain = append(plain, message...)
	plain = append(plain, appID...)
	padding := aes.BlockSize - len(plain)%aes.BlockSize
	plain = append(plain, bytes.Repeat([]byte{byte(padding)}, padding)...)
	if mutate != nil {
		mutate(plain)
	}
	out := make([]byte, len(plain))
	block, _ := aes.NewCipher(key)
	cipher.NewCBCEncrypter(block, key[:aes.BlockSize]).CryptBlocks(out, plain)
	return base64.StdEncoding.EncodeToString(out)
}

func TestDecryptValidatesAppIDAndPadding(t *testing.T) {
	plain := []byte(`{"MsgType":"event"}`)
	encrypted := encryptTestMessage(t, plain, testAppID, nil)
	got, err := Decrypt(testAESKey, encrypted, testAppID)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("Decrypt = %q, %v", got, err)
	}
	wrongAppID := encryptTestMessage(t, plain, "wx-other-app", nil)
	if _, err := Decrypt(testAESKey, wrongAppID, testAppID); err == nil {
		t.Fatal("尾部 AppID 不匹配必须拒绝")
	}
	badPadding := encryptTestMessage(t, plain, testAppID, func(p []byte) { p[len(p)-1] = 0 })
	if _, err := Decrypt(testAESKey, badPadding, testAppID); err == nil {
		t.Fatal("非法 PKCS#7 填充必须拒绝")
	}
}

func TestParseEnvelopeAndDecryptRoundTrip(t *testing.T) {
	plain := []byte(`{"ToUserName":"shop-user","FromUserName":"customer-open-id","CreateTime":1700000002,"MsgType":"event","Event":"commkf_send_msg_to_kf","msg_id":"official-1","msg_event":{"event_type":"EVENT_TYPE_SEND_MSG","msg_type":{"text":{"content":"你好"}}}}`)
	encrypted := encryptTestMessage(t, plain, testAppID, nil)
	body, _ := json.Marshal(map[string]string{"Encrypt": encrypted})
	var envelope Envelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatal(err)
	}
	decrypted, err := Decrypt(testAESKey, envelope.Encrypt, testAppID)
	if err != nil {
		t.Fatal(err)
	}
	message, err := ParseMessage(decrypted)
	if err != nil || message.MsgID != "official-1" || message.MsgEvent.EventType != EventTypeSendMessage {
		t.Fatalf("ParseMessage = %+v, %v", message, err)
	}
}

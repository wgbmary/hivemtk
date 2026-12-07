// Package wechatshop 实现微信小店自研客服的安全回调协议。
package wechatshop

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"hivemtk-user/internal/channelbot/core"
	"hivemtk-user/internal/pkg/protocolhash"
)

// Envelope 是小店安全模式 POST 的外层密文结构。
type Envelope struct {
	Encrypt string `json:"Encrypt"`
}

// VerifyURLSignature 校验 GET 地址验证的 signature(Token,timestamp,nonce)。
func VerifyURLSignature(token, signature, timestamp, nonce string) bool {
	if token == "" || signature == "" || timestamp == "" || nonce == "" {
		return false
	}
	return verifySignature(signature, token, timestamp, nonce)
}

// VerifyMessageSignature 校验 POST 的 msg_signature(Token,timestamp,nonce,Encrypt)。
func VerifyMessageSignature(token, signature, timestamp, nonce, encrypted string) bool {
	if token == "" || signature == "" || timestamp == "" || nonce == "" || encrypted == "" {
		return false
	}
	return verifySignature(signature, token, timestamp, nonce, encrypted)
}

func verifySignature(signature string, parts ...string) bool {
	sort.Strings(parts)
	sum := protocolhash.LegacyProtocolSHA1([]byte(strings.Join(parts, "")))
	return core.SecureEqual(strings.ToLower(signature), hex.EncodeToString(sum[:]))
}

// Decrypt 按 EncodingAESKey 解密并同时校验消息长度与尾部 AppID。
func Decrypt(encodingAESKey, ciphertext, appID string) ([]byte, error) {
	if len(encodingAESKey) != 43 {
		return nil, fmt.Errorf("wechatshop: EncodingAESKey 长度必须为 43")
	}
	key, err := base64.StdEncoding.DecodeString(encodingAESKey + "=")
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("wechatshop: EncodingAESKey 无效")
	}
	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil || len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("wechatshop: 密文无效")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("wechatshop: 初始化 AES: %w", err)
	}
	plain := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, key[:aes.BlockSize]).CryptBlocks(plain, data)
	plain, err = unpadPKCS7(plain, aes.BlockSize)
	if err != nil {
		return nil, err
	}
	if len(plain) < 20 {
		return nil, fmt.Errorf("wechatshop: 明文长度不足")
	}
	messageLength := uint64(binary.BigEndian.Uint32(plain[16:20]))
	messageEnd := uint64(20) + messageLength
	if messageEnd > uint64(len(plain)) {
		return nil, fmt.Errorf("wechatshop: 消息长度越界")
	}
	if appID == "" || string(plain[messageEnd:]) != appID {
		return nil, fmt.Errorf("wechatshop: AppID 不匹配")
	}
	message := make([]byte, int(messageLength))
	copy(message, plain[20:messageEnd])
	return message, nil
}

func unpadPKCS7(plain []byte, blockSize int) ([]byte, error) {
	if len(plain) == 0 || len(plain)%blockSize != 0 {
		return nil, fmt.Errorf("wechatshop: 明文块长度无效")
	}
	padding := int(plain[len(plain)-1])
	if padding == 0 || padding > blockSize || padding > len(plain) {
		return nil, fmt.Errorf("wechatshop: PKCS#7 填充无效")
	}
	for _, value := range plain[len(plain)-padding:] {
		if int(value) != padding {
			return nil, fmt.Errorf("wechatshop: PKCS#7 填充不一致")
		}
	}
	return plain[:len(plain)-padding], nil
}

// ParseMessage 只解析已验签、已解密且 AppID 已验证的明文。
func ParseMessage(plain []byte) (*Message, error) {
	var message Message
	if err := json.Unmarshal(plain, &message); err != nil {
		return nil, fmt.Errorf("wechatshop: 解析消息: %w", err)
	}
	return &message, nil
}

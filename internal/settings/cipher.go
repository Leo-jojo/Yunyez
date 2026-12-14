package settings

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// cipherPrefix 标记密文格式，便于将来轮换算法。
const cipherPrefix = "yunyez_v1:"

// ErrNoKey 表示未配置主密钥，无法加解密。
var ErrNoKey = errors.New("settings: 未配置主密钥（YUNYEZ_SECRET_KEY）")

// Cipher 用 AES-256-GCM 加解密运行时配置。
//
// 主密钥只能来自环境变量或密钥管理服务：把它放进数据库等于没加密。
type Cipher struct {
	aead cipher.AEAD
}

// ParseKey 接受 base64(32 字节) 或 64 位 hex，返回 32 字节主密钥。
func ParseKey(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrNoKey
	}
	if len(raw) == 64 {
		if key, err := hex.DecodeString(raw); err == nil {
			return key, nil
		}
	}
	if key, err := base64.StdEncoding.DecodeString(raw); err == nil {
		if len(key) != 32 {
			return nil, fmt.Errorf("settings: base64 主密钥必须是 32 字节，当前 %d", len(key))
		}
		return key, nil
	}
	return nil, fmt.Errorf("settings: 主密钥必须是 64 位 hex 或 base64(32 字节)")
}

// NewCipher 用原始密钥构造。
func NewCipher(key []byte) (*Cipher, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("settings: 主密钥必须 32 字节，当前 %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("settings: 初始化 AES: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("settings: 初始化 GCM: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// NewCipherFromEnv 从原始字符串解析并构造。
func NewCipherFromEnv(raw string) (*Cipher, error) {
	key, err := ParseKey(raw)
	if err != nil {
		return nil, err
	}
	return NewCipher(key)
}

// Encrypt 加密明文，附加 aad 绑定用途（防止密文跨段挪用）。
func (c *Cipher) Encrypt(plaintext []byte, aad string) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("settings: 生成 nonce: %w", err)
	}
	sealed := c.aead.Seal(nonce, nonce, plaintext, []byte(aad))
	out := make([]byte, 0, len(cipherPrefix)+base64.StdEncoding.EncodedLen(len(sealed)))
	out = append(out, cipherPrefix...)
	out = base64.StdEncoding.AppendEncode(out, sealed)
	return out, nil
}

// Decrypt 解密 Encrypt 的产物。
func (c *Cipher) Decrypt(ciphertext []byte, aad string) ([]byte, error) {
	s := string(ciphertext)
	if !strings.HasPrefix(s, cipherPrefix) {
		return nil, errors.New("settings: 密文格式不识别（缺少版本前缀）")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(s, cipherPrefix))
	if err != nil {
		return nil, fmt.Errorf("settings: 密文 base64 解码失败: %w", err)
	}
	ns := c.aead.NonceSize()
	if len(raw) < ns {
		return nil, errors.New("settings: 密文长度不足")
	}
	plain, err := c.aead.Open(nil, raw[:ns], raw[ns:], []byte(aad))
	if err != nil {
		return nil, fmt.Errorf("settings: 解密失败（主密钥不匹配或密文被篡改）: %w", err)
	}
	return plain, nil
}

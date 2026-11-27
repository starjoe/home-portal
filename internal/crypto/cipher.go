package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const cipherVersionPrefix = "v1:"

// Cipher 提供基于 AES-256-GCM 的敏感凭证加解密能力
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher 使用 32 字节主密钥初始化 AES-256-GCM 加密器
func NewCipher(key []byte) (*Cipher, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("主密钥长度必须为 32 字节，当前为 %d 字节", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("创建 AES 密码块失败: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("创建 GCM 失败: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// Encrypt 加密明文字符串，输出格式为 v1:<base64(nonce||ciphertext)>
func (c *Cipher) Encrypt(plain string) (string, error) {
	if c == nil || c.aead == nil {
		return "", errors.New("加密器未初始化")
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("生成随机 nonce 失败: %w", err)
	}
	sealed := c.aead.Seal(nonce, nonce, []byte(plain), nil)
	return cipherVersionPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt 解密由 Encrypt 生成的密文
func (c *Cipher) Decrypt(encoded string) (string, error) {
	if c == nil || c.aead == nil {
		return "", errors.New("加密器未初始化")
	}
	if !strings.HasPrefix(encoded, cipherVersionPrefix) {
		return "", errors.New("不支持的密文版本格式")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(encoded, cipherVersionPrefix))
	if err != nil {
		return "", fmt.Errorf("密文 Base64 解码失败: %w", err)
	}
	nonceSize := c.aead.NonceSize()
	if len(raw) < nonceSize {
		return "", errors.New("密文长度非法")
	}
	nonce, ciphertext := raw[:nonceSize], raw[nonceSize:]
	plain, err := c.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("密文校验或解密失败: %w", err)
	}
	return string(plain), nil
}

// LoadOrGenerateMasterKey 优先解析环境变量密钥，否则从 keyPath 读取或首次生成 0600 密钥文件
func LoadOrGenerateMasterKey(envKey, keyPath string) ([]byte, error) {
	if trimmed := strings.TrimSpace(envKey); trimmed != "" {
		return parseKeyMaterial(trimmed)
	}

	if data, err := os.ReadFile(keyPath); err == nil {
		return parseKeyMaterial(strings.TrimSpace(string(data)))
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取主密钥文件失败: %w", err)
	}

	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("生成随机主密钥失败: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(keyPath), 0o750); err != nil {
		return nil, fmt.Errorf("创建密钥目录失败: %w", err)
	}
	hexKey := hex.EncodeToString(key) + "\n"
	if err := os.WriteFile(keyPath, []byte(hexKey), 0o600); err != nil {
		return nil, fmt.Errorf("写入主密钥文件失败: %w", err)
	}
	return key, nil
}

func parseKeyMaterial(s string) ([]byte, error) {
	if len(s) == 64 {
		if b, err := hex.DecodeString(s); err == nil && len(b) == 32 {
			return b, nil
		}
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil && len(b) == 32 {
		return b, nil
	}
	return nil, errors.New("主密钥必须是 64 位 Hex 或 32 字节 Base64 编码")
}

// MaskSecret 对敏感凭证值进行安全脱敏展示
func MaskSecret(val string) string {
	val = strings.TrimSpace(val)
	if val == "" {
		return ""
	}
	if len(val) <= 6 {
		return "******"
	}
	return val[:3] + "******" + val[len(val)-3:]
}

package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	KDFNameArgon2id  = "argon2id"
	KDFNameMasterKey = "master-key"

	defaultArgon2Time    uint32 = 3
	defaultArgon2Memory  uint32 = 64 * 1024 // 64 MiB
	defaultArgon2Threads uint8  = 4
	minPassphraseRunes          = 6
)

// KDFParams 描述备份文件的密钥派生或加密方式元数据
type KDFParams struct {
	Name    string `json:"name"`
	Salt    string `json:"salt,omitempty"`
	Time    uint32 `json:"time,omitempty"`
	Memory  uint32 `json:"memory,omitempty"`
	Threads uint8  `json:"threads,omitempty"`
}

// EncryptWithPassphrase 使用 Argon2id 从用户密码派生 32 字节密钥，并用 AES-256-GCM 加密明文载荷
func EncryptWithPassphrase(plain []byte, passphrase string) (KDFParams, string, string, error) {
	if len([]rune(strings.TrimSpace(passphrase))) < minPassphraseRunes {
		return KDFParams{}, "", "", errors.New("备份密码长度不能少于 6 个字符")
	}

	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return KDFParams{}, "", "", fmt.Errorf("生成随机盐失败: %w", err)
	}

	key := argon2.IDKey([]byte(passphrase), salt, defaultArgon2Time, defaultArgon2Memory, defaultArgon2Threads, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return KDFParams{}, "", "", fmt.Errorf("初始化 AES 加密器失败: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return KDFParams{}, "", "", fmt.Errorf("初始化 GCM 失败: %w", err)
	}

	nonce := make([]byte, aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return KDFParams{}, "", "", fmt.Errorf("生成随机 nonce 失败: %w", err)
	}

	sealed := aead.Seal(nil, nonce, plain, nil)
	kdf := KDFParams{
		Name:    KDFNameArgon2id,
		Salt:    base64.StdEncoding.EncodeToString(salt),
		Time:    defaultArgon2Time,
		Memory:  defaultArgon2Memory,
		Threads: defaultArgon2Threads,
	}
	return kdf, base64.StdEncoding.EncodeToString(nonce), base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptWithPassphrase 使用备份中的 KDF 参数与用户密码派生密钥并解密 AES-256-GCM 载荷
func DecryptWithPassphrase(kdf KDFParams, nonceB64, ciphertextB64, passphrase string) ([]byte, error) {
	if kdf.Name != KDFNameArgon2id {
		return nil, fmt.Errorf("不支持的密钥派生算法: %s", kdf.Name)
	}
	if passphrase == "" {
		return nil, errors.New("请输入备份解密密码")
	}
	// 限制 KDF 参数上下限，防止恶意备份文件导致内存 DoS
	if kdf.Time < 1 || kdf.Time > 10 || kdf.Memory < 8*1024 || kdf.Memory > 256*1024 || kdf.Threads < 1 || kdf.Threads > 16 {
		return nil, errors.New("备份文件的 KDF 参数超出安全范围")
	}

	salt, err := base64.StdEncoding.DecodeString(kdf.Salt)
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return nil, errors.New("备份文件盐值格式非法")
	}
	nonce, err := base64.StdEncoding.DecodeString(nonceB64)
	if err != nil {
		return nil, errors.New("备份文件 nonce 格式非法")
	}
	ciphertext, err := base64.StdEncoding.DecodeString(ciphertextB64)
	if err != nil {
		return nil, errors.New("备份文件密文格式非法")
	}

	key := argon2.IDKey([]byte(passphrase), salt, kdf.Time, kdf.Memory, kdf.Threads, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("初始化 AES 解密器失败: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("初始化 GCM 失败: %w", err)
	}
	if len(nonce) != aead.NonceSize() {
		return nil, errors.New("备份文件 nonce 长度非法")
	}

	plain, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, errors.New("备份密码错误或备份文件已损坏")
	}
	return plain, nil
}

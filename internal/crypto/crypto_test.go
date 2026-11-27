package crypto

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCipherRoundTripAndTamper(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	c, err := NewCipher(key)
	if err != nil {
		t.Fatalf("NewCipher failed: %v", err)
	}

	plain := `{"api_key":"abc","api_secret":"super-secret-value"}`
	enc, err := c.Encrypt(plain)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	if enc == plain {
		t.Fatalf("expected ciphertext to differ from plaintext")
	}

	dec, err := c.Decrypt(enc)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if dec != plain {
		t.Fatalf("expected %q, got %q", plain, dec)
	}

	// 篡改密文尾部字符，应解密失败
	tampered := enc[:len(enc)-1] + "A"
	if tampered == enc {
		tampered = enc[:len(enc)-1] + "B"
	}
	if _, err := c.Decrypt(tampered); err == nil {
		t.Fatalf("expected tampered ciphertext to fail decryption")
	}
}

func TestLoadOrGenerateMasterKey(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "master.key")

	k1, err := LoadOrGenerateMasterKey("", keyPath)
	if err != nil {
		t.Fatalf("generate master key failed: %v", err)
	}
	if len(k1) != 32 {
		t.Fatalf("expected 32 bytes, got %d", len(k1))
	}
	if _, err := os.Stat(keyPath); err != nil {
		t.Fatalf("expected key file to exist: %v", err)
	}

	k2, err := LoadOrGenerateMasterKey("", keyPath)
	if err != nil {
		t.Fatalf("reload master key failed: %v", err)
	}
	if string(k1) != string(k2) {
		t.Fatalf("reloaded master key mismatch")
	}
}

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("Homelab#2026")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	ok, err := VerifyPassword("Homelab#2026", hash)
	if err != nil || !ok {
		t.Fatalf("expected password verification to succeed, ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword("wrong-pass", hash)
	if err != nil {
		t.Fatalf("unexpected error on wrong password: %v", err)
	}
	if ok {
		t.Fatalf("expected wrong password to fail verification")
	}
}

func TestTOTPAndRecoveryCodes(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret failed: %v", err)
	}
	now := time.Unix(1700000000, 0)
	code, err := GenerateTOTPCodeAt(secret, now)
	if err != nil {
		t.Fatalf("GenerateTOTPCodeAt failed: %v", err)
	}
	if !ValidateTOTP(secret, code, now) {
		t.Fatalf("expected current window TOTP code to be valid")
	}
	if !ValidateTOTP(secret, code, now.Add(25*time.Second)) {
		t.Fatalf("expected adjacent window TOTP code to be valid")
	}
	if ValidateTOTP(secret, "000000", now) && code != "000000" {
		t.Fatalf("expected wrong TOTP code to be rejected")
	}

	plain, hashes, err := GenerateRecoveryCodes(8)
	if err != nil {
		t.Fatalf("GenerateRecoveryCodes failed: %v", err)
	}
	if len(plain) != 8 || len(hashes) != 8 {
		t.Fatalf("expected 8 recovery codes")
	}
	if HashToken(plain[0]) != hashes[0] {
		t.Fatalf("recovery code hash mismatch")
	}
}

func TestPassphraseEncryptAndDecrypt(t *testing.T) {
	payload := []byte(`{"site_title":"HomeLab","secret":"token-123"}`)

	if _, _, _, err := EncryptWithPassphrase(payload, "12345"); err == nil {
		t.Fatalf("expected short passphrase to be rejected")
	}
	if _, _, _, err := EncryptWithPassphrase(payload, "      "); err == nil {
		t.Fatalf("expected whitespace-only passphrase to be rejected")
	}

	kdf, nonce, ct, err := EncryptWithPassphrase(payload, "Backup#2026")
	if err != nil {
		t.Fatalf("EncryptWithPassphrase failed: %v", err)
	}
	if kdf.Name != KDFNameArgon2id || nonce == "" || ct == "" {
		t.Fatalf("unexpected KDF output: %+v", kdf)
	}

	got, err := DecryptWithPassphrase(kdf, nonce, ct, "Backup#2026")
	if err != nil {
		t.Fatalf("DecryptWithPassphrase failed: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("expected %q, got %q", payload, got)
	}

	if _, err := DecryptWithPassphrase(kdf, nonce, ct, "WrongPass"); err == nil {
		t.Fatalf("expected wrong passphrase to fail")
	}

	// 异常 KDF 参数必须被拒绝以防止内存 DoS
	badKDF := kdf
	badKDF.Memory = 1024 * 1024 // 1 GiB
	if _, err := DecryptWithPassphrase(badKDF, nonce, ct, "Backup#2026"); err == nil {
		t.Fatalf("expected excessive KDF memory to be rejected")
	}
}

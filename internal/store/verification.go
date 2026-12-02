package store

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"homelab-portal/internal/models"
)

const (
	EmailCodeCooldown       = 60 * time.Second
	EmailCodeTTL            = 10 * time.Minute
	EmailCodeMaxAttempts    = 5
	EmailCodeMaxPerHourAddr = 5
	EmailCodeMaxPerHourIP   = 15
)

var ErrInvalidVerificationCode = errors.New("验证码无效、错误次数过多或已过期")

// CheckEmailCodeRateLimit 检查发送验证码冷却与小时频次限制
func (s *Store) CheckEmailCodeRateLimit(ctx context.Context, email, purpose, clientIP string, now time.Time) (int, string, error) {
	email = normalizeEmail(email)
	nowUTC := now.UTC()

	var latestCreatedAt sql.NullTime
	err := s.db.QueryRowContext(ctx, `
SELECT created_at FROM email_verification_codes
WHERE email = ? AND purpose = ?
ORDER BY created_at DESC, id DESC LIMIT 1`, email, purpose).Scan(&latestCreatedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, "", err
	}
	if latestCreatedAt.Valid {
		elapsed := nowUTC.Sub(latestCreatedAt.Time.UTC())
		if elapsed < EmailCodeCooldown {
			wait := int(math.Ceil((EmailCodeCooldown - elapsed).Seconds()))
			if wait < 1 {
				wait = 1
			}
			return wait, fmt.Sprintf("发送过于频繁，请在 %d 秒后重试", wait), nil
		}
	}

	hourAgo := nowUTC.Add(-1 * time.Hour)
	var emailHourCount int
	if err := s.db.QueryRowContext(ctx, `
SELECT COUNT(1) FROM email_verification_codes
WHERE email = ? AND purpose = ? AND created_at > ?`, email, purpose, hourAgo).Scan(&emailHourCount); err != nil {
		return 0, "", err
	}
	if emailHourCount >= EmailCodeMaxPerHourAddr {
		return 60, "该邮箱请求验证码过于频繁，请稍后再试", nil
	}

	if clientIP != "" {
		var ipHourCount int
		if err := s.db.QueryRowContext(ctx, `
SELECT COUNT(1) FROM email_verification_codes
WHERE client_ip = ? AND created_at > ?`, clientIP, hourAgo).Scan(&ipHourCount); err != nil {
			return 0, "", err
		}
		if ipHourCount >= EmailCodeMaxPerHourIP {
			return 60, "当前网络请求验证码过于频繁，请稍后再试", nil
		}
	}

	return 0, "", nil
}

// CreateEmailVerificationCode 写入新的邮箱验证码并使同邮箱同用途旧未用验证码立即失效
func (s *Store) CreateEmailVerificationCode(ctx context.Context, rec *models.EmailVerificationCode) error {
	now := time.Now().UTC()
	rec.Email = normalizeEmail(rec.Email)
	if rec.ExpiresAt.IsZero() {
		rec.ExpiresAt = now.Add(EmailCodeTTL)
	} else {
		rec.ExpiresAt = rec.ExpiresAt.UTC()
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
UPDATE email_verification_codes SET used_at = ?
WHERE email = ? AND purpose = ? AND used_at IS NULL`, now, rec.Email, rec.Purpose); err != nil {
		return err
	}

	res, err := tx.ExecContext(ctx, `
INSERT INTO email_verification_codes (email, purpose, code_hash, client_ip, attempts, expires_at, created_at)
VALUES (?, ?, ?, ?, 0, ?, ?)`,
		rec.Email, rec.Purpose, rec.CodeHash, rec.ClientIP, rec.ExpiresAt, now)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	rec.ID = id
	rec.CreatedAt = now
	return nil
}

// DeleteEmailVerificationCode 删除指定验证码记录（用于邮件发送失败回滚）
func (s *Store) DeleteEmailVerificationCode(ctx context.Context, id int64) error {
	if id <= 0 {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM email_verification_codes WHERE id = ?`, id)
	return err
}

// VerifyAndConsumeEmailCode 校验最新有效验证码并原子消费；失败则累计尝试次数并在达到上限后失效
func (s *Store) VerifyAndConsumeEmailCode(ctx context.Context, email, purpose, codeHash string, now time.Time) error {
	email = normalizeEmail(email)
	nowUTC := now.UTC()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var id int64
	var storedHash string
	var attempts int
	err = tx.QueryRowContext(ctx, `
SELECT id, code_hash, attempts
FROM email_verification_codes
WHERE email = ? AND purpose = ? AND used_at IS NULL AND expires_at > ?
ORDER BY id DESC LIMIT 1`, email, purpose, nowUTC).Scan(&id, &storedHash, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidVerificationCode
	}
	if err != nil {
		return err
	}
	if attempts >= EmailCodeMaxAttempts {
		return ErrInvalidVerificationCode
	}

	if subtle.ConstantTimeCompare([]byte(storedHash), []byte(codeHash)) != 1 {
		nextAttempts := attempts + 1
		if nextAttempts >= EmailCodeMaxAttempts {
			_, _ = tx.ExecContext(ctx, `UPDATE email_verification_codes SET attempts = ?, used_at = ? WHERE id = ?`, nextAttempts, nowUTC, id)
		} else {
			_, _ = tx.ExecContext(ctx, `UPDATE email_verification_codes SET attempts = ? WHERE id = ?`, nextAttempts, id)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		return ErrInvalidVerificationCode
	}

	res, err := tx.ExecContext(ctx, `
UPDATE email_verification_codes SET used_at = ?
WHERE id = ? AND used_at IS NULL AND attempts < ?`, nowUTC, id, EmailCodeMaxAttempts)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return ErrInvalidVerificationCode
	}
	return tx.Commit()
}

// CleanupExpiredVerificationCodes 清理 24 小时前已失效或已过期的验证码记录
func (s *Store) CleanupExpiredVerificationCodes(ctx context.Context) (int64, error) {
	cutoff := time.Now().UTC().Add(-24 * time.Hour)
	res, err := s.db.ExecContext(ctx, `
DELETE FROM email_verification_codes
WHERE created_at < ? AND (used_at IS NOT NULL OR expires_at <= ?)`, cutoff, time.Now().UTC())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

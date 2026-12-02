package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"homelab-portal/internal/models"
)

var ErrNotFound = errors.New("记录不存在")

func normalizeEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// CountUsers 返回系统中的用户总数（用于判断是否首次启动初始化）
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM users`).Scan(&count)
	return count, err
}

// CreateUser 创建新用户
func (s *Store) CreateUser(ctx context.Context, u *models.User) error {
	now := time.Now().UTC()
	if u.DisplayName == "" {
		u.DisplayName = u.Username
	}
	u.Email = normalizeEmail(u.Email)
	if u.Email == "" {
		u.EmailVerified = false
	}
	if u.RecoveryCodesJSON == "" {
		u.RecoveryCodesJSON = "[]"
	}
	res, err := s.db.ExecContext(ctx, `
INSERT INTO users (username, display_name, email, email_verified, password_hash, role, totp_secret_enc, totp_enabled, recovery_codes_json, enabled, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.Username, u.DisplayName, u.Email, boolToInt(u.EmailVerified), u.PasswordHash, u.Role, u.TOTPSecretEnc,
		boolToInt(u.TOTPEnabled), u.RecoveryCodesJSON, boolToInt(u.Enabled), now, now,
	)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	u.ID = id
	u.CreatedAt = now
	u.UpdatedAt = now
	return nil
}

// GetUserByUsername 按用户名查询用户
func (s *Store) GetUserByUsername(ctx context.Context, username string) (*models.User, error) {
	return s.scanUser(s.db.QueryRowContext(ctx, `
SELECT id, username, display_name, email, email_verified, password_hash, role, totp_secret_enc, totp_enabled, recovery_codes_json, enabled, created_at, updated_at
FROM users WHERE username = ?`, username))
}

// GetUserByEmail 按邮箱查询用户（不区分大小写）
func (s *Store) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	norm := normalizeEmail(email)
	if norm == "" {
		return nil, ErrNotFound
	}
	return s.scanUser(s.db.QueryRowContext(ctx, `
SELECT id, username, display_name, email, email_verified, password_hash, role, totp_secret_enc, totp_enabled, recovery_codes_json, enabled, created_at, updated_at
FROM users WHERE email = ?`, norm))
}

// GetUserByID 按 ID 查询用户
func (s *Store) GetUserByID(ctx context.Context, id int64) (*models.User, error) {
	return s.scanUser(s.db.QueryRowContext(ctx, `
SELECT id, username, display_name, email, email_verified, password_hash, role, totp_secret_enc, totp_enabled, recovery_codes_json, enabled, created_at, updated_at
FROM users WHERE id = ?`, id))
}

func (s *Store) scanUser(row *sql.Row) (*models.User, error) {
	var u models.User
	var emailVerified, totpEnabled, enabled int
	err := row.Scan(
		&u.ID, &u.Username, &u.DisplayName, &u.Email, &emailVerified, &u.PasswordHash, &u.Role,
		&u.TOTPSecretEnc, &totpEnabled, &u.RecoveryCodesJSON, &enabled,
		&u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.EmailVerified = emailVerified != 0
	u.TOTPEnabled = totpEnabled != 0
	u.Enabled = enabled != 0
	return &u, nil
}

// ListUsers 列出所有用户
func (s *Store) ListUsers(ctx context.Context) ([]models.User, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, username, display_name, email, email_verified, password_hash, role, totp_secret_enc, totp_enabled, recovery_codes_json, enabled, created_at, updated_at
FROM users ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.User
	for rows.Next() {
		var u models.User
		var emailVerified, totpEnabled, enabled int
		if err := rows.Scan(
			&u.ID, &u.Username, &u.DisplayName, &u.Email, &emailVerified, &u.PasswordHash, &u.Role,
			&u.TOTPSecretEnc, &totpEnabled, &u.RecoveryCodesJSON, &enabled,
			&u.CreatedAt, &u.UpdatedAt,
		); err != nil {
			return nil, err
		}
		u.EmailVerified = emailVerified != 0
		u.TOTPEnabled = totpEnabled != 0
		u.Enabled = enabled != 0
		list = append(list, u)
	}
	return list, rows.Err()
}

// UpdateUser 更新用户基础信息（角色、显示名、邮箱、启用状态）
func (s *Store) UpdateUser(ctx context.Context, u *models.User) error {
	now := time.Now().UTC()
	u.Email = normalizeEmail(u.Email)
	if u.Email == "" {
		u.EmailVerified = false
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE users SET display_name = ?, email = ?, email_verified = ?, role = ?, enabled = ?, updated_at = ? WHERE id = ?`,
		u.DisplayName, u.Email, boolToInt(u.EmailVerified), u.Role, boolToInt(u.Enabled), now, u.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	u.UpdatedAt = now
	return nil
}

// SetUserEmailVerified 更新用户邮箱验证标记
func (s *Store) SetUserEmailVerified(ctx context.Context, userID int64, verified bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE users SET email_verified = ?, updated_at = ? WHERE id = ?`,
		boolToInt(verified), time.Now().UTC(), userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateUserPassword 更新用户密码哈希
func (s *Store) UpdateUserPassword(ctx context.Context, userID int64, passwordHash string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`,
		passwordHash, time.Now().UTC(), userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateUserTOTP 更新用户 2FA 配置与恢复码
func (s *Store) UpdateUserTOTP(ctx context.Context, userID int64, secretEnc string, enabled bool, recoveryCodesJSON string) error {
	res, err := s.db.ExecContext(ctx, `
UPDATE users SET totp_secret_enc = ?, totp_enabled = ?, recovery_codes_json = ?, updated_at = ? WHERE id = ?`,
		secretEnc, boolToInt(enabled), recoveryCodesJSON, time.Now().UTC(), userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteUser 删除用户
func (s *Store) DeleteUser(ctx context.Context, userID int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// CreateSession 创建登录会话
func (s *Store) CreateSession(ctx context.Context, sess *models.Session) error {
	now := time.Now().UTC()
	_, err := s.db.ExecContext(ctx, `
INSERT INTO sessions (token_hash, user_id, pending_2fa, client_ip, user_agent, expires_at, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
		sess.TokenHash, sess.UserID, boolToInt(sess.Pending2FA), sess.ClientIP, sess.UserAgent, sess.ExpiresAt.UTC(), now)
	if err != nil {
		return err
	}
	sess.CreatedAt = now
	return nil
}

// GetSession 查询未过期的会话及对应用户
func (s *Store) GetSession(ctx context.Context, tokenHash string) (*models.Session, *models.User, error) {
	var sess models.Session
	var u models.User
	var pending2FA, emailVerified, totpEnabled, enabled int
	err := s.db.QueryRowContext(ctx, `
SELECT s.token_hash, s.user_id, s.pending_2fa, s.client_ip, s.user_agent, s.expires_at, s.created_at,
       u.id, u.username, u.display_name, u.email, u.email_verified, u.password_hash, u.role, u.totp_secret_enc, u.totp_enabled, u.recovery_codes_json, u.enabled, u.created_at, u.updated_at
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = ? AND s.expires_at > ?`, tokenHash, time.Now().UTC()).Scan(
		&sess.TokenHash, &sess.UserID, &pending2FA, &sess.ClientIP, &sess.UserAgent, &sess.ExpiresAt, &sess.CreatedAt,
		&u.ID, &u.Username, &u.DisplayName, &u.Email, &emailVerified, &u.PasswordHash, &u.Role, &u.TOTPSecretEnc, &totpEnabled, &u.RecoveryCodesJSON, &enabled, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	sess.Pending2FA = pending2FA != 0
	u.EmailVerified = emailVerified != 0
	u.TOTPEnabled = totpEnabled != 0
	u.Enabled = enabled != 0
	return &sess, &u, nil
}

// CompleteSession2FA 将待验证 2FA 的会话升级为正式完整会话
func (s *Store) CompleteSession2FA(ctx context.Context, tokenHash string, newExpiry time.Time) error {
	res, err := s.db.ExecContext(ctx, `UPDATE sessions SET pending_2fa = 0, expires_at = ? WHERE token_hash = ?`,
		newExpiry.UTC(), tokenHash)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteSession 注销指定会话
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

// DeleteUserSessions 吊销某用户的所有会话（如密码修改或停用账号时）
func (s *Store) DeleteUserSessions(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

// CleanupExpiredSessions 清理已过期会话
func (s *Store) CleanupExpiredSessions(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, time.Now().UTC())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

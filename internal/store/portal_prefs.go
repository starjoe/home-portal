package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// GetUserPortalPrefs 获取指定用户的个人导航与壁纸偏好 JSON
func (s *Store) GetUserPortalPrefs(ctx context.Context, userID int64) (string, time.Time, error) {
	var dataJSON string
	var updatedAt time.Time
	err := s.db.QueryRowContext(ctx, `
SELECT data_json, updated_at
FROM user_portal_prefs
WHERE user_id = ?`, userID).Scan(&dataJSON, &updatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", time.Time{}, nil
		}
		return "", time.Time{}, err
	}
	return dataJSON, updatedAt, nil
}

// SaveUserPortalPrefs 保存或更新指定用户的个人导航与壁纸偏好 JSON
func (s *Store) SaveUserPortalPrefs(ctx context.Context, userID int64, dataJSON string) (time.Time, error) {
	now := time.Now().UTC()
	_, err := s.db.ExecContext(ctx, `
INSERT INTO user_portal_prefs (user_id, data_json, updated_at)
VALUES (?, ?, ?)
ON CONFLICT(user_id) DO UPDATE SET
	data_json = excluded.data_json,
	updated_at = excluded.updated_at`, userID, dataJSON, now)
	if err != nil {
		return time.Time{}, err
	}
	return now, nil
}

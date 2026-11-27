package store

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"homelab-portal/internal/models"
)

// AuditQueryFilter 审计日志查询过滤参数
type AuditQueryFilter struct {
	Action   string
	Status   string
	Keyword  string
	Page     int
	PageSize int
}

// CreateAuditLog 写入操作审计日志
func (s *Store) CreateAuditLog(ctx context.Context, entry *models.AuditLog) error {
	now := time.Now().UTC()
	if entry.DetailJSON == "" {
		entry.DetailJSON = "{}"
	}
	if entry.Status == "" {
		entry.Status = models.AuditSuccess
	}
	res, err := s.db.ExecContext(ctx, `
INSERT INTO audit_logs (user_id, username, action, target_type, target_id, client_ip, status, detail_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entry.UserID, entry.Username, entry.Action, entry.TargetType, entry.TargetID, entry.ClientIP, entry.Status, entry.DetailJSON, now)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	entry.ID = id
	entry.CreatedAt = now
	return nil
}

// RecordAudit 便捷写入结构化审计详情
func (s *Store) RecordAudit(ctx context.Context, userID int64, username, action, targetType, targetID, clientIP, status string, detail any) {
	detailBytes, _ := json.Marshal(detail)
	if len(detailBytes) == 0 || string(detailBytes) == "null" {
		detailBytes = []byte("{}")
	}
	_ = s.CreateAuditLog(ctx, &models.AuditLog{
		UserID:     userID,
		Username:   username,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		ClientIP:   clientIP,
		Status:     status,
		DetailJSON: string(detailBytes),
	})
}

// QueryAuditLogs 分页查询审计日志
func (s *Store) QueryAuditLogs(ctx context.Context, f AuditQueryFilter) ([]models.AuditLog, int, error) {
	if f.Page <= 0 {
		f.Page = 1
	}
	if f.PageSize <= 0 || f.PageSize > 200 {
		f.PageSize = 20
	}

	var where []string
	var args []any
	if a := strings.TrimSpace(f.Action); a != "" {
		where = append(where, "action = ?")
		args = append(args, a)
	}
	if st := strings.TrimSpace(f.Status); st != "" {
		where = append(where, "status = ?")
		args = append(args, st)
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		where = append(where, "(username LIKE ? OR target_id LIKE ? OR client_ip LIKE ? OR detail_json LIKE ?)")
		args = append(args, like, like, like, like)
	}

	whereClause := ""
	if len(where) > 0 {
		whereClause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	countSQL := "SELECT COUNT(1) FROM audit_logs" + whereClause
	if err := s.db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (f.Page - 1) * f.PageSize
	querySQL := `
SELECT id, user_id, username, action, target_type, target_id, client_ip, status, detail_json, created_at
FROM audit_logs` + whereClause + ` ORDER BY id DESC LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), f.PageSize, offset)

	rows, err := s.db.QueryContext(ctx, querySQL, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var list []models.AuditLog
	for rows.Next() {
		var l models.AuditLog
		if err := rows.Scan(
			&l.ID, &l.UserID, &l.Username, &l.Action, &l.TargetType, &l.TargetID,
			&l.ClientIP, &l.Status, &l.DetailJSON, &l.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		list = append(list, l)
	}
	return list, total, rows.Err()
}

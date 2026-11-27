package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"homelab-portal/internal/models"
)

// CreateDNSCredential 保存加密后的 DNS-01 凭证
func (s *Store) CreateDNSCredential(ctx context.Context, cred *models.DNSCredential) error {
	now := time.Now().UTC()
	maskedBytes, _ := json.Marshal(cred.ConfigMasked)
	res, err := s.db.ExecContext(ctx, `
INSERT INTO dns_credentials (name, provider, config_enc, config_masked_json, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)`,
		cred.Name, cred.Provider, cred.ConfigEnc, string(maskedBytes), now, now)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	cred.ID = id
	cred.CreatedAt = now
	cred.UpdatedAt = now
	return nil
}

// ListDNSCredentials 列出所有 DNS 凭证（仅含脱敏展示字段）
func (s *Store) ListDNSCredentials(ctx context.Context) ([]models.DNSCredential, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, name, provider, config_enc, config_masked_json, created_at, updated_at
FROM dns_credentials ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.DNSCredential
	for rows.Next() {
		var c models.DNSCredential
		var maskedJSON string
		if err := rows.Scan(&c.ID, &c.Name, &c.Provider, &c.ConfigEnc, &maskedJSON, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(maskedJSON), &c.ConfigMasked)
		if c.ConfigMasked == nil {
			c.ConfigMasked = map[string]string{}
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

// GetDNSCredential 查询单个 DNS 凭证
func (s *Store) GetDNSCredential(ctx context.Context, id int64) (*models.DNSCredential, error) {
	var c models.DNSCredential
	var maskedJSON string
	err := s.db.QueryRowContext(ctx, `
SELECT id, name, provider, config_enc, config_masked_json, created_at, updated_at
FROM dns_credentials WHERE id = ?`, id).Scan(
		&c.ID, &c.Name, &c.Provider, &c.ConfigEnc, &maskedJSON, &c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(maskedJSON), &c.ConfigMasked)
	if c.ConfigMasked == nil {
		c.ConfigMasked = map[string]string{}
	}
	return &c, nil
}

// DeleteDNSCredential 删除 DNS 凭证
func (s *Store) DeleteDNSCredential(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM dns_credentials WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// CreateCertificate 新增证书记录
func (s *Store) CreateCertificate(ctx context.Context, cert *models.Certificate) error {
	now := time.Now().UTC()
	if len(cert.Domains) > 0 && cert.DomainsJSON == "" {
		b, _ := json.Marshal(cert.Domains)
		cert.DomainsJSON = string(b)
	}
	if cert.DomainsJSON == "" {
		cert.DomainsJSON = "[]"
	}
	res, err := s.db.ExecContext(ctx, `
INSERT INTO certificates (name, domains_json, dns_credential_id, ca_provider, cert_path, key_path, issuer, expires_at, auto_renew, status, last_error, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cert.Name, cert.DomainsJSON, cert.DNSCredentialID, cert.CAProvider, cert.CertPath, cert.KeyPath,
		cert.Issuer, cert.ExpiresAt, boolToInt(cert.AutoRenew), cert.Status, cert.LastError, now, now)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	cert.ID = id
	cert.CreatedAt = now
	cert.UpdatedAt = now
	return nil
}

// UpdateCertificate 更新证书路径、到期时间与状态
func (s *Store) UpdateCertificate(ctx context.Context, cert *models.Certificate) error {
	now := time.Now().UTC()
	if len(cert.Domains) > 0 {
		b, _ := json.Marshal(cert.Domains)
		cert.DomainsJSON = string(b)
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE certificates SET
	name = ?, domains_json = ?, dns_credential_id = ?, ca_provider = ?,
	cert_path = ?, key_path = ?, issuer = ?, expires_at = ?,
	auto_renew = ?, status = ?, last_error = ?, updated_at = ?
WHERE id = ?`,
		cert.Name, cert.DomainsJSON, cert.DNSCredentialID, cert.CAProvider,
		cert.CertPath, cert.KeyPath, cert.Issuer, cert.ExpiresAt,
		boolToInt(cert.AutoRenew), cert.Status, cert.LastError, now, cert.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	cert.UpdatedAt = now
	return nil
}

// GetCertificate 查询单个证书
func (s *Store) GetCertificate(ctx context.Context, id int64) (*models.Certificate, error) {
	return s.scanCertificate(s.db.QueryRowContext(ctx, `
SELECT id, name, domains_json, dns_credential_id, ca_provider, cert_path, key_path, issuer, expires_at, auto_renew, status, last_error, created_at, updated_at
FROM certificates WHERE id = ?`, id))
}

func (s *Store) scanCertificate(row *sql.Row) (*models.Certificate, error) {
	var c models.Certificate
	var autoRenew int
	var expires sql.NullTime
	err := row.Scan(
		&c.ID, &c.Name, &c.DomainsJSON, &c.DNSCredentialID, &c.CAProvider,
		&c.CertPath, &c.KeyPath, &c.Issuer, &expires, &autoRenew, &c.Status, &c.LastError,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.AutoRenew = autoRenew != 0
	if expires.Valid {
		t := expires.Time
		c.ExpiresAt = &t
	}
	_ = json.Unmarshal([]byte(c.DomainsJSON), &c.Domains)
	return &c, nil
}

// ListCertificates 列出所有证书
func (s *Store) ListCertificates(ctx context.Context) ([]models.Certificate, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, name, domains_json, dns_credential_id, ca_provider, cert_path, key_path, issuer, expires_at, auto_renew, status, last_error, created_at, updated_at
FROM certificates ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Certificate
	for rows.Next() {
		var c models.Certificate
		var autoRenew int
		var expires sql.NullTime
		if err := rows.Scan(
			&c.ID, &c.Name, &c.DomainsJSON, &c.DNSCredentialID, &c.CAProvider,
			&c.CertPath, &c.KeyPath, &c.Issuer, &expires, &autoRenew, &c.Status, &c.LastError,
			&c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, err
		}
		c.AutoRenew = autoRenew != 0
		if expires.Valid {
			t := expires.Time
			c.ExpiresAt = &t
		}
		_ = json.Unmarshal([]byte(c.DomainsJSON), &c.Domains)
		list = append(list, c)
	}
	return list, rows.Err()
}

// DeleteCertificate 删除证书记录
func (s *Store) DeleteCertificate(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM certificates WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// FindMatchingCertificate 查找匹配给定域名的有效证书（优先泛域名证书，其次精确匹配）
func (s *Store) FindMatchingCertificate(ctx context.Context, domain string) (*models.Certificate, error) {
	certs, err := s.ListCertificates(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var exactMatch *models.Certificate
	var wildcardMatch *models.Certificate

	for i := range certs {
		c := &certs[i]
		if c.Status != "issued" || c.CertPath == "" || c.KeyPath == "" {
			continue
		}
		if c.ExpiresAt != nil && c.ExpiresAt.Before(now) {
			continue
		}
		for _, pattern := range c.Domains {
			p := strings.ToLower(strings.TrimSpace(pattern))
			d := strings.ToLower(strings.TrimSpace(domain))
			if strings.HasPrefix(p, "*.") && matchSingleWildcard(d, p) {
				if wildcardMatch == nil {
					wildcardMatch = c
				}
			} else if p == d {
				if exactMatch == nil {
					exactMatch = c
				}
			}
		}
	}
	if wildcardMatch != nil {
		return wildcardMatch, nil
	}
	if exactMatch != nil {
		return exactMatch, nil
	}
	return nil, ErrNotFound
}

func matchSingleWildcard(domain, pattern string) bool {
	base := strings.TrimPrefix(pattern, "*.")
	if domain == base || !strings.HasSuffix(domain, "."+base) {
		return false
	}
	prefix := strings.TrimSuffix(domain, "."+base)
	return prefix != "" && !strings.Contains(prefix, ".")
}

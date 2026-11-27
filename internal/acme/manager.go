package acme

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-acme/lego/v4/certcrypto"
	"github.com/go-acme/lego/v4/certificate"
	"github.com/go-acme/lego/v4/challenge/dns01"
	"github.com/go-acme/lego/v4/lego"
	"github.com/go-acme/lego/v4/providers/dns"
	"github.com/go-acme/lego/v4/registration"

	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/models"
	"homelab-portal/internal/store"
)

const (
	CALetsEncrypt        = "letsencrypt"
	CALetsEncryptStaging = "letsencrypt_staging"
	CAZeroSSL            = "zerossl"
)

// acmeUser 实现 go-acme/lego registration.User 接口
type acmeUser struct {
	Email        string                 `json:"email"`
	Registration *registration.Resource `json:"registration"`
	key          crypto.PrivateKey
}

func (u *acmeUser) GetEmail() string                        { return u.Email }
func (u *acmeUser) GetRegistration() *registration.Resource { return u.Registration }
func (u *acmeUser) GetPrivateKey() crypto.PrivateKey        { return u.key }

// IssueRequest 描述一次证书签发请求
type IssueRequest struct {
	Name            string
	Domains         []string
	DNSCredentialID int64
	Email           string
	CAProvider      string
	AutoRenew       bool
}

// IssuerFunc 抽象底层 ACME 签发调用，便于在单元测试中替换真实网络请求
type IssuerFunc func(ctx context.Context, email, caURL, providerName string, env map[string]string, domains []string) (certPEM, keyPEM []byte, err error)

// Manager 负责基于 lego 的 DNS-01 证书申请、存储、匹配与自动续期
type Manager struct {
	mu       sync.Mutex
	store    *store.Store
	cipher   *appcrypto.Cipher
	certsDir string
	acmeDir  string
	issuer   IssuerFunc
}

// NewManager 创建 ACME 证书管理器
func NewManager(st *store.Store, cipher *appcrypto.Cipher, certsDir, acmeDir string) *Manager {
	m := &Manager{
		store:    st,
		cipher:   cipher,
		certsDir: certsDir,
		acmeDir:  acmeDir,
	}
	m.issuer = m.obtainViaLego
	return m
}

// SetIssuer 替换底层证书签发实现（主要用于单元测试，传 nil 时恢复默认 lego 实现）
func (m *Manager) SetIssuer(fn IssuerFunc) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if fn == nil {
		m.issuer = m.obtainViaLego
		return
	}
	m.issuer = fn
}

// ObtainCertificate 申请或重新签发证书，落盘并写入数据库
func (m *Manager) ObtainCertificate(ctx context.Context, req IssueRequest) (*models.Certificate, error) {
	domains := normalizeDomains(req.Domains)
	if len(domains) == 0 {
		return nil, errors.New("至少需要填写一个域名")
	}
	if req.DNSCredentialID <= 0 {
		return nil, errors.New("请选择有效的 DNS-01 凭证")
	}
	email := strings.TrimSpace(req.Email)
	if email == "" {
		return nil, errors.New("请配置 ACME 联系邮箱")
	}

	cred, err := m.store.GetDNSCredential(ctx, req.DNSCredentialID)
	if err != nil {
		return nil, fmt.Errorf("获取 DNS 凭证失败: %w", err)
	}
	plainEnvJSON, err := m.cipher.Decrypt(cred.ConfigEnc)
	if err != nil {
		return nil, fmt.Errorf("解密 DNS 凭证失败: %w", err)
	}
	var envMap map[string]string
	if err := json.Unmarshal([]byte(plainEnvJSON), &envMap); err != nil {
		return nil, fmt.Errorf("解析 DNS 凭证格式失败: %w", err)
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = domains[0]
	}
	caProvider := req.CAProvider
	if caProvider == "" {
		caProvider = CALetsEncrypt
	}

	certRecord := &models.Certificate{
		Name:            name,
		Domains:         domains,
		DNSCredentialID: req.DNSCredentialID,
		CAProvider:      caProvider,
		AutoRenew:       req.AutoRenew,
		Status:          "pending",
	}
	if err := m.store.CreateCertificate(ctx, certRecord); err != nil {
		return nil, err
	}

	if err := m.issueAndSave(ctx, certRecord, email, cred.Provider, envMap); err != nil {
		certRecord.Status = "error"
		certRecord.LastError = err.Error()
		_ = m.store.UpdateCertificate(ctx, certRecord)
		return certRecord, err
	}
	return certRecord, nil
}

// RenewCertificate 手动或自动续期已有证书
func (m *Manager) RenewCertificate(ctx context.Context, certID int64, email string) (*models.Certificate, error) {
	certRecord, err := m.store.GetCertificate(ctx, certID)
	if err != nil {
		return nil, err
	}
	var settings *models.SystemSettings
	if s, sErr := m.store.GetSettings(ctx); sErr == nil {
		settings = s
	}
	if email == "" && settings != nil {
		email = settings.ACMEEmail
	}
	if strings.TrimSpace(email) == "" {
		return nil, errors.New("未配置 ACME 联系邮箱，无法续期")
	}

	cred, err := m.resolveDNSCredentialForRenew(ctx, certRecord, settings)
	if err != nil {
		return nil, err
	}
	plainEnvJSON, err := m.cipher.Decrypt(cred.ConfigEnc)
	if err != nil {
		return nil, fmt.Errorf("解密 DNS 凭证失败: %w", err)
	}
	var envMap map[string]string
	if err := json.Unmarshal([]byte(plainEnvJSON), &envMap); err != nil {
		return nil, err
	}

	if err := m.issueAndSave(ctx, certRecord, email, cred.Provider, envMap); err != nil {
		certRecord.Status = "error"
		certRecord.LastError = err.Error()
		_ = m.store.UpdateCertificate(ctx, certRecord)
		return certRecord, err
	}
	return certRecord, nil
}

func (m *Manager) resolveDNSCredentialForRenew(ctx context.Context, certRecord *models.Certificate, settings *models.SystemSettings) (*models.DNSCredential, error) {
	if certRecord.DNSCredentialID > 0 {
		cred, err := m.store.GetDNSCredential(ctx, certRecord.DNSCredentialID)
		if err == nil {
			return cred, nil
		}
		if !errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("获取 DNS 凭证失败: %w", err)
		}
	}

	if settings != nil && settings.DefaultDNSCredentialID > 0 {
		if cred, err := m.store.GetDNSCredential(ctx, settings.DefaultDNSCredentialID); err == nil {
			certRecord.DNSCredentialID = cred.ID
			return cred, nil
		}
	}

	creds, err := m.store.ListDNSCredentials(ctx)
	if err != nil {
		return nil, fmt.Errorf("获取 DNS 凭证失败: %w", err)
	}
	if len(creds) == 0 {
		return nil, errors.New("获取 DNS 凭证失败：该证书绑定的 DNS 凭证已被删除，且当前无可用凭证，请先在「SSL 证书」页面添加 DNS 凭证")
	}
	cred := creds[0]
	certRecord.DNSCredentialID = cred.ID
	return &cred, nil
}

func (m *Manager) issueAndSave(ctx context.Context, certRecord *models.Certificate, email, providerName string, envMap map[string]string) error {
	caURL := resolveCAURL(certRecord.CAProvider)
	certPEM, keyPEM, err := m.issuer(ctx, email, caURL, providerName, envMap, certRecord.Domains)
	if err != nil {
		return err
	}

	certDir := filepath.Join(m.certsDir, fmt.Sprintf("cert_%d", certRecord.ID))
	if err := os.MkdirAll(certDir, 0o750); err != nil {
		return fmt.Errorf("创建证书目录失败: %w", err)
	}
	certPath := filepath.Join(certDir, "fullchain.pem")
	keyPath := filepath.Join(certDir, "privkey.pem")
	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return fmt.Errorf("写入证书文件失败: %w", err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return fmt.Errorf("写入私钥文件失败: %w", err)
	}

	issuerName, expiresAt, err := ParseCertMetadata(certPEM)
	if err != nil {
		return err
	}

	certRecord.CertPath = certPath
	certRecord.KeyPath = keyPath
	certRecord.Issuer = issuerName
	certRecord.ExpiresAt = &expiresAt
	certRecord.Status = "issued"
	certRecord.LastError = ""
	return m.store.UpdateCertificate(ctx, certRecord)
}

// RenewExpiringCertificates 巡检剩余有效期不足 withinDays 天的证书并自动续期
func (m *Manager) RenewExpiringCertificates(ctx context.Context, withinDays int) (renewed int, errs []error) {
	certs, err := m.store.ListCertificates(ctx)
	if err != nil {
		return 0, []error{err}
	}
	settings, _ := m.store.GetSettings(ctx)
	email := ""
	if settings != nil {
		email = settings.ACMEEmail
	}

	threshold := time.Now().UTC().Add(time.Duration(withinDays) * 24 * time.Hour)
	for _, c := range certs {
		if !c.AutoRenew || c.Status != "issued" || c.ExpiresAt == nil {
			continue
		}
		if c.ExpiresAt.After(threshold) {
			continue
		}
		if _, err := m.RenewCertificate(ctx, c.ID, email); err != nil {
			errs = append(errs, fmt.Errorf("证书 #%d (%s) 续期失败: %w", c.ID, c.Name, err))
			continue
		}
		renewed++
	}
	return renewed, errs
}

// obtainViaLego 串行执行环境变量注入、lego DNS-01 挑战与环境变量精确恢复
func (m *Manager) obtainViaLego(ctx context.Context, email, caURL, providerName string, env map[string]string, domains []string) ([]byte, []byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	restoreEnv := applyScopedEnv(env)
	defer restoreEnv()

	user, err := m.loadOrCreateAccount(email, caURL)
	if err != nil {
		return nil, nil, err
	}

	cfg := lego.NewConfig(user)
	cfg.CADirURL = caURL
	cfg.Certificate.KeyType = certcrypto.EC256
	// 显式使用经典椭圆曲线，规避 Go 1.23 X25519Kyber768Draft00 大 ClientHello 在家宽/MTU 受限链路下的 TLS 握手超时
	cfg.HTTPClient = newClassicTLSHTTPClient(45 * time.Second)

	client, err := lego.NewClient(cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("初始化 ACME 客户端失败: %w", err)
	}

	dnsProvider, err := dns.NewDNSChallengeProviderByName(providerName)
	if err != nil {
		return nil, nil, fmt.Errorf("初始化 DNS 服务商 (%s) 失败: %w", providerName, err)
	}
	preCheckOpt := dns01.WrapPreCheck(buildSmartDNSPreCheck(
		ctx,
		newClassicTLSHTTPClient(5*time.Second),
		defaultDoHEndpoints,
		defaultPropagationFallbackWait,
	))
	if err := client.Challenge.SetDNS01Provider(dnsProvider, preCheckOpt); err != nil {
		return nil, nil, fmt.Errorf("配置 DNS-01 挑战失败: %w", err)
	}

	if user.Registration == nil {
		reg, err := client.Registration.Register(registration.RegisterOptions{TermsOfServiceAgreed: true})
		if err != nil {
			return nil, nil, fmt.Errorf("注册 ACME 账号失败: %w", err)
		}
		user.Registration = reg
		_ = m.saveAccount(email, caURL, user)
	}

	res, err := client.Certificate.Obtain(certificate.ObtainRequest{
		Domains: domains,
		Bundle:  true,
	})
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "9109") || strings.Contains(msg, "Cannot use the access token from location") {
			return nil, nil, fmt.Errorf("ACME 签发证书失败: %w（提示：Cloudflare API Token 开启了客户端 IP 过滤白名单，当前服务器出口 IP 不在白名单内，请在 Cloudflare Dashboard 清空该 Token 的 Client IP Address Filtering 后重试）", err)
		}
		if strings.Contains(strings.ToUpper(msg), "SERVFAIL") || strings.Contains(msg, "DNSSEC") {
			return nil, nil, fmt.Errorf("ACME 签发证书失败: %w（提示：若持续出现 SERVFAIL，请检查局域网 53 端口 DNS 劫持或域名注册商处的 DNSSEC DS 记录配置）", err)
		}
		return nil, nil, fmt.Errorf("ACME 签发证书失败: %w", err)
	}
	return res.Certificate, res.PrivateKey, nil
}

var defaultDoHEndpoints = []string{
	"https://cloudflare-dns.com/dns-query",
	"https://dns.alidns.com/resolve",
}

const defaultPropagationFallbackWait = 15 * time.Second

func newClassicTLSHTTPClient(timeout time.Duration) *http.Client {
	handshakeTimeout := 20 * time.Second
	if timeout > 0 && timeout < handshakeTimeout {
		handshakeTimeout = timeout
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			TLSHandshakeTimeout: handshakeTimeout,
			TLSClientConfig: &tls.Config{
				CurvePreferences: []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP384},
			},
		},
	}
}

func buildSmartDNSPreCheck(ctx context.Context, client *http.Client, endpoints []string, fallbackWait time.Duration) dns01.WrapPreCheckFunc {
	var mu sync.Mutex
	firstSeen := make(map[string]time.Time)
	nativeBroken := make(map[string]bool)

	return func(domain, fqdn, value string, check dns01.PreCheckFunc) (bool, error) {
		key := fqdn + "|" + value

		mu.Lock()
		if _, ok := firstSeen[key]; !ok {
			firstSeen[key] = time.Now()
		}
		seenAt := firstSeen[key]
		isBroken := nativeBroken[key]
		mu.Unlock()

		var lastErr error
		if !isBroken {
			ok, err := check(fqdn, value)
			if err == nil && ok {
				return true, nil
			}
			lastErr = err
			if isLocalDNSInterferenceError(err) {
				isBroken = true
				mu.Lock()
				nativeBroken[key] = true
				mu.Unlock()
			}
		}

		if checkTXTViaDoH(ctx, client, endpoints, fqdn, value) {
			return true, nil
		}

		if isBroken {
			if time.Since(seenAt) >= fallbackWait {
				return true, nil
			}
			return false, fmt.Errorf("本地 53 端口 DNS 预检受限，等待公网 DoH 确认或直连 CA 校验 (%s)", fqdn)
		}

		return false, lastErr
	}
}

func isLocalDNSInterferenceError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, marker := range []string{
		"servfail",
		"refused",
		"i/o timeout",
		"connection refused",
		"no route to host",
		"initial recursive nameserver",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

func checkTXTViaDoH(ctx context.Context, client *http.Client, endpoints []string, fqdn, expectedValue string) bool {
	if client == nil {
		return false
	}
	name := strings.TrimSuffix(strings.TrimSpace(fqdn), ".")
	if name == "" {
		return false
	}
	for _, endpoint := range endpoints {
		if ctx.Err() != nil {
			return false
		}
		u, err := url.Parse(endpoint)
		if err != nil {
			continue
		}
		q := u.Query()
		q.Set("name", name)
		q.Set("type", "16")
		u.RawQuery = q.Encode()

		reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u.String(), nil)
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("Accept", "application/dns-json")

		resp, err := client.Do(req)
		if err != nil {
			cancel()
			continue
		}
		var payload struct {
			Status int `json:"Status"`
			Answer []struct {
				Type int    `json:"type"`
				Data string `json:"data"`
			} `json:"Answer"`
		}
		decErr := json.NewDecoder(resp.Body).Decode(&payload)
		_ = resp.Body.Close()
		cancel()
		if decErr != nil || resp.StatusCode >= 400 || payload.Status != 0 {
			continue
		}
		for _, ans := range payload.Answer {
			if ans.Type == 16 && parseDoHTXTData(ans.Data) == expectedValue {
				return true
			}
		}
	}
	return false
}

func parseDoHTXTData(raw string) string {
	s := strings.TrimSpace(raw)
	if !strings.Contains(s, `"`) {
		return s
	}
	var out strings.Builder
	inQuotes := false
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if escaped {
			out.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' && inQuotes {
			escaped = true
			continue
		}
		if ch == '"' {
			inQuotes = !inQuotes
			continue
		}
		if inQuotes {
			out.WriteByte(ch)
		}
	}
	return out.String()
}

// DNSTestResult DNS-01 凭证测试验证结果
type DNSTestResult struct {
	OK      bool     `json:"ok"`
	Message string   `json:"message"`
	Domains []string `json:"domains,omitempty"`
}

// TestDNSCredential 验证 DNS-01 凭证是否完整有效（针对 Cloudflare 会真实探测 API Token 与 Zone 权限）
func (m *Manager) TestDNSCredential(ctx context.Context, providerName string, env map[string]string) (*DNSTestResult, error) {
	providerName = strings.ToLower(strings.TrimSpace(providerName))
	if providerName == "" {
		return nil, errors.New("DNS 服务商不能为空")
	}
	for _, p := range SupportedDNSProviders() {
		if p.Code == providerName {
			for _, f := range p.Fields {
				if f.Required && strings.TrimSpace(env[f.EnvKey]) == "" {
					return nil, fmt.Errorf("请先填写必填字段：%s (%s)", f.Label, f.EnvKey)
				}
			}
		}
	}

	if providerName == "cloudflare" {
		return m.verifyCloudflare(ctx, env, "https://api.cloudflare.com/client/v4")
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	restoreEnv := applyScopedEnv(env)
	defer restoreEnv()

	if _, err := dns.NewDNSChallengeProviderByName(providerName); err != nil {
		return nil, fmt.Errorf("DNS 凭证初始化校验失败: %w", err)
	}
	return &DNSTestResult{
		OK:      true,
		Message: fmt.Sprintf("凭证格式校验通过，已成功初始化 %s 驱动（可在申请证书时执行真实 DNS-01 挑战）", providerName),
	}, nil
}

func (m *Manager) verifyCloudflare(ctx context.Context, env map[string]string, apiBase string) (*DNSTestResult, error) {
	dnsToken := strings.TrimSpace(env["CF_DNS_API_TOKEN"])
	if dnsToken == "" {
		return nil, errors.New("请填写 CF_DNS_API_TOKEN")
	}
	zoneToken := strings.TrimSpace(env["CF_ZONE_API_TOKEN"])
	if zoneToken == "" {
		zoneToken = dnsToken
	}

	client := newClassicTLSHTTPClient(12 * time.Second)

	if err := cfGet(ctx, client, apiBase+"/user/tokens/verify", dnsToken, nil); err != nil {
		return nil, err
	}

	var zonesResp struct {
		Success bool `json:"success"`
		Result  []struct {
			Name string `json:"name"`
		} `json:"result"`
		Errors []struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := cfGet(ctx, client, apiBase+"/zones?per_page=10", zoneToken, &zonesResp); err != nil {
		return nil, err
	}

	domains := make([]string, 0, len(zonesResp.Result))
	for _, z := range zonesResp.Result {
		if z.Name != "" {
			domains = append(domains, z.Name)
		}
	}
	if len(domains) == 0 {
		return &DNSTestResult{
			OK:      true,
			Message: "Cloudflare Token 有效，但未查询到可访问的域名 Zone，请确认 Token 授权包含 Zone:Read 与 Zone:DNS:Edit",
		}, nil
	}
	return &DNSTestResult{
		OK:      true,
		Message: fmt.Sprintf("验证成功！已检测到可用域名：%s", strings.Join(domains, ", ")),
		Domains: domains,
	}, nil
}

func cfGet(ctx context.Context, client *http.Client, targetURL, token string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("连接 Cloudflare API 失败: %w", err)
	}
	defer resp.Body.Close()

	var baseResp struct {
		Success bool `json:"success"`
		Errors  []struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	raw := make([]byte, 0, 4096)
	buf := make([]byte, 4096)
	for len(raw) < 512*1024 {
		n, rErr := resp.Body.Read(buf)
		if n > 0 {
			raw = append(raw, buf[:n]...)
		}
		if rErr != nil {
			break
		}
	}
	_ = json.Unmarshal(raw, &baseResp)

	if resp.StatusCode >= 400 || !baseResp.Success {
		for _, e := range baseResp.Errors {
			if e.Code == 9109 || strings.Contains(e.Message, "Cannot use the access token from location") {
				return fmt.Errorf("Cloudflare 拒绝该 IP 使用此 Token (错误码 9109: %s)——请在 Cloudflare 后台编辑该 Token，清空「Client IP Address Filtering」IP 白名单限制后重试", e.Message)
			}
		}
		if len(baseResp.Errors) > 0 {
			return fmt.Errorf("Cloudflare API 返回错误 (%d): %s", baseResp.Errors[0].Code, baseResp.Errors[0].Message)
		}
		return fmt.Errorf("Cloudflare API 返回 HTTP %d", resp.StatusCode)
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func (m *Manager) accountPaths(email, caURL string) (keyPath, regPath string) {
	sum := sha256.Sum256([]byte(strings.ToLower(email) + "|" + caURL))
	tag := hex.EncodeToString(sum[:8])
	return filepath.Join(m.acmeDir, "account_"+tag+".key"),
		filepath.Join(m.acmeDir, "account_"+tag+".json")
}

func (m *Manager) loadOrCreateAccount(email, caURL string) (*acmeUser, error) {
	if err := os.MkdirAll(m.acmeDir, 0o750); err != nil {
		return nil, err
	}
	keyPath, regPath := m.accountPaths(email, caURL)
	user := &acmeUser{Email: email}

	if keyPEM, err := os.ReadFile(keyPath); err == nil {
		block, _ := pem.Decode(keyPEM)
		if block != nil {
			if k, parseErr := x509.ParseECPrivateKey(block.Bytes); parseErr == nil {
				user.key = k
			}
		}
	}
	if user.key == nil {
		priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, fmt.Errorf("生成 ACME 账号私钥失败: %w", err)
		}
		der, err := x509.MarshalECPrivateKey(priv)
		if err != nil {
			return nil, err
		}
		pemBytes := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})
		if err := os.WriteFile(keyPath, pemBytes, 0o600); err != nil {
			return nil, err
		}
		user.key = priv
	}

	if regBytes, err := os.ReadFile(regPath); err == nil {
		var saved acmeUser
		if json.Unmarshal(regBytes, &saved) == nil && saved.Registration != nil {
			user.Registration = saved.Registration
		}
	}
	return user, nil
}

func (m *Manager) saveAccount(email, caURL string, user *acmeUser) error {
	_, regPath := m.accountPaths(email, caURL)
	b, err := json.MarshalIndent(user, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(regPath, b, 0o600)
}

func applyScopedEnv(env map[string]string) func() {
	type prevVal struct {
		val     string
		existed bool
	}
	backup := make(map[string]prevVal, len(env))
	for k, v := range env {
		old, ok := os.LookupEnv(k)
		backup[k] = prevVal{val: old, existed: ok}
		_ = os.Setenv(k, v)
	}
	return func() {
		for k, p := range backup {
			if p.existed {
				_ = os.Setenv(k, p.val)
			} else {
				_ = os.Unsetenv(k)
			}
		}
	}
}

func resolveCAURL(ca string) string {
	switch strings.ToLower(strings.TrimSpace(ca)) {
	case CALetsEncryptStaging:
		return lego.LEDirectoryStaging
	case CAZeroSSL:
		return "https://acme.zerossl.com/v2/DV90"
	default:
		return lego.LEDirectoryProduction
	}
}

// ParseCertMetadata 解析 PEM 证书链首张证书的签发者与过期时间
func ParseCertMetadata(certPEM []byte) (issuer string, expiresAt time.Time, err error) {
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return "", time.Time{}, errors.New("无法解析 PEM 证书内容")
	}
	parsed, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("解析 X509 证书失败: %w", err)
	}
	issuer = parsed.Issuer.CommonName
	if issuer == "" && len(parsed.Issuer.Organization) > 0 {
		issuer = parsed.Issuer.Organization[0]
	}
	return issuer, parsed.NotAfter.UTC(), nil
}

// MatchWildcardDomain 判断目标域名是否被证书域名列表匹配（支持精确与单级泛域名）
func MatchWildcardDomain(domain string, certDomains []string) bool {
	d := strings.ToLower(strings.TrimSpace(domain))
	if d == "" {
		return false
	}
	for _, raw := range certDomains {
		p := strings.ToLower(strings.TrimSpace(raw))
		if p == d {
			return true
		}
		if strings.HasPrefix(p, "*.") {
			base := strings.TrimPrefix(p, "*.")
			if d != base && strings.HasSuffix(d, "."+base) {
				prefix := strings.TrimSuffix(d, "."+base)
				if prefix != "" && !strings.Contains(prefix, ".") {
					return true
				}
			}
		}
	}
	return false
}

func normalizeDomains(domains []string) []string {
	seen := make(map[string]struct{}, len(domains))
	out := make([]string, 0, len(domains))
	for _, raw := range domains {
		d := strings.ToLower(strings.TrimSpace(raw))
		if d == "" {
			continue
		}
		if _, ok := seen[d]; ok {
			continue
		}
		seen[d] = struct{}{}
		out = append(out, d)
	}
	return out
}

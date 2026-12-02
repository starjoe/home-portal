package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"mime"
	"net"
	stdmail "net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// SMTPConfig 描述 SMTP 发信服务器连接参数
type SMTPConfig struct {
	Host          string
	Port          int
	Encryption    string // ssl | starttls | none
	Username      string
	Password      string
	FromEmail     string
	FromName      string
	SkipTLSVerify bool
}

// Message 描述一封待发送的电子邮件
type Message struct {
	To       string
	Subject  string
	TextBody string
	HTMLBody string
}

// Sender 抽象邮件发送能力，便于生产环境使用 SMTP 并在测试中注入 Mock
type Sender interface {
	Send(ctx context.Context, cfg SMTPConfig, msg Message) error
}

// SMTPSender 基于 Go 标准库 net/smtp 实现的零依赖邮件发送器
type SMTPSender struct {
	Timeout time.Duration
}

// NewSMTPSender 创建默认 15 秒超时的 SMTP 发送器
func NewSMTPSender() *SMTPSender {
	return &SMTPSender{Timeout: 15 * time.Second}
}

// NormalizeAndValidateEmail 规范化邮箱地址并校验基本格式与防头注入
func NormalizeAndValidateEmail(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("邮箱地址不能为空")
	}
	if strings.ContainsAny(trimmed, "\r\n") {
		return "", errors.New("邮箱地址包含非法控制字符")
	}
	if len(trimmed) > 254 {
		return "", errors.New("邮箱地址过长")
	}
	addr, err := stdmail.ParseAddress(trimmed)
	if err != nil || addr == nil || addr.Address == "" || addr.Name != "" {
		return "", errors.New("邮箱格式不正确")
	}
	norm := strings.ToLower(strings.TrimSpace(addr.Address))
	atIdx := strings.LastIndex(norm, "@")
	if atIdx <= 0 || atIdx >= len(norm)-1 {
		return "", errors.New("邮箱格式不正确")
	}
	localPart := norm[:atIdx]
	domainPart := norm[atIdx+1:]
	if len(localPart) > 64 || !strings.Contains(domainPart, ".") || strings.HasPrefix(domainPart, ".") || strings.HasSuffix(domainPart, ".") {
		return "", errors.New("邮箱域名格式不正确")
	}
	return norm, nil
}

func sanitizeHeaderValue(v string) string {
	return strings.NewReplacer("\r", "", "\n", "").Replace(strings.TrimSpace(v))
}

func normalizeEncryption(enc string) string {
	switch strings.ToLower(strings.TrimSpace(enc)) {
	case "ssl", "smtps":
		return "ssl"
	case "none", "plain":
		return "none"
	default:
		return "starttls"
	}
}

// Send 通过 SMTP 发送邮件
func (s *SMTPSender) Send(ctx context.Context, cfg SMTPConfig, msg Message) error {
	host := sanitizeHeaderValue(cfg.Host)
	if host == "" {
		return errors.New("SMTP 服务器地址不能为空")
	}
	encMode := normalizeEncryption(cfg.Encryption)
	port := cfg.Port
	if port <= 0 || port > 65535 {
		switch encMode {
		case "ssl":
			port = 465
		case "none":
			port = 25
		default:
			port = 587
		}
	}

	toAddr, err := NormalizeAndValidateEmail(msg.To)
	if err != nil {
		return fmt.Errorf("收件人邮箱无效: %w", err)
	}
	fromRaw := strings.TrimSpace(cfg.FromEmail)
	if fromRaw == "" {
		fromRaw = strings.TrimSpace(cfg.Username)
	}
	fromAddr, err := NormalizeAndValidateEmail(fromRaw)
	if err != nil {
		return fmt.Errorf("发件人邮箱无效: %w", err)
	}
	fromName := sanitizeHeaderValue(cfg.FromName)
	subject := sanitizeHeaderValue(msg.Subject)
	if subject == "" {
		subject = "HomeLab Portal Notification"
	}

	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}

	tlsCfg := &tls.Config{
		ServerName:         host,
		InsecureSkipVerify: cfg.SkipTLSVerify,
		MinVersion:         tls.VersionTLS12,
		CurvePreferences:   []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP384},
	}

	addr := net.JoinHostPort(host, strconv.Itoa(port))
	dialer := &net.Dialer{Timeout: time.Until(deadline)}

	var conn net.Conn
	if encMode == "ssl" {
		tlsDialer := &tls.Dialer{NetDialer: dialer, Config: tlsCfg}
		conn, err = tlsDialer.DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("连接 SMTP 服务器失败: %w", err)
	}
	_ = conn.SetDeadline(deadline)

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("初始化 SMTP 会话失败: %w", err)
	}
	defer func() { _ = client.Close() }()

	if err := client.Hello("localhost"); err != nil {
		return fmt.Errorf("SMTP HELO/EHLO 失败: %w", err)
	}

	if encMode == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("SMTP 服务器不支持 STARTTLS，请检查端口或切换加密方式")
		}
		if err := client.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("SMTP STARTTLS 握手失败: %w", err)
		}
	}

	if strings.TrimSpace(cfg.Username) != "" {
		auth, authErr := selectSMTPAuth(client, cfg.Username, cfg.Password)
		if authErr != nil {
			return authErr
		}
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("SMTP 身份认证失败: %w", err)
		}
	}

	if err := client.Mail(fromAddr); err != nil {
		return fmt.Errorf("SMTP MAIL FROM 失败: %w", err)
	}
	if err := client.Rcpt(toAddr); err != nil {
		return fmt.Errorf("SMTP RCPT TO 失败: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP DATA 请求失败: %w", err)
	}
	rawEmail := buildMIMEMessage(fromAddr, fromName, toAddr, subject, msg.TextBody, msg.HTMLBody)
	if _, err := w.Write(rawEmail); err != nil {
		_ = w.Close()
		return fmt.Errorf("写入邮件正文失败: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("提交邮件失败: %w", err)
	}
	_ = client.Quit()
	return nil
}

func selectSMTPAuth(client *smtp.Client, username, password string) (smtp.Auth, error) {
	ok, mechanisms := client.Extension("AUTH")
	if !ok {
		return &plainAuth{username: username, password: password}, nil
	}
	upper := strings.ToUpper(mechanisms)
	fields := strings.Fields(upper)
	for _, m := range fields {
		if m == "PLAIN" {
			return &plainAuth{username: username, password: password}, nil
		}
	}
	for _, m := range fields {
		if m == "LOGIN" {
			return &loginAuth{username: username, password: password}, nil
		}
	}
	return &plainAuth{username: username, password: password}, nil
}

type plainAuth struct {
	username string
	password string
}

func (a *plainAuth) Start(_ *smtp.ServerInfo) (string, []byte, error) {
	resp := []byte("\x00" + a.username + "\x00" + a.password)
	return "PLAIN", resp, nil
}

func (a *plainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("unexpected SMTP PLAIN challenge")
	}
	return nil, nil
}

type loginAuth struct {
	username string
	password string
	step     int
}

func (a *loginAuth) Start(_ *smtp.ServerInfo) (string, []byte, error) {
	a.step = 0
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	prompt := strings.ToLower(strings.TrimSpace(string(fromServer)))
	switch {
	case strings.Contains(prompt, "user") || a.step == 0:
		a.step = 1
		return []byte(a.username), nil
	case strings.Contains(prompt, "pass") || a.step == 1:
		a.step = 2
		return []byte(a.password), nil
	default:
		return nil, fmt.Errorf("unexpected SMTP LOGIN prompt: %s", string(fromServer))
	}
}

func buildMIMEMessage(fromAddr, fromName, toAddr, subject, textBody, htmlBody string) []byte {
	var buf bytes.Buffer
	boundary := randomBoundary()
	msgID := randomMessageID(fromAddr)

	fromHeader := fmt.Sprintf("<%s>", fromAddr)
	if fromName != "" {
		fromHeader = fmt.Sprintf("%s <%s>", mime.QEncoding.Encode("UTF-8", fromName), fromAddr)
	}

	buf.WriteString("Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n")
	buf.WriteString("Message-ID: " + msgID + "\r\n")
	buf.WriteString("From: " + fromHeader + "\r\n")
	buf.WriteString("To: <" + toAddr + ">\r\n")
	buf.WriteString("Subject: " + mime.QEncoding.Encode("UTF-8", subject) + "\r\n")
	buf.WriteString("MIME-Version: 1.0\r\n")

	if strings.TrimSpace(htmlBody) == "" {
		buf.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
		buf.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		buf.WriteString(wrapBase64(textBody))
		return buf.Bytes()
	}

	buf.WriteString(fmt.Sprintf("Content-Type: multipart/alternative; boundary=\"%s\"\r\n\r\n", boundary))

	if strings.TrimSpace(textBody) != "" {
		buf.WriteString("--" + boundary + "\r\n")
		buf.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
		buf.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		buf.WriteString(wrapBase64(textBody))
		buf.WriteString("\r\n")
	}

	buf.WriteString("--" + boundary + "\r\n")
	buf.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	buf.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
	buf.WriteString(wrapBase64(htmlBody))
	buf.WriteString("\r\n--" + boundary + "--\r\n")
	return buf.Bytes()
}

func wrapBase64(content string) string {
	encoded := base64.StdEncoding.EncodeToString([]byte(content))
	var out strings.Builder
	for i := 0; i < len(encoded); i += 76 {
		end := i + 76
		if end > len(encoded) {
			end = len(encoded)
		}
		out.WriteString(encoded[i:end])
		out.WriteString("\r\n")
	}
	return out.String()
}

func randomBoundary() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "homelab-" + hex.EncodeToString(b)
}

func randomMessageID(fromAddr string) string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	domain := "localhost"
	if idx := strings.LastIndex(fromAddr, "@"); idx >= 0 && idx < len(fromAddr)-1 {
		domain = fromAddr[idx+1:]
	}
	return fmt.Sprintf("<%s.%d@%s>", hex.EncodeToString(b), time.Now().UnixNano(), domain)
}

// BuildVerificationEmail 生成注册或重置密码的验证码邮件内容
func BuildVerificationEmail(siteTitle, purpose, code string, expiresMinutes int) Message {
	title := strings.TrimSpace(siteTitle)
	if title == "" {
		title = "家庭网络门户"
	}
	if expiresMinutes <= 0 {
		expiresMinutes = 10
	}

	actionLabel := "账号注册邮箱验证"
	hint := "您正在注册新的门户账号，请使用下方验证码完成邮箱验证："
	if purpose == "reset_password" {
		actionLabel = "重置登录密码验证"
		hint = "您正在申请重置账号登录密码，请使用下方验证码完成身份确认："
	}

	subject := fmt.Sprintf("[%s] %s验证码：%s", title, actionLabel, code)
	textBody := fmt.Sprintf("%s\n\n%s\n\n验证码：%s\n有效期：%d 分钟\n\n如果这不是您本人操作，请忽略此邮件，切勿将验证码泄露给他人。\n",
		title, hint, code, expiresMinutes)

	escapedTitle := html.EscapeString(title)
	escapedAction := html.EscapeString(actionLabel)
	escapedHint := html.EscapeString(hint)
	escapedCode := html.EscapeString(code)

	htmlBody := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<body style="margin:0;padding:24px;background:#09090b;color:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI','PingFang SC',sans-serif;">
  <div style="max-width:480px;margin:0 auto;padding:28px;border-radius:16px;background:#111114;border:1px solid rgba(255,255,255,0.1);">
    <div style="font-size:13px;color:#38bdf8;font-weight:600;margin-bottom:6px;">%s</div>
    <h1 style="margin:0 0 12px;font-size:20px;color:#f4f4f5;">%s</h1>
    <p style="margin:0 0 20px;font-size:14px;line-height:1.6;color:#a1a1aa;">%s</p>
    <div style="padding:16px;border-radius:12px;background:#18181d;border:1px solid rgba(56,189,248,0.28);text-align:center;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:28px;font-weight:700;letter-spacing:8px;color:#38bdf8;">%s</div>
    <p style="margin:18px 0 0;font-size:12px;line-height:1.6;color:#71717a;">验证码有效期为 %d 分钟且仅可使用一次。如非本人操作，请直接忽略本邮件。</p>
  </div>
</body>
</html>`, escapedTitle, escapedAction, escapedHint, escapedCode, expiresMinutes)

	return Message{
		Subject:  subject,
		TextBody: textBody,
		HTMLBody: htmlBody,
	}
}

// BuildTestEmail 生成管理后台 SMTP 测试邮件内容
func BuildTestEmail(siteTitle string) Message {
	title := strings.TrimSpace(siteTitle)
	if title == "" {
		title = "家庭网络门户"
	}
	nowStr := time.Now().Format("2006-01-02 15:04:05")
	subject := fmt.Sprintf("[%s] SMTP 邮件发信测试", title)
	textBody := fmt.Sprintf("这是一封来自「%s」的测试邮件。\n发送时间：%s\n如果您收到此邮件，说明 SMTP 发信配置已正常工作。\n", title, nowStr)
	htmlBody := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<body style="margin:0;padding:24px;background:#09090b;color:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI','PingFang SC',sans-serif;">
  <div style="max-width:480px;margin:0 auto;padding:28px;border-radius:16px;background:#111114;border:1px solid rgba(255,255,255,0.1);">
    <div style="font-size:13px;color:#38bdf8;font-weight:600;margin-bottom:6px;">%s</div>
    <h1 style="margin:0 0 12px;font-size:19px;color:#f4f4f5;">SMTP 发信配置测试成功</h1>
    <p style="margin:0 0 14px;font-size:14px;line-height:1.6;color:#a1a1aa;">您已成功配置 SMTP 邮件服务，注册验证与找回密码验证码邮件现已可正常送达。</p>
    <div style="font-size:12px;color:#71717a;">测试时间：%s</div>
  </div>
</body>
</html>`, html.EscapeString(title), html.EscapeString(nowStr))

	return Message{
		Subject:  subject,
		TextBody: textBody,
		HTMLBody: htmlBody,
	}
}

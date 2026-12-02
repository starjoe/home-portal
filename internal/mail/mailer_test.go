package mail

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type capturedSMTPMsg struct {
	authMech string
	user     string
	pass     string
	from     string
	to       []string
	data     string
	usedTLS  bool
}

func generateSelfSignedCert(t *testing.T) tls.Certificate {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}
}

func startFakeSMTPServer(t *testing.T, authMechs string, enableStartTLS bool) (string, int, *[]capturedSMTPMsg) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	var cert tls.Certificate
	if enableStartTLS {
		cert = generateSelfSignedCert(t)
	}

	var mu sync.Mutex
	var captured []capturedSMTPMsg

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				rec := capturedSMTPMsg{}
				rw := bufio.NewReadWriter(bufio.NewReader(c), bufio.NewWriter(c))
				writeLine := func(s string) {
					_, _ = rw.WriteString(s + "\r\n")
					_ = rw.Flush()
				}
				writeLine("220 localhost ESMTP FakeSMTP")

				for {
					line, err := rw.ReadString('\n')
					if err != nil {
						return
					}
					line = strings.TrimRight(line, "\r\n")
					upper := strings.ToUpper(line)

					switch {
					case strings.HasPrefix(upper, "EHLO") || strings.HasPrefix(upper, "HELO"):
						writeLine("250-localhost")
						if enableStartTLS && !rec.usedTLS {
							writeLine("250-STARTTLS")
						}
						if authMechs != "" {
							writeLine("250 AUTH " + authMechs)
						} else {
							writeLine("250 OK")
						}
					case upper == "STARTTLS" && enableStartTLS:
						writeLine("220 Ready to start TLS")
						tlsConn := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{cert}})
						if err := tlsConn.Handshake(); err != nil {
							return
						}
						c = tlsConn
						rw = bufio.NewReadWriter(bufio.NewReader(c), bufio.NewWriter(c))
						rec.usedTLS = true
					case strings.HasPrefix(upper, "AUTH PLAIN"):
						rec.authMech = "PLAIN"
						parts := strings.SplitN(line, " ", 3)
						var payload []byte
						if len(parts) == 3 {
							payload, _ = base64.StdEncoding.DecodeString(strings.TrimSpace(parts[2]))
						}
						segs := strings.Split(string(payload), "\x00")
						if len(segs) >= 3 {
							rec.user = segs[1]
							rec.pass = segs[2]
						}
						writeLine("235 Authentication successful")
					case upper == "AUTH LOGIN":
						rec.authMech = "LOGIN"
						writeLine("334 VXNlcm5hbWU6")
						uLine, _ := rw.ReadString('\n')
						uBytes, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(uLine))
						rec.user = string(uBytes)
						writeLine("334 UGFzc3dvcmQ6")
						pLine, _ := rw.ReadString('\n')
						pBytes, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(pLine))
						rec.pass = string(pBytes)
						writeLine("235 Authentication successful")
					case strings.HasPrefix(upper, "MAIL FROM:"):
						rec.from = strings.TrimSpace(line[len("MAIL FROM:"):])
						writeLine("250 OK")
					case strings.HasPrefix(upper, "RCPT TO:"):
						rec.to = append(rec.to, strings.TrimSpace(line[len("RCPT TO:"):]))
						writeLine("250 OK")
					case upper == "DATA":
						writeLine("354 End data with <CR><LF>.<CR><LF>")
						var dataBuf strings.Builder
						for {
							dl, err := rw.ReadString('\n')
							if err != nil {
								return
							}
							if strings.TrimRight(dl, "\r\n") == "." {
								break
							}
							dataBuf.WriteString(dl)
						}
						rec.data = dataBuf.String()
						mu.Lock()
						captured = append(captured, rec)
						mu.Unlock()
						writeLine("250 Queued")
					case upper == "QUIT":
						writeLine("221 Bye")
						return
					default:
						writeLine("250 OK")
					}
				}
			}(conn)
		}
	}()

	host, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	return host, port, &captured
}

func TestNormalizeAndValidateEmail(t *testing.T) {
	if got, err := NormalizeAndValidateEmail("  Alice@Example.COM "); err != nil || got != "alice@example.com" {
		t.Fatalf("unexpected normalize result: got=%q err=%v", got, err)
	}
	for _, bad := range []string{"", "not-an-email", "user@localhost", "Alice <alice@example.com>", "a@b.com\r\nBcc:evil@x.com"} {
		if _, err := NormalizeAndValidateEmail(bad); err == nil {
			t.Fatalf("expected error for invalid email %q", bad)
		}
	}
}

func TestSMTPSenderPlainAndLoginAndStartTLS(t *testing.T) {
	sender := NewSMTPSender()

	// 1. 明文模式 + AUTH LOGIN
	host1, port1, cap1 := startFakeSMTPServer(t, "LOGIN", false)
	msg := BuildVerificationEmail("家庭网络门户", "register", "482910", 10)
	msg.To = "member@example.com"
	err := sender.Send(context.Background(), SMTPConfig{
		Host:       host1,
		Port:       port1,
		Encryption: "none",
		Username:   "mailer@example.com",
		Password:   "app-secret",
		FromEmail:  "mailer@example.com",
		FromName:   "HomeLab",
	}, msg)
	if err != nil {
		t.Fatalf("AUTH LOGIN send failed: %v", err)
	}
	if len(*cap1) != 1 || (*cap1)[0].authMech != "LOGIN" || (*cap1)[0].user != "mailer@example.com" || (*cap1)[0].pass != "app-secret" {
		t.Fatalf("unexpected captured LOGIN msg: %+v", *cap1)
	}
	if !strings.Contains((*cap1)[0].data, "Content-Type: multipart/alternative") {
		t.Fatalf("expected multipart/alternative MIME email, got:\n%s", (*cap1)[0].data)
	}

	// 2. STARTTLS 模式 + AUTH PLAIN + SkipTLSVerify
	host2, port2, cap2 := startFakeSMTPServer(t, "PLAIN LOGIN", true)
	testMsg := BuildTestEmail("家庭网络门户")
	testMsg.To = "admin@example.com"
	err = sender.Send(context.Background(), SMTPConfig{
		Host:          host2,
		Port:          port2,
		Encryption:    "starttls",
		Username:      "noreply@example.com",
		Password:      "secret2",
		FromEmail:     "noreply@example.com",
		SkipTLSVerify: true,
	}, testMsg)
	if err != nil {
		t.Fatalf("STARTTLS send failed: %v", err)
	}
	if len(*cap2) != 1 || !(*cap2)[0].usedTLS || (*cap2)[0].authMech != "PLAIN" {
		t.Fatalf("unexpected captured STARTTLS msg: %+v", *cap2)
	}
}

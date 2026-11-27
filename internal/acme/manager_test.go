package acme

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"homelab-portal/internal/config"
	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/models"
	"homelab-portal/internal/store"
)

func generateTestCertPEM(t *testing.T, dnsName string, notAfter time.Time) ([]byte, []byte) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(100),
		Subject:      pkix.Name{CommonName: dnsName},
		Issuer:       pkix.Name{CommonName: "Test ACME CA"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     notAfter,
		DNSNames:     []string{dnsName},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	keyDer, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDer})
}

func TestMatchWildcardDomain(t *testing.T) {
	patterns := []string{"*.home.example.com", "home.example.com"}
	if !MatchWildcardDomain("nas.home.example.com", patterns) {
		t.Fatalf("expected nas.home.example.com to match")
	}
	if !MatchWildcardDomain("home.example.com", patterns) {
		t.Fatalf("expected apex domain to match")
	}
	if MatchWildcardDomain("a.b.home.example.com", patterns) {
		t.Fatalf("did not expect multi-level subdomain to match single wildcard")
	}
}

func TestScopedEnvIsolation(t *testing.T) {
	const key = "HOMELAB_TEST_DNS_TOKEN"
	_ = os.Setenv(key, "original-val")
	defer os.Unsetenv(key)

	restore := applyScopedEnv(map[string]string{key: "temp-val", "HOMELAB_NEW_ENV": "123"})
	if os.Getenv(key) != "temp-val" || os.Getenv("HOMELAB_NEW_ENV") != "123" {
		t.Fatalf("expected temporary env values to be active")
	}
	restore()
	if os.Getenv(key) != "original-val" {
		t.Fatalf("expected original env value restored, got %q", os.Getenv(key))
	}
	if _, exists := os.LookupEnv("HOMELAB_NEW_ENV"); exists {
		t.Fatalf("expected newly added env var to be unset after restore")
	}
}

func TestObtainAndAutoRenewCertificate(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(":memory:", config.Load())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	key := make([]byte, 32)
	cipher, _ := appcrypto.NewCipher(key)
	encEnv, _ := cipher.Encrypt(`{"CF_DNS_API_TOKEN":"secret"}`)
	cred := &models.DNSCredential{
		Name:      "CF",
		Provider:  "cloudflare",
		ConfigEnc: encEnv,
	}
	if err := st.CreateDNSCredential(context.Background(), cred); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(st, cipher, filepath.Join(dir, "certs"), filepath.Join(dir, "acme"))

	// 先签发一张 10 天后过期的证书，然后触发 30 天内自动续期为 90 天
	expirySoon := time.Now().Add(10 * 24 * time.Hour)
	expiryLong := time.Now().Add(90 * 24 * time.Hour)
	callCount := 0
	mgr.issuer = func(ctx context.Context, email, caURL, providerName string, env map[string]string, domains []string) ([]byte, []byte, error) {
		callCount++
		if callCount == 1 {
			c, k := generateTestCertPEM(t, "*.home.example.com", expirySoon)
			return c, k, nil
		}
		c, k := generateTestCertPEM(t, "*.home.example.com", expiryLong)
		return c, k, nil
	}

	cert, err := mgr.ObtainCertificate(context.Background(), IssueRequest{
		Name:            "Home Wildcard",
		Domains:         []string{"*.home.example.com", "home.example.com"},
		DNSCredentialID: cred.ID,
		Email:           "admin@example.com",
		CAProvider:      CALetsEncrypt,
		AutoRenew:       true,
	})
	if err != nil || cert.Status != "issued" {
		t.Fatalf("ObtainCertificate failed: cert=%+v err=%v", cert, err)
	}

	_ = st.SaveSettings(context.Background(), &models.SystemSettings{
		ACMEEmail: "admin@example.com",
	})
	renewed, errs := mgr.RenewExpiringCertificates(context.Background(), 30)
	if len(errs) > 0 || renewed != 1 {
		t.Fatalf("expected 1 renewed cert without errors, got renewed=%d errs=%v", renewed, errs)
	}

	updated, _ := st.GetCertificate(context.Background(), cert.ID)
	if updated.ExpiresAt == nil || updated.ExpiresAt.Before(time.Now().Add(60*24*time.Hour)) {
		t.Fatalf("expected renewed cert expiry to be extended, got %+v", updated.ExpiresAt)
	}

	raw, _ := json.Marshal(updated.Domains)
	if len(raw) == 0 {
		t.Fatalf("expected non-empty domains")
	}
}

func TestCloudflareVerifyParsing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		auth := r.Header.Get("Authorization")
		if auth == "Bearer ip-blocked" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":9109,"message":"Cannot use the access token from location: 2a09:bac1::1"}]}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/user/tokens/verify") {
			_, _ = w.Write([]byte(`{"success":true,"result":{"status":"active"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"result":[{"name":"oxvip.vip"}]}`))
	}))
	defer srv.Close()

	mgr := &Manager{}
	res, err := mgr.verifyCloudflare(context.Background(), map[string]string{"CF_DNS_API_TOKEN": "good"}, srv.URL)
	if err != nil || !res.OK || len(res.Domains) != 1 || res.Domains[0] != "oxvip.vip" {
		t.Fatalf("expected valid cloudflare verify result, got res=%+v err=%v", res, err)
	}

	_, err = mgr.verifyCloudflare(context.Background(), map[string]string{"CF_DNS_API_TOKEN": "ip-blocked"}, srv.URL)
	if err == nil || !strings.Contains(err.Error(), "9109") {
		t.Fatalf("expected 9109 error message, got %v", err)
	}
}

func TestParseDoHTXTData(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{in: `"abc123"`, want: "abc123"},
		{in: `"part1" "part2"`, want: "part1part2"},
		{in: `plain-token`, want: "plain-token"},
		{in: `  "a\"b" `, want: `a"b`},
	}
	for _, tc := range cases {
		if got := parseDoHTXTData(tc.in); got != tc.want {
			t.Fatalf("parseDoHTXTData(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSmartDNSPreCheck_DoHRecoveryOnSERVFAIL(t *testing.T) {
	dohSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/dns-json")
		_, _ = w.Write([]byte(`{"Status":0,"Answer":[{"type":16,"data":"\"expected-txt-val\""}]}`))
	}))
	defer dohSrv.Close()

	wrap := buildSmartDNSPreCheck(context.Background(), dohSrv.Client(), []string{dohSrv.URL}, 15*time.Second)
	nativeCalls := 0
	ok, err := wrap("*.oxvip.vip", "_acme-challenge.oxvip.vip.", "expected-txt-val", func(fqdn, value string) (bool, error) {
		nativeCalls++
		return false, &testErr{msg: "authoritative nameservers: NS chin.ns.cloudflare.com.:53 returned SERVFAIL for _acme-challenge.oxvip.vip."}
	})
	if err != nil || !ok {
		t.Fatalf("expected DoH recovery to succeed immediately, got ok=%v err=%v", ok, err)
	}
	if nativeCalls != 1 {
		t.Fatalf("expected 1 native call, got %d", nativeCalls)
	}
}

func TestSmartDNSPreCheck_FallbackWaitOnSERVFAIL(t *testing.T) {
	dohSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/dns-json")
		_, _ = w.Write([]byte(`{"Status":3,"Answer":[]}`))
	}))
	defer dohSrv.Close()

	wrap := buildSmartDNSPreCheck(context.Background(), dohSrv.Client(), []string{dohSrv.URL}, 30*time.Millisecond)
	servfailCheck := func(fqdn, value string) (bool, error) {
		return false, &testErr{msg: "authoritative nameservers: NS chin.ns.cloudflare.com.:53 returned SERVFAIL for _acme-challenge.oxvip.vip."}
	}

	ok, err := wrap("*.oxvip.vip", "_acme-challenge.oxvip.vip.", "val-1", servfailCheck)
	if ok || err == nil {
		t.Fatalf("expected initial check before fallbackWait to return false with wait message, got ok=%v err=%v", ok, err)
	}

	time.Sleep(40 * time.Millisecond)
	ok, err = wrap("*.oxvip.vip", "_acme-challenge.oxvip.vip.", "val-1", servfailCheck)
	if !ok || err != nil {
		t.Fatalf("expected check after fallbackWait to proceed with true, nil; got ok=%v err=%v", ok, err)
	}

	// 验证真实权威 NXDOMAIN 不会被误判为本地 DNS 干扰而提前跳过
	wrapNX := buildSmartDNSPreCheck(context.Background(), dohSrv.Client(), []string{dohSrv.URL}, 20*time.Millisecond)
	nxCheck := func(fqdn, value string) (bool, error) {
		return false, &testErr{msg: "authoritative nameservers: NS chin.ns.cloudflare.com.:53 returned NXDOMAIN for _acme-challenge.oxvip.vip."}
	}
	_, _ = wrapNX("*.oxvip.vip", "_acme-challenge.oxvip.vip.", "val-2", nxCheck)
	time.Sleep(35 * time.Millisecond)
	ok, err = wrapNX("*.oxvip.vip", "_acme-challenge.oxvip.vip.", "val-2", nxCheck)
	if ok || err == nil || !strings.Contains(err.Error(), "NXDOMAIN") {
		t.Fatalf("expected NXDOMAIN not to skip precheck, got ok=%v err=%v", ok, err)
	}
}

type testErr struct {
	msg string
}

func (e *testErr) Error() string { return e.msg }

func TestRenewCertificateFallbackDeletedDNSCredential(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(":memory:", config.Load())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	cipher, _ := appcrypto.NewCipher(make([]byte, 32))
	enc1, _ := cipher.Encrypt(`{"CF_DNS_API_TOKEN":"old-token"}`)
	oldCred := &models.DNSCredential{Name: "OldCF", Provider: "cloudflare", ConfigEnc: enc1}
	if err := st.CreateDNSCredential(context.Background(), oldCred); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(st, cipher, filepath.Join(dir, "certs"), filepath.Join(dir, "acme"))
	mgr.SetIssuer(func(ctx context.Context, email, caURL, providerName string, env map[string]string, domains []string) ([]byte, []byte, error) {
		c, k := generateTestCertPEM(t, "*.oxvip.vip", time.Now().Add(90*24*time.Hour))
		return c, k, nil
	})

	cert := &models.Certificate{
		Name:            "Wildcard",
		Domains:         []string{"*.oxvip.vip"},
		DNSCredentialID: oldCred.ID,
		CAProvider:      CALetsEncrypt,
		AutoRenew:       true,
		Status:          "error",
	}
	if err := st.CreateCertificate(context.Background(), cert); err != nil {
		t.Fatal(err)
	}

	// 删除原 DNS 凭证并创建新凭证
	if err := st.DeleteDNSCredential(context.Background(), oldCred.ID); err != nil {
		t.Fatal(err)
	}
	enc2, _ := cipher.Encrypt(`{"CF_DNS_API_TOKEN":"new-token"}`)
	newCred := &models.DNSCredential{Name: "NewCF", Provider: "cloudflare", ConfigEnc: enc2}
	if err := st.CreateDNSCredential(context.Background(), newCred); err != nil {
		t.Fatal(err)
	}

	renewed, err := mgr.RenewCertificate(context.Background(), cert.ID, "admin@example.com")
	if err != nil {
		t.Fatalf("expected RenewCertificate to fallback to new credential, got err=%v", err)
	}
	if renewed.DNSCredentialID != newCred.ID || renewed.Status != "issued" {
		t.Fatalf("expected cert updated to cred=%d and issued, got cred=%d status=%s", newCred.ID, renewed.DNSCredentialID, renewed.Status)
	}
}

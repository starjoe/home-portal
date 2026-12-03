package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config 保存应用启动级配置（主要来源于环境变量，部分安全默认可由数据库设置覆盖）
type Config struct {
	ListenAddr      string
	DataDir         string
	DBPath          string
	MasterKey       string
	MasterKeyFile   string
	CertsDir        string
	ACMEDir         string
	BackupsDir      string
	NginxConfDir           string
	NginxStreamDir         string
	NginxAccessLogPath     string
	NginxBin               string
	NginxUseSudo           bool
	NginxDryRun            bool
	AccessLogRetentionDays int
	IPGeoEnrichEnabled     bool
	AdminLANOnly           bool
	AdminAllowCIDRs        []string
	AdminDenyStatus        int
	CookieSecure           bool
	TrustedProxies         []string
}

// Load 从环境变量加载运行配置并填充合理默认值
func Load() *Config {
	dataDir := getEnv("HOMELAB_DATA_DIR", "./data")
	retentionDays := getEnvInt("HOMELAB_ACCESS_LOG_RETENTION_DAYS", 30)
	if retentionDays <= 0 {
		retentionDays = 30
	}
	cfg := &Config{
		ListenAddr:             getEnv("HOMELAB_LISTEN_ADDR", ":8080"),
		DataDir:                dataDir,
		DBPath:                 getEnv("HOMELAB_DB_PATH", filepath.Join(dataDir, "homelab.db")),
		MasterKey:              strings.TrimSpace(os.Getenv("HOMELAB_MASTER_KEY")),
		MasterKeyFile:          getEnv("HOMELAB_MASTER_KEY_FILE", filepath.Join(dataDir, "master.key")),
		CertsDir:               filepath.Join(dataDir, "certs"),
		ACMEDir:                filepath.Join(dataDir, "acme"),
		BackupsDir:             getEnv("HOMELAB_BACKUPS_DIR", filepath.Join(dataDir, "backups")),
		NginxConfDir:           getEnv("HOMELAB_NGINX_CONF_DIR", "./nginx-conf/conf.d"),
		NginxStreamDir:         getEnv("HOMELAB_NGINX_STREAM_DIR", "./nginx-conf/stream.d"),
		NginxAccessLogPath:     getEnv("HOMELAB_NGINX_ACCESS_LOG", "/var/log/nginx/homelab-access.log"),
		NginxBin:               getEnv("HOMELAB_NGINX_BIN", "nginx"),
		NginxUseSudo:           getEnvBool("HOMELAB_NGINX_USE_SUDO", false),
		NginxDryRun:            getEnvBool("HOMELAB_NGINX_DRY_RUN", false),
		AccessLogRetentionDays: retentionDays,
		IPGeoEnrichEnabled:     getEnvBool("HOMELAB_IP_GEO_ENRICH_ENABLED", true),
		AdminLANOnly:           getEnvBool("HOMELAB_ADMIN_LAN_ONLY", true),
		AdminAllowCIDRs:        splitCSV(getEnv("HOMELAB_ADMIN_ALLOW_CIDRS", "127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7")),
		AdminDenyStatus:        getEnvInt("HOMELAB_ADMIN_DENY_STATUS", 403),
		CookieSecure:           getEnvBool("HOMELAB_COOKIE_SECURE", false),
		TrustedProxies:         splitCSV(getEnv("HOMELAB_TRUSTED_PROXIES", "127.0.0.1,::1")),
	}
	if cfg.AdminDenyStatus != 404 {
		cfg.AdminDenyStatus = 403
	}
	return cfg
}

// EnsureDirs 确保运行所需的本地数据及 Nginx 配置目录存在
func (c *Config) EnsureDirs() error {
	dirs := []string{
		c.DataDir,
		c.CertsDir,
		c.ACMEDir,
		c.BackupsDir,
		c.NginxConfDir,
		c.NginxStreamDir,
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return err
		}
	}
	return nil
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func getEnvInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func splitCSV(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

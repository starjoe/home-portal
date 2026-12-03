package main

import (
	"context"
	"crypto/tls"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"homelab-portal/internal/acme"
	"homelab-portal/internal/api"
	"homelab-portal/internal/autoban"
	"homelab-portal/internal/config"
	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/ipinfo"
	"homelab-portal/internal/nginx"
	"homelab-portal/internal/orchestrator"
	"homelab-portal/internal/router"
	"homelab-portal/internal/scheduler"
	"homelab-portal/internal/store"
)

func main() {
	// 全局规避 Go 1.23 默认 X25519Kyber768Draft00 导致部分公网/ACME/DNS API 握手超时的问题
	if defTransport, ok := http.DefaultTransport.(*http.Transport); ok {
		cloned := defTransport.Clone()
		if cloned.TLSClientConfig == nil {
			cloned.TLSClientConfig = &tls.Config{}
		}
		cloned.TLSClientConfig.CurvePreferences = []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP384}
		http.DefaultTransport = cloned
	}

	cfg := config.Load()
	if err := cfg.EnsureDirs(); err != nil {
		log.Fatalf("初始化数据目录失败: %v", err)
	}

	masterKey, err := appcrypto.LoadOrGenerateMasterKey(cfg.MasterKey, cfg.MasterKeyFile)
	if err != nil {
		log.Fatalf("加载加密主密钥失败: %v", err)
	}
	cipher, err := appcrypto.NewCipher(masterKey)
	if err != nil {
		log.Fatalf("初始化 AES-256-GCM 加密器失败: %v", err)
	}

	st, err := store.Open(cfg.DBPath, cfg)
	if err != nil {
		log.Fatalf("初始化 SQLite 数据库失败: %v", err)
	}
	defer func() {
		if err := st.Close(); err != nil {
			log.Printf("关闭数据库异常: %v", err)
		}
	}()

	nginxExec := &nginx.OSExecutor{
		Bin:     cfg.NginxBin,
		UseSudo: cfg.NginxUseSudo,
		DryRun:  cfg.NginxDryRun,
	}
	nginxMgr := nginx.NewManager(cfg.NginxConfDir, cfg.NginxStreamDir, nginxExec, cfg.NginxDryRun)
	acmeMgr := acme.NewManager(st, cipher, cfg.CertsDir, cfg.ACMEDir)
	routerFactory := &router.DefaultFactory{Cipher: cipher}
	orch := orchestrator.New(st, nginxMgr, acmeMgr, routerFactory)
	autoBanMgr := autoban.NewManager(st, cfg, nginxMgr, routerFactory)
	if err := autoBanMgr.LoadFromStore(context.Background()); err != nil {
		log.Printf("加载自动拉黑策略或黑名单失败: %v", err)
	}
	defer autoBanMgr.Close()

	logIngestor := nginx.NewAccessLogIngestor(st, cfg)
	logIngestor.SetOnIngested(autoBanMgr.EvaluateAccessLogs)

	sched := scheduler.New(st, acmeMgr, nginxMgr, orch)
	sched.SetAccessLogIngestor(logIngestor, cfg.AccessLogRetentionDays)
	sched.SetAutoBanManager(autoBanMgr)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if cfg.IPGeoEnrichEnabled {
		ipEnricher := ipinfo.NewEnricher(st)
		ipEnricher.Start(ctx)
		defer ipEnricher.Close()
		logIngestor.SetIPEnricher(ipEnricher)
		sched.SetIPEnricher(ipEnricher)
	}

	sched.Start(ctx)

	httpRouter := api.NewRouter(cfg, st, cipher, nginxMgr, acmeMgr, routerFactory, orch, sched)
	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           httpRouter,
		ReadHeaderTimeout: 15 * time.Second,
	}

	go func() {
		logStartupInfo(cfg.ListenAddr, cfg.NginxDryRun)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务异常退出: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("正在优雅关闭 HomeLab Portal...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP 服务关闭超时: %v", err)
	}
	sched.Stop()
	log.Println("HomeLab Portal 已退出")
}

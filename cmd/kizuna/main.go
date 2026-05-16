package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/behdanisohrab/kizuna/internal/captiveportal"
	"github.com/behdanisohrab/kizuna/internal/config"
	"github.com/behdanisohrab/kizuna/internal/dnsserver"
	"github.com/behdanisohrab/kizuna/internal/health"
	"github.com/behdanisohrab/kizuna/internal/httpserver"
	"github.com/behdanisohrab/kizuna/internal/logger"
	"github.com/behdanisohrab/kizuna/internal/metrics"
	"github.com/behdanisohrab/kizuna/internal/upstream"
)

func main() {
	cfgPath := flag.String("config", "configs/config.yaml", "path to config")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		panic(err)
	}
	log := logger.New(cfg.Logging)
	slog.SetDefault(log)

	h := health.New()
	m := metrics.New()
	portal := captiveportal.New(cfg.Portal)

	httpSrv, err := httpserver.New(cfg.HTTP, cfg.Probe, cfg.Security, log, h, m, portal)
	if err != nil {
		log.Error("http server init failed", "err", err)
		os.Exit(1)
	}
	dnsSrv := dnsserver.New(cfg.DNS, cfg.Security, log, h, m)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	upstream.New(cfg.Upstream, log, h, m).Start(ctx)

	errCh := make(chan error, 2)
	go func() { errCh <- httpSrv.Start() }()
	go func() { errCh <- dnsSrv.Start() }()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		log.Info("signal received, shutting down", "signal", sig.String())
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server exited", "err", err)
		}
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Error("http shutdown failed", "err", err)
	}
	dnsSrv.Shutdown()
	log.Info("shutdown complete")
}

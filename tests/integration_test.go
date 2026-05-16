package tests

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/behdanisohrab/kizuna/internal/captiveportal"
	"github.com/behdanisohrab/kizuna/internal/config"
	"github.com/behdanisohrab/kizuna/internal/health"
	"github.com/behdanisohrab/kizuna/internal/httpserver"
	"github.com/behdanisohrab/kizuna/internal/metrics"
)

func TestConnectTestEndpoint(t *testing.T) {
	cfg := config.Default()
	cfg.HTTP.Addr = ":18080"
	m := metrics.New()
	h := health.New()
	srv, err := httpserver.New(cfg.HTTP, cfg.Probe, cfg.Security, slog.Default(), h, m, captiveportal.New(cfg.Portal))
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Start() }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})
	time.Sleep(100 * time.Millisecond)
	resp, err := http.Get("http://127.0.0.1:18080/connecttest.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if string(b) != "Microsoft Connect Test" {
		t.Fatalf("unexpected body: %q", string(b))
	}
}

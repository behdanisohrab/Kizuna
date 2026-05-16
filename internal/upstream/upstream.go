package upstream

import (
	"context"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/behdanisohrab/kizuna/internal/config"
	"github.com/behdanisohrab/kizuna/internal/health"
	"github.com/behdanisohrab/kizuna/internal/metrics"
)

type Checker struct {
	cfg     config.UpstreamConfig
	log     *slog.Logger
	health  *health.Service
	metrics *metrics.Registry
	running atomic.Bool
}

func New(cfg config.UpstreamConfig, log *slog.Logger, h *health.Service, m *metrics.Registry) *Checker {
	return &Checker{cfg: cfg, log: log, health: h, metrics: m}
}

func (c *Checker) Start(ctx context.Context) {
	if !c.cfg.Enabled || len(c.cfg.Targets) == 0 {
		return
	}
	if !c.running.CompareAndSwap(false, true) {
		return
	}
	client := &http.Client{Timeout: c.cfg.TimeoutDuration()}
	ticker := time.NewTicker(c.cfg.IntervalDuration())
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				start := time.Now()
				ok := false
				for _, u := range c.cfg.Targets {
					req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
					resp, err := client.Do(req)
					if err == nil {
						_ = resp.Body.Close()
						if resp.StatusCode >= 200 && resp.StatusCode < 400 {
							ok = true
							break
						}
					}
				}
				c.health.SetUpstream(ok)
				if ok {
					c.metrics.UpstreamOK.Set(1)
				} else {
					c.metrics.UpstreamOK.Set(0)
				}
				c.health.SetLatencyMS(time.Since(start).Milliseconds())
			}
		}
	}()
}

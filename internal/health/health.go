package health

import (
	"sync/atomic"
	"time"
)

type Service struct {
	start   time.Time
	dnsOK   atomic.Bool
	httpOK  atomic.Bool
	upOK    atomic.Bool
	latency atomic.Int64
}

func New() *Service {
	s := &Service{start: time.Now()}
	s.dnsOK.Store(true)
	s.httpOK.Store(true)
	return s
}

func (s *Service) SetDNS(v bool)        { s.dnsOK.Store(v) }
func (s *Service) SetHTTP(v bool)       { s.httpOK.Store(v) }
func (s *Service) SetUpstream(v bool)   { s.upOK.Store(v) }
func (s *Service) SetLatencyMS(v int64) { s.latency.Store(v) }

func (s *Service) Snapshot() map[string]any {
	return map[string]any{
		"status":             "ok",
		"dns":                s.dnsOK.Load(),
		"http":               s.httpOK.Load(),
		"upstream":           s.upOK.Load(),
		"latency_ms":         s.latency.Load(),
		"uptime":             int64(time.Since(s.start).Seconds()),
		"uptime_human":       time.Since(s.start).String(),
		"service_start_unix": s.start.Unix(),
	}
}

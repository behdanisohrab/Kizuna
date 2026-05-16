package httpserver

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/behdanisohrab/kizuna/internal/captiveportal"
	"github.com/behdanisohrab/kizuna/internal/config"
	"github.com/behdanisohrab/kizuna/internal/health"
	"github.com/behdanisohrab/kizuna/internal/metrics"
	"github.com/behdanisohrab/kizuna/internal/security"
)

type Server struct {
	cfg       config.HTTPConfig
	probe     config.ProbeConfig
	log       *slog.Logger
	health    *health.Service
	metrics   *metrics.Registry
	portal    *captiveportal.Service
	allowlist *security.CIDRAllowlist
	trusted   *security.CIDRAllowlist
	limiter   *security.Limiter
	httpSrv   *http.Server
}

func New(cfg config.HTTPConfig, probe config.ProbeConfig, sec config.SecurityConfig, log *slog.Logger, h *health.Service, m *metrics.Registry, portal *captiveportal.Service) (*Server, error) {
	allow, err := security.NewCIDRAllowlist(sec.AllowedCIDRs)
	if err != nil {
		return nil, fmt.Errorf("build cidr allowlist: %w", err)
	}
	trusted, err := security.NewCIDRAllowlist(sec.TrustedProxyIPs)
	if err != nil {
		return nil, fmt.Errorf("build trusted proxy allowlist: %w", err)
	}
	s := &Server{
		cfg:       cfg,
		probe:     probe,
		log:       log,
		health:    h,
		metrics:   m,
		portal:    portal,
		allowlist: allow,
		trusted:   trusted,
		limiter:   security.NewLimiter(sec.RateLimitRPS, sec.RateLimitBurst),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/connecttest.txt", s.handleConnectTest)
	mux.HandleFunc("/ncsi.txt", s.handleNCSI)
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.Handle("/metrics", m.Handler())
	wrapped := s.middleware(mux, sec)
	s.httpSrv = &http.Server{
		Addr:           cfg.Addr,
		Handler:        wrapped,
		ReadTimeout:    cfg.ReadTimeoutDuration(),
		WriteTimeout:   cfg.WriteTimeoutDuration(),
		IdleTimeout:    cfg.IdleTimeoutDuration(),
		MaxHeaderBytes: cfg.MaxHeaderBytes,
		BaseContext: func(_ net.Listener) context.Context {
			return context.Background()
		},
	}
	if cfg.TLS {
		tlsCfg, err := loadTLSConfig(cfg)
		if err != nil {
			return nil, err
		}
		s.httpSrv.TLSConfig = tlsCfg
	}
	return s, nil
}

func (s *Server) Start() error {
	s.log.Info("http server starting", "addr", s.cfg.Addr, "tls", s.cfg.TLS)
	if s.cfg.TLS {
		if err := s.httpSrv.ListenAndServeTLS(s.cfg.TLSCertFile, s.cfg.TLSKeyFile); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
	if err := s.httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error { return s.httpSrv.Shutdown(ctx) }

func (s *Server) middleware(next http.Handler, sec config.SecurityConfig) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := security.ClientIPFromRequest(r, s.cfg.BehindProxy, s.trusted, s.cfg.RealIPHeader)
		if !s.allowlist.Allowed(ip) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if !s.limiter.Allow(ip) {
			http.Error(w, "too many requests", http.StatusTooManyRequests)
			return
		}
		defer func() {
			if rec := recover(); rec != nil {
				s.log.Error("panic recovered", "err", rec)
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if sec.EnableHSTS && s.cfg.TLS {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		cw := &codeWriter{ResponseWriter: w, code: 200}
		next.ServeHTTP(cw, r)
		s.metrics.HTTPRequests.WithLabelValues(r.URL.Path, fmt.Sprintf("%d", cw.code)).Inc()
	})
}

type codeWriter struct {
	http.ResponseWriter
	code int
}

func (w *codeWriter) WriteHeader(statusCode int) {
	w.code = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

func (s *Server) handleConnectTest(w http.ResponseWriter, _ *http.Request) {
	s.health.SetHTTP(true)
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte(s.probe.ConnectTestString))
}

func (s *Server) handleNCSI(w http.ResponseWriter, r *http.Request) {
	if s.portal.Enabled() {
		http.Redirect(w, r, s.portal.URL(), http.StatusFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte(s.probe.NCSIString))
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.health.Snapshot())
}

func loadTLSConfig(cfg config.HTTPConfig) (*tls.Config, error) {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.RequireMTLS {
		b, err := os.ReadFile(cfg.TLSClientCA)
		if err != nil {
			return nil, fmt.Errorf("read mTLS CA: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(b) {
			return nil, errors.New("invalid mTLS CA")
		}
		tlsCfg.ClientAuth = tls.RequireAndVerifyClientCert
		tlsCfg.ClientCAs = pool
	}
	tlsCfg.NextProtos = []string{"h2", "http/1.1"}
	return tlsCfg, nil
}

func NormalizeHost(host string) string {
	h := strings.TrimSpace(strings.ToLower(host))
	if !strings.HasSuffix(h, ".") {
		h += "."
	}
	return h
}

func ContextWithTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, d)
}

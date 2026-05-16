package dnsserver

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/miekg/dns"

	"github.com/behdanisohrab/kizuna/internal/config"
	"github.com/behdanisohrab/kizuna/internal/health"
	"github.com/behdanisohrab/kizuna/internal/metrics"
	"github.com/behdanisohrab/kizuna/internal/security"
)

type Server struct {
	cfg     config.DNSConfig
	log     *slog.Logger
	health  *health.Service
	metrics *metrics.Registry
	limiter *security.Limiter
	udp     *dns.Server
	tcp     *dns.Server
}

func New(cfg config.DNSConfig, sec config.SecurityConfig, log *slog.Logger, h *health.Service, m *metrics.Registry) *Server {
	s := &Server{cfg: cfg, log: log, health: h, metrics: m, limiter: security.NewLimiter(cfg.RateLimitRPS, cfg.RateLimitRPS/2)}
	mux := dns.NewServeMux()
	mux.HandleFunc(".", s.handleQuery)
	if cfg.EnableUDP {
		s.udp = &dns.Server{Addr: cfg.Addr, Net: "udp", Handler: mux, UDPSize: cfg.UDPSize}
	}
	if cfg.EnableTCP {
		s.tcp = &dns.Server{Addr: cfg.Addr, Net: "tcp", Handler: mux}
	}
	_ = sec
	return s
}

func (s *Server) Start() error {
	errCh := make(chan error, 2)
	started := 0
	if s.udp != nil {
		started++
		go func() {
			s.log.Info("dns udp listening", "addr", s.cfg.Addr)
			errCh <- s.udp.ListenAndServe()
		}()
	}
	if s.tcp != nil {
		started++
		go func() {
			s.log.Info("dns tcp listening", "addr", s.cfg.Addr)
			errCh <- s.tcp.ListenAndServe()
		}()
	}
	if started == 0 {
		return fmt.Errorf("dns server disabled for both tcp and udp")
	}
	return <-errCh
}

func (s *Server) Shutdown() {
	if s.udp != nil {
		_ = s.udp.ShutdownContext(context.Background())
	}
	if s.tcp != nil {
		_ = s.tcp.ShutdownContext(context.Background())
	}
}

func (s *Server) handleQuery(w dns.ResponseWriter, r *dns.Msg) {
	ip := security.ClientIP(w.RemoteAddr().String())
	if !s.limiter.Allow(ip) {
		msg := new(dns.Msg)
		msg.SetRcode(r, dns.RcodeRefused)
		_ = w.WriteMsg(msg)
		return
	}
	msg := new(dns.Msg)
	msg.SetReply(r)
	msg.Authoritative = true
	for _, q := range r.Question {
		host := strings.ToLower(q.Name)
		switch q.Qtype {
		case dns.TypeA:
			if ipStr, ok := s.cfg.ARecords[host]; ok {
				rr := &dns.A{Hdr: dns.RR_Header{Name: host, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60}}
				rr.A = netParseIPv4(ipStr)
				if rr.A != nil {
					msg.Answer = append(msg.Answer, rr)
				}
			}
		case dns.TypeAAAA:
			if ipStr, ok := s.cfg.AAAARecords[host]; ok {
				rr := &dns.AAAA{Hdr: dns.RR_Header{Name: host, Rrtype: dns.TypeAAAA, Class: dns.ClassINET, Ttl: 60}}
				rr.AAAA = netParseIP(ipStr)
				if rr.AAAA != nil {
					msg.Answer = append(msg.Answer, rr)
				}
			}
		case dns.TypeANY:
			if s.cfg.RefuseANY {
				msg.SetRcode(r, dns.RcodeRefused)
			}
		}
		s.metrics.DNSQueries.WithLabelValues(dns.TypeToString[q.Qtype], dns.RcodeToString[msg.Rcode]).Inc()
	}
	if len(msg.Answer) > 0 {
		s.health.SetDNS(true)
	}
	_ = w.WriteMsg(msg)
}

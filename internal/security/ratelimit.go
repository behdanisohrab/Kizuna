package security

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

type TokenBucket struct {
	mu         sync.Mutex
	tokens     float64
	last       time.Time
	rate       float64
	burst      float64
	evictAfter time.Duration
}

func NewTokenBucket(rate, burst int) *TokenBucket {
	return &TokenBucket{tokens: float64(burst), last: time.Now(), rate: float64(rate), burst: float64(burst), evictAfter: 2 * time.Minute}
}

func (b *TokenBucket) Allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	elapsed := now.Sub(b.last).Seconds()
	b.last = now
	b.tokens += elapsed * b.rate
	if b.tokens > b.burst {
		b.tokens = b.burst
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

type Limiter struct {
	mu      sync.Mutex
	buckets map[string]*TokenBucket
	rate    int
	burst   int
}

func NewLimiter(rate, burst int) *Limiter {
	if rate <= 0 {
		rate = 1000
	}
	if burst <= 0 {
		burst = rate / 2
		if burst < 10 {
			burst = 10
		}
	}
	return &Limiter{buckets: map[string]*TokenBucket{}, rate: rate, burst: burst}
}

func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	b, ok := l.buckets[key]
	if !ok {
		b = NewTokenBucket(l.rate, l.burst)
		l.buckets[key] = b
	}
	if len(l.buckets) > 100000 {
		for k := range l.buckets {
			delete(l.buckets, k)
			break
		}
	}
	l.mu.Unlock()
	return b.Allow()
}

func ClientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}

func ClientIPFromRequest(r *http.Request, behindProxy bool, trustedProxy *CIDRAllowlist, realIPHeader string) string {
	remoteIP := ClientIP(r.RemoteAddr)
	if !behindProxy {
		return remoteIP
	}
	if trustedProxy != nil && len(trustedProxy.nets) > 0 && !trustedProxy.Allowed(remoteIP) {
		return remoteIP
	}
	h := strings.TrimSpace(realIPHeader)
	if h == "" {
		h = "X-Forwarded-For"
	}
	v := r.Header.Get(h)
	if v == "" {
		return remoteIP
	}
	parts := strings.Split(v, ",")
	if len(parts) == 0 {
		return remoteIP
	}
	candidate := strings.TrimSpace(parts[0])
	if candidate == "" {
		return remoteIP
	}
	if net.ParseIP(candidate) == nil {
		return remoteIP
	}
	return candidate
}

type CIDRAllowlist struct {
	nets []netip.Prefix
}

func NewCIDRAllowlist(cidrs []string) (*CIDRAllowlist, error) {
	out := &CIDRAllowlist{}
	for _, c := range cidrs {
		p, err := netip.ParsePrefix(c)
		if err != nil {
			return nil, err
		}
		out.nets = append(out.nets, p)
	}
	return out, nil
}

func (a *CIDRAllowlist) Allowed(ip string) bool {
	if len(a.nets) == 0 {
		return true
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	for _, p := range a.nets {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

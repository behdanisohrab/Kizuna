package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Registry struct {
	HTTPRequests *prometheus.CounterVec
	DNSQueries   *prometheus.CounterVec
	UpstreamOK   prometheus.Gauge
	reg          *prometheus.Registry
}

func New() *Registry {
	reg := prometheus.NewRegistry()
	r := &Registry{
		HTTPRequests: prometheus.NewCounterVec(
			prometheus.CounterOpts{Name: "kizuna_http_requests_total", Help: "HTTP requests"},
			[]string{"path", "code"},
		),
		DNSQueries: prometheus.NewCounterVec(
			prometheus.CounterOpts{Name: "kizuna_dns_queries_total", Help: "DNS queries"},
			[]string{"qtype", "rcode"},
		),
		UpstreamOK: prometheus.NewGauge(prometheus.GaugeOpts{Name: "kizuna_upstream_ok", Help: "upstream check status"}),
		reg:        reg,
	}
	reg.MustRegister(r.HTTPRequests, r.DNSQueries, r.UpstreamOK)
	return r
}

func (r *Registry) Handler() http.Handler {
	return promhttp.HandlerFor(r.reg, promhttp.HandlerOpts{})
}

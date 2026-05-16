package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	HTTP     HTTPConfig     `yaml:"http"`
	DNS      DNSConfig      `yaml:"dns"`
	Probe    ProbeConfig    `yaml:"probe"`
	Portal   PortalConfig   `yaml:"portal"`
	Security SecurityConfig `yaml:"security"`
	Upstream UpstreamConfig `yaml:"upstream"`
	Logging  LoggingConfig  `yaml:"logging"`
}

type HTTPConfig struct {
	Addr           string `yaml:"addr"`
	TLS            bool   `yaml:"tls"`
	TLSCertFile    string `yaml:"tls_cert_file"`
	TLSKeyFile     string `yaml:"tls_key_file"`
	TLSClientCA    string `yaml:"tls_client_ca"`
	RequireMTLS    bool   `yaml:"require_mtls"`
	ReadTimeout    string `yaml:"read_timeout"`
	WriteTimeout   string `yaml:"write_timeout"`
	IdleTimeout    string `yaml:"idle_timeout"`
	EnableHTTP3    bool   `yaml:"enable_http3"`
	HTTP3Addr      string `yaml:"http3_addr"`
	BehindProxy    bool   `yaml:"behind_proxy"`
	RealIPHeader   string `yaml:"real_ip_header"`
	MaxHeaderBytes int    `yaml:"max_header_bytes"`
}

type DNSConfig struct {
	Addr         string            `yaml:"addr"`
	UDPSize      int               `yaml:"udp_size"`
	RateLimitRPS int               `yaml:"rate_limit_rps"`
	ARecords     map[string]string `yaml:"a_records"`
	AAAARecords  map[string]string `yaml:"aaaa_records"`
	RefuseANY    bool              `yaml:"refuse_any"`
	EnableTCP    bool              `yaml:"enable_tcp"`
	EnableUDP    bool              `yaml:"enable_udp"`
}

type ProbeConfig struct {
	ConnectTestString string `yaml:"connect_test_string"`
	NCSIString        string `yaml:"ncsi_string"`
}

type PortalConfig struct {
	Enabled     bool   `yaml:"enabled"`
	RedirectURL string `yaml:"redirect_url"`
}

type SecurityConfig struct {
	AllowedCIDRs    []string `yaml:"allowed_cidrs"`
	RateLimitRPS    int      `yaml:"rate_limit_rps"`
	RateLimitBurst  int      `yaml:"rate_limit_burst"`
	EnableHSTS      bool     `yaml:"enable_hsts"`
	TrustedProxyIPs []string `yaml:"trusted_proxy_ips"`
}

type UpstreamConfig struct {
	Enabled       bool     `yaml:"enabled"`
	Targets       []string `yaml:"targets"`
	Timeout       string   `yaml:"timeout"`
	CheckInterval string   `yaml:"check_interval"`
}

type LoggingConfig struct {
	Level string `yaml:"level"`
	JSON  bool   `yaml:"json"`
}

func Default() Config {
	return Config{
		HTTP: HTTPConfig{
			Addr:           ":8080",
			ReadTimeout:    "5s",
			WriteTimeout:   "5s",
			IdleTimeout:    "60s",
			MaxHeaderBytes: 8192,
			HTTP3Addr:      ":8443",
			RealIPHeader:   "X-Forwarded-For",
		},
		DNS: DNSConfig{
			Addr:         ":5353",
			UDPSize:      1232,
			RateLimitRPS: 500,
			ARecords: map[string]string{
				"dns.kizuna.ir.": "131.107.255.255",
			},
			RefuseANY: true,
			EnableTCP: true,
			EnableUDP: true,
		},
		Probe: ProbeConfig{
			ConnectTestString: "Microsoft Connect Test",
			NCSIString:        "Microsoft NCSI",
		},
		Portal: PortalConfig{},
		Security: SecurityConfig{
			RateLimitRPS:   5000,
			RateLimitBurst: 1000,
		},
		Upstream: UpstreamConfig{
			Timeout:       "2s",
			CheckInterval: "15s",
		},
		Logging: LoggingConfig{Level: "info"},
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return cfg, fmt.Errorf("read config: %w", err)
		}
		if err := yaml.Unmarshal(b, &cfg); err != nil {
			return cfg, fmt.Errorf("parse config: %w", err)
		}
	}
	applyEnvOverrides(&cfg)
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.HTTP.Addr == "" || c.DNS.Addr == "" {
		return errors.New("http.addr and dns.addr are required")
	}
	for h, ip := range c.DNS.ARecords {
		if !strings.HasSuffix(h, ".") {
			return fmt.Errorf("dns A record key must be FQDN with dot suffix: %s", h)
		}
		if net.ParseIP(ip) == nil {
			return fmt.Errorf("invalid DNS A record IP %s for host %s", ip, h)
		}
	}
	if c.HTTP.TLS {
		if c.HTTP.TLSCertFile == "" || c.HTTP.TLSKeyFile == "" {
			return errors.New("http tls enabled but cert/key missing")
		}
	}
	return nil
}

func (c HTTPConfig) ReadTimeoutDuration() time.Duration {
	return mustDuration(c.ReadTimeout, 5*time.Second)
}
func (c HTTPConfig) WriteTimeoutDuration() time.Duration {
	return mustDuration(c.WriteTimeout, 5*time.Second)
}
func (c HTTPConfig) IdleTimeoutDuration() time.Duration {
	return mustDuration(c.IdleTimeout, 60*time.Second)
}
func (c UpstreamConfig) TimeoutDuration() time.Duration {
	return mustDuration(c.Timeout, 2*time.Second)
}
func (c UpstreamConfig) IntervalDuration() time.Duration {
	return mustDuration(c.CheckInterval, 15*time.Second)
}

func mustDuration(raw string, def time.Duration) time.Duration {
	d, err := time.ParseDuration(raw)
	if err != nil {
		return def
	}
	return d
}

func applyEnvOverrides(c *Config) {
	setStringAny([]string{"KIZUNA_HTTP_ADDR", "KIZUNA_HTTP_ADDR"}, &c.HTTP.Addr)
	setBoolAny([]string{"KIZUNA_HTTP_TLS", "KIZUNA_HTTP_TLS"}, &c.HTTP.TLS)
	setStringAny([]string{"KIZUNA_HTTP_TLS_CERT", "KIZUNA_HTTP_TLS_CERT"}, &c.HTTP.TLSCertFile)
	setStringAny([]string{"KIZUNA_HTTP_TLS_KEY", "KIZUNA_HTTP_TLS_KEY"}, &c.HTTP.TLSKeyFile)
	setBoolAny([]string{"KIZUNA_HTTP_BEHIND_PROXY", "KIZUNA_HTTP_BEHIND_PROXY"}, &c.HTTP.BehindProxy)
	setStringAny([]string{"KIZUNA_HTTP_REAL_IP_HEADER", "KIZUNA_HTTP_REAL_IP_HEADER"}, &c.HTTP.RealIPHeader)
	setStringAny([]string{"KIZUNA_DNS_ADDR", "KIZUNA_DNS_ADDR"}, &c.DNS.Addr)
	setDNSRecordsAny([]string{"KIZUNA_DNS_A_RECORDS", "KIZUNA_DNS_A_RECORDS"}, &c.DNS.ARecords)
	setDNSRecordsAny([]string{"KIZUNA_DNS_AAAA_RECORDS", "KIZUNA_DNS_AAAA_RECORDS"}, &c.DNS.AAAARecords)
	setStringAny([]string{"KIZUNA_CONNECT_TEST_STRING", "KIZUNA_CONNECT_TEST_STRING"}, &c.Probe.ConnectTestString)
	setStringAny([]string{"KIZUNA_NCSI_STRING", "KIZUNA_NCSI_STRING"}, &c.Probe.NCSIString)
	setBoolAny([]string{"KIZUNA_PORTAL_ENABLED", "KIZUNA_PORTAL_ENABLED"}, &c.Portal.Enabled)
	setStringAny([]string{"KIZUNA_PORTAL_REDIRECT_URL", "KIZUNA_PORTAL_REDIRECT_URL"}, &c.Portal.RedirectURL)
	setIntAny([]string{"KIZUNA_RATE_LIMIT_RPS", "KIZUNA_RATE_LIMIT_RPS"}, &c.Security.RateLimitRPS)
	setCSVAny([]string{"KIZUNA_SECURITY_ALLOWED_CIDRS", "KIZUNA_SECURITY_ALLOWED_CIDRS"}, &c.Security.AllowedCIDRs)
	setCSVAny([]string{"KIZUNA_SECURITY_TRUSTED_PROXY_IPS", "KIZUNA_SECURITY_TRUSTED_PROXY_IPS"}, &c.Security.TrustedProxyIPs)
}

func setString(k string, dst *string) {
	if v := os.Getenv(k); v != "" {
		*dst = v
	}
}

func setStringAny(keys []string, dst *string) {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			*dst = v
			return
		}
	}
}

func setBool(k string, dst *bool) {
	if v := os.Getenv(k); v != "" {
		if p, err := strconv.ParseBool(v); err == nil {
			*dst = p
		}
	}
}

func setBoolAny(keys []string, dst *bool) {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			if p, err := strconv.ParseBool(v); err == nil {
				*dst = p
				return
			}
		}
	}
}

func setInt(k string, dst *int) {
	if v := os.Getenv(k); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			*dst = p
		}
	}
}

func setIntAny(keys []string, dst *int) {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			if p, err := strconv.Atoi(v); err == nil {
				*dst = p
				return
			}
		}
	}
}

func setCSV(k string, dst *[]string) {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	*dst = out
}

func setCSVAny(keys []string, dst *[]string) {
	for _, k := range keys {
		if strings.TrimSpace(os.Getenv(k)) != "" {
			setCSV(k, dst)
			return
		}
	}
}

func setDNSRecords(k string, dst *map[string]string) {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return
	}
	if *dst == nil {
		*dst = map[string]string{}
	}
	pairs := strings.Split(v, ",")
	for _, pair := range pairs {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		kv := strings.SplitN(pair, "=", 2)
		if len(kv) != 2 {
			continue
		}
		host := strings.TrimSpace(strings.ToLower(kv[0]))
		ip := strings.TrimSpace(kv[1])
		if host == "" || ip == "" {
			continue
		}
		if !strings.HasSuffix(host, ".") {
			host += "."
		}
		(*dst)[host] = ip
	}
}

func setDNSRecordsAny(keys []string, dst *map[string]string) {
	for _, k := range keys {
		if strings.TrimSpace(os.Getenv(k)) != "" {
			setDNSRecords(k, dst)
			return
		}
	}
}

package captiveportal

import "github.com/behdanisohrab/kizuna/internal/config"

type Service struct {
	enabled bool
	url     string
}

func New(cfg config.PortalConfig) *Service {
	return &Service{enabled: cfg.Enabled, url: cfg.RedirectURL}
}

func (s *Service) Enabled() bool { return s.enabled && s.url != "" }
func (s *Service) URL() string   { return s.url }

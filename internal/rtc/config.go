package rtc

import (
	"os"
	"strings"
	"time"
)

const (
	defaultBaseURL  = "http://127.0.0.1:8080/api"
	defaultTimeout  = 30 * time.Second
	defaultCacheTTL = 10 * time.Minute
)

// Config agrupa a configuração do cliente da API oficial.
type Config struct {
	BaseURL  string
	Timeout  time.Duration
	CacheTTL time.Duration
}

// ConfigFromEnv lê RTC_API_URL, RTC_TIMEOUT e RTC_CACHE_TTL, aplicando os
// defaults da spec quando a variável está ausente ou inválida.
func ConfigFromEnv() Config {
	cfg := Config{
		BaseURL:  defaultBaseURL,
		Timeout:  defaultTimeout,
		CacheTTL: defaultCacheTTL,
	}

	if v := strings.TrimSpace(os.Getenv("RTC_API_URL")); v != "" {
		cfg.BaseURL = strings.TrimRight(v, "/")
	}
	if v := strings.TrimSpace(os.Getenv("RTC_TIMEOUT")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cfg.Timeout = d
		}
	}
	if v := strings.TrimSpace(os.Getenv("RTC_CACHE_TTL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d >= 0 {
			cfg.CacheTTL = d
		}
	}

	return cfg
}

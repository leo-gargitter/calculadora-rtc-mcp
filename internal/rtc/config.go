package rtc

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL         = "http://127.0.0.1:8080/api"
	defaultTimeout         = 30 * time.Second
	defaultCacheTTL        = 10 * time.Minute
	defaultPostCacheTTL    = 5 * time.Minute
	defaultCacheMaxEntries = 500
)

// DefaultCacheMaxEntries é o teto padrão do cache de dados abertos.
const DefaultCacheMaxEntries = defaultCacheMaxEntries

// Config agrupa a configuração do cliente da API oficial.
type Config struct {
	BaseURL  string
	Timeout  time.Duration
	CacheTTL time.Duration
	// PostCacheTTL é o TTL do cache dos POSTs de cálculo. Zero desliga o
	// cache; o teto de entradas é o mesmo CacheMaxEntries.
	PostCacheTTL time.Duration
	// CacheMaxEntries limita o número de entradas do cache em memória dos
	// dados abertos. Valores <= 0 são normalizados para
	// DefaultCacheMaxEntries pelo cliente.
	CacheMaxEntries int
}

// ConfigFromEnv lê RTC_API_URL, RTC_TIMEOUT, RTC_CACHE_TTL,
// RTC_POST_CACHE_TTL e RTC_CACHE_MAX_ENTRIES, aplicando os defaults da spec
// quando a variável está ausente ou inválida.
func ConfigFromEnv() Config {
	cfg := Config{
		BaseURL:         defaultBaseURL,
		Timeout:         defaultTimeout,
		CacheTTL:        defaultCacheTTL,
		PostCacheTTL:    defaultPostCacheTTL,
		CacheMaxEntries: defaultCacheMaxEntries,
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
	if v := strings.TrimSpace(os.Getenv("RTC_POST_CACHE_TTL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d >= 0 {
			cfg.PostCacheTTL = d
		}
	}
	if v := strings.TrimSpace(os.Getenv("RTC_CACHE_MAX_ENTRIES")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.CacheMaxEntries = n
		}
	}

	return cfg
}

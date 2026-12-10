package simples

import (
	"os"
	"strings"
	"time"
)

const (
	defaultBaseURL = "http://127.0.0.1:8082/api"
	defaultTimeout = 30 * time.Second
)

// Config agrupa a configuração do cliente da Calculadora do Simples Nacional.
type Config struct {
	BaseURL string
	Timeout time.Duration
}

// ConfigFromEnv lê SIMPLES_API_URL e SIMPLES_TIMEOUT, aplicando os defaults da
// spec quando a variável está ausente ou inválida.
func ConfigFromEnv() Config {
	cfg := Config{
		BaseURL: defaultBaseURL,
		Timeout: defaultTimeout,
	}
	if v := strings.TrimSpace(os.Getenv("SIMPLES_API_URL")); v != "" {
		cfg.BaseURL = strings.TrimRight(v, "/")
	}
	if v := strings.TrimSpace(os.Getenv("SIMPLES_TIMEOUT")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cfg.Timeout = d
		}
	}
	return cfg
}

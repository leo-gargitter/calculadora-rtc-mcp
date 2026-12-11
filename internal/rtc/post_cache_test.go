package rtc_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

func TestCachePOST(t *testing.T) {
	t.Run("duas chamadas idênticas usam cache", func(t *testing.T) {
		var requests atomic.Int64
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
			io.WriteString(w, `{"vBC":"12.00","vCBS":"1.06","vIBS":"0.01"}`)
		}))
		defer server.Close()

		client := rtc.NewClient(rtc.Config{
			BaseURL:         server.URL,
			Timeout:         2 * time.Second,
			CacheTTL:        time.Minute,
			PostCacheTTL:    time.Minute,
			CacheMaxEntries: 10,
		})
		payload := json.RawMessage(`{"id":"x","itens":[{"numero":1,"baseCalculo":12.00}]}`)

		primeira, err := client.PostJSON(context.Background(), "/calculadora/regime-geral", payload)
		if err != nil {
			t.Fatalf("primeira chamada: %v", err)
		}
		segunda, err := client.PostJSON(context.Background(), "/calculadora/regime-geral", payload)
		if err != nil {
			t.Fatalf("segunda chamada: %v", err)
		}

		if primeira.Cache {
			t.Error("primeira chamada não deve ser cache")
		}
		if !segunda.Cache {
			t.Error("segunda chamada deve marcar cache=true")
		}
		if got := requests.Load(); got != 1 {
			t.Fatalf("requisições HTTP = %d, quer 1 (cache deveria evitar a segunda)", got)
		}
		if string(primeira.Body) != string(segunda.Body) {
			t.Errorf("corpo do cache difere do original: %s != %s", segunda.Body, primeira.Body)
		}
	})

	t.Run("ttl zero desliga o cache", func(t *testing.T) {
		var requests atomic.Int64
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
			io.WriteString(w, `{"ok":true}`)
		}))
		defer server.Close()

		client := rtc.NewClient(rtc.Config{
			BaseURL:      server.URL,
			Timeout:      2 * time.Second,
			CacheTTL:     time.Minute,
			PostCacheTTL: 0,
		})
		payload := json.RawMessage(`{"id":"ttl-zero"}`)

		for i := 0; i < 2; i++ {
			result, err := client.PostJSON(context.Background(), "/calculadora/regime-geral", payload)
			if err != nil {
				t.Fatalf("chamada %d: %v", i, err)
			}
			if result.Cache {
				t.Errorf("chamada %d não deveria usar cache com TTL zero", i)
			}
		}
		if got := requests.Load(); got != 2 {
			t.Fatalf("requisições HTTP = %d, quer 2 (cache desligado)", got)
		}
	})

	t.Run("corpos diferentes não compartilham entrada", func(t *testing.T) {
		var requests atomic.Int64
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
			io.WriteString(w, `{"ok":true}`)
		}))
		defer server.Close()

		client := rtc.NewClient(rtc.Config{
			BaseURL:      server.URL,
			Timeout:      2 * time.Second,
			CacheTTL:     time.Minute,
			PostCacheTTL: time.Minute,
		})

		primeira, err := client.PostJSON(context.Background(), "/calculadora/regime-geral", json.RawMessage(`{"id":"a","baseCalculo":10}`))
		if err != nil {
			t.Fatalf("corpo A: %v", err)
		}
		segunda, err := client.PostJSON(context.Background(), "/calculadora/regime-geral", json.RawMessage(`{"id":"b","baseCalculo":10}`))
		if err != nil {
			t.Fatalf("corpo B: %v", err)
		}
		terceira, err := client.PostJSON(context.Background(), "/calculadora/regime-geral", json.RawMessage(`{"id":"a","baseCalculo":10}`))
		if err != nil {
			t.Fatalf("corpo A repetido: %v", err)
		}

		if primeira.Cache {
			t.Error("corpo A não deveria ser cache na primeira chamada")
		}
		if segunda.Cache {
			t.Error("corpo B não pode compartilhar a entrada do corpo A")
		}
		if !terceira.Cache {
			t.Error("corpo A repetido deveria vir do cache")
		}
		if got := requests.Load(); got != 2 {
			t.Fatalf("requisições HTTP = %d, quer 2 (A e B; repetição de A veio do cache)", got)
		}
	})
}

func TestConfigFromEnvPostCacheTTL(t *testing.T) {
	casos := []struct {
		nome  string
		valor string
		quer  time.Duration
	}{
		{"ausente usa default", "", 5 * time.Minute},
		{"válido", "90s", 90 * time.Second},
		{"zero desliga", "0", 0},
		{"inválido volta ao default", "abc", 5 * time.Minute},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			t.Setenv("RTC_POST_CACHE_TTL", tc.valor)
			if got := rtc.ConfigFromEnv().PostCacheTTL; got != tc.quer {
				t.Fatalf("PostCacheTTL = %v, quer %v", got, tc.quer)
			}
		})
	}
}

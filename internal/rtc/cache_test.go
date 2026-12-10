package rtc_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

// TestCacheMaxEntriesDescartaMaisAntigo prova que o cache de dados abertos
// tem teto: inserir mais entradas que o limite não faz o tamanho crescer e
// a entrada mais antiga é a primeira descartada (FIFO).
func TestCacheMaxEntriesDescartaMaisAntigo(t *testing.T) {
	var mu sync.Mutex
	requests := map[string]int{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests[r.URL.Path+r.URL.RawQuery]++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		io.WriteString(w, `{"ok":true}`)
	}))
	defer server.Close()

	client := rtc.NewClient(rtc.Config{
		BaseURL:         server.URL,
		Timeout:         2 * time.Second,
		CacheTTL:        time.Minute,
		CacheMaxEntries: 3,
	})
	if got := client.CacheMaxEntries(); got != 3 {
		t.Fatalf("CacheMaxEntries = %d, quer 3", got)
	}

	endpoint := func(i int) string {
		return fmt.Sprintf("/calculadora/dados-abertos/ncm/vigentes?data=2026-12-10&i=%d", i)
	}

	for i := 0; i < 10; i++ {
		result, err := client.GetCachedJSON(context.Background(), endpoint(i))
		if err != nil {
			t.Fatalf("inserir %d: %v", i, err)
		}
		if result.Cache {
			t.Errorf("chamada %d deveria ser miss", i)
		}
	}

	if got := client.CacheLen(); got != 3 {
		t.Fatalf("CacheLen após 10 inserções = %d, quer 3 (teto)", got)
	}

	total := func() int {
		mu.Lock()
		defer mu.Unlock()
		soma := 0
		for _, n := range requests {
			soma += n
		}
		return soma
	}
	if got := total(); got != 10 {
		t.Fatalf("requisições HTTP = %d, quer 10", got)
	}

	// A mais nova (9) continua em cache: nenhum HTTP novo.
	nova, err := client.GetCachedJSON(context.Background(), endpoint(9))
	if err != nil {
		t.Fatal(err)
	}
	if !nova.Cache {
		t.Error("entrada mais nova deveria estar em cache")
	}
	if got := total(); got != 10 {
		t.Fatalf("requisições após hit = %d, quer 10", got)
	}

	// A mais antiga (0) foi descartada: volta ao upstream, e o tamanho
	// continua respeitando o teto.
	antiga, err := client.GetCachedJSON(context.Background(), endpoint(0))
	if err != nil {
		t.Fatal(err)
	}
	if antiga.Cache {
		t.Error("entrada mais antiga deveria ter sido descartada (miss)")
	}
	if got := total(); got != 11 {
		t.Fatalf("requisições após miss da antiga = %d, quer 11", got)
	}
	if got := client.CacheLen(); got != 3 {
		t.Fatalf("CacheLen após reinserir a antiga = %d, quer 3", got)
	}
}

func TestCacheMaxEntriesDefaultQuandoNaoInformado(t *testing.T) {
	client := rtc.NewClient(rtc.Config{BaseURL: "http://127.0.0.1:1", Timeout: time.Second, CacheTTL: time.Minute})
	if got := client.CacheMaxEntries(); got != rtc.DefaultCacheMaxEntries {
		t.Fatalf("CacheMaxEntries (zero) = %d, quer default %d", got, rtc.DefaultCacheMaxEntries)
	}
	if rtc.DefaultCacheMaxEntries != 500 {
		t.Fatalf("DefaultCacheMaxEntries = %d, quer 500", rtc.DefaultCacheMaxEntries)
	}
}

func TestConfigFromEnvCacheMaxEntries(t *testing.T) {
	casos := []struct {
		nome  string
		valor string
		quer  int
	}{
		{"ausente", "", 500},
		{"válido", "7", 7},
		{"válido com espaços", " 12 ", 12},
		{"zero volta ao default", "0", 500},
		{"negativo volta ao default", "-3", 500},
		{"inválido volta ao default", "abc", 500},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			t.Setenv("RTC_CACHE_MAX_ENTRIES", tc.valor)
			if got := rtc.ConfigFromEnv().CacheMaxEntries; got != tc.quer {
				t.Fatalf("CacheMaxEntries = %d, quer %d", got, tc.quer)
			}
		})
	}
}

package rtc_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

// TestRetry503FalhaDuasVezesESucedeNaTerceira: 503, 503, 200 deve ter sucesso
// na terceira tentativa, após os backoffs de 100ms e 300ms (+jitter).
func TestRetry503FalhaDuasVezesESucedeNaTerceira(t *testing.T) {
	var tentativas atomic.Int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if tentativas.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			io.WriteString(w, "em manutenção")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		w.Header().Set("X-CALC-DB-VERSION", "V0074")
		io.WriteString(w, `{"vBC":"1200.00"}`)
	}))
	defer server.Close()

	client := rtc.NewClient(configFor(server.URL, 2*time.Second, time.Minute))

	inicio := time.Now()
	result, err := client.PostJSON(context.Background(), "/calculadora/regime-geral", json.RawMessage(`{"id":"x"}`))
	elapsed := time.Since(inicio)
	if err != nil {
		t.Fatalf("PostJSON após retries: %v", err)
	}
	if string(result.Body) != `{"vBC":"1200.00"}` {
		t.Errorf("body = %s", result.Body)
	}
	if got := tentativas.Load(); got != 3 {
		t.Fatalf("tentativas = %d, quer 3", got)
	}
	if elapsed < 380*time.Millisecond {
		t.Errorf("elapsed = %v, quer >= 380ms (backoff 100+300ms + jitter)", elapsed)
	}
	if result.AppVersion != "1.7.3" {
		t.Errorf("AppVersion = %q, quer 1.7.3", result.AppVersion)
	}
}

// TestRetry502E504: os outros dois status transitórios também são repetidos.
func TestRetry502E504(t *testing.T) {
	for _, status := range []int{http.StatusBadGateway, http.StatusGatewayTimeout} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var tentativas atomic.Int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tentativas.Add(1) == 1 {
					w.WriteHeader(status)
					io.WriteString(w, "falha transitória")
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
				io.WriteString(w, `{"ok":true}`)
			}))
			defer server.Close()

			client := rtc.NewClient(configFor(server.URL, 2*time.Second, time.Minute))
			if _, err := client.GetJSON(context.Background(), "/calculadora/dados-abertos/versao"); err != nil {
				t.Fatalf("GetJSON: %v", err)
			}
			if got := tentativas.Load(); got != 2 {
				t.Fatalf("tentativas = %d, quer 2", got)
			}
		})
	}
}

// TestRetryNaoRepete400: erro de cliente do upstream volta na primeira
// tentativa, sem retry.
func TestRetryNaoRepete400(t *testing.T) {
	var tentativas atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tentativas.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, "payload inválido")
	}))
	defer server.Close()

	client := rtc.NewClient(configFor(server.URL, 2*time.Second, time.Minute))
	_, err := client.PostJSON(context.Background(), "/calculadora/regime-geral", json.RawMessage(`{"id":"x"}`))

	var rtcErr *rtc.Error
	if !errors.As(err, &rtcErr) {
		t.Fatalf("erro = %v, quer *rtc.Error", err)
	}
	if rtcErr.Codigo != "UPSTREAM_HTTP_400" {
		t.Fatalf("codigo = %s, quer UPSTREAM_HTTP_400", rtcErr.Codigo)
	}
	if got := tentativas.Load(); got != 1 {
		t.Fatalf("tentativas = %d, quer 1 (4xx não é repetido)", got)
	}
}

// TestRetryNaoRepete500: fora da lista 502/503/504, o 500 também não é repetido.
func TestRetryNaoRepete500(t *testing.T) {
	var tentativas atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tentativas.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, "erro interno")
	}))
	defer server.Close()

	client := rtc.NewClient(configFor(server.URL, 2*time.Second, time.Minute))
	_, err := client.PostJSON(context.Background(), "/calculadora/regime-geral", json.RawMessage(`{"id":"x"}`))

	var rtcErr *rtc.Error
	if !errors.As(err, &rtcErr) {
		t.Fatalf("erro = %v, quer *rtc.Error", err)
	}
	if rtcErr.Codigo != "UPSTREAM_HTTP_500" {
		t.Fatalf("codigo = %s, quer UPSTREAM_HTTP_500", rtcErr.Codigo)
	}
	if got := tentativas.Load(); got != 1 {
		t.Fatalf("tentativas = %d, quer 1", got)
	}
}

// TestRetryEsgotaTresTentativas: 503 persistente volta o erro da última
// tentativa após exatamente 3 chamadas.
func TestRetryEsgotaTresTentativas(t *testing.T) {
	var tentativas atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tentativas.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, "fora do ar")
	}))
	defer server.Close()

	client := rtc.NewClient(configFor(server.URL, 2*time.Second, time.Minute))
	_, err := client.PostJSON(context.Background(), "/calculadora/regime-geral", json.RawMessage(`{"id":"x"}`))

	var rtcErr *rtc.Error
	if !errors.As(err, &rtcErr) {
		t.Fatalf("erro = %v, quer *rtc.Error", err)
	}
	if rtcErr.Codigo != "UPSTREAM_HTTP_503" {
		t.Fatalf("codigo = %s, quer UPSTREAM_HTTP_503", rtcErr.Codigo)
	}
	if got := tentativas.Load(); got != 3 {
		t.Fatalf("tentativas = %d, quer 3", got)
	}
}

// TestRetryTimeoutDeTransporte: timeout de transporte (cliente) também é
// transitório — as duas primeiras tentativas estouram o timeout e a terceira
// sucede.
func TestRetryTimeoutDeTransporte(t *testing.T) {
	var tentativas atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tentativas.Add(1) < 3 {
			select {
			case <-time.After(500 * time.Millisecond):
			case <-r.Context().Done():
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		io.WriteString(w, `{"ok":true}`)
	}))
	defer server.Close()

	httpClient := &http.Client{
		Timeout:   50 * time.Millisecond,
		Transport: &http.Transport{DisableKeepAlives: true},
	}
	client := rtc.NewClientWithHTTP(configFor(server.URL, 50*time.Millisecond, time.Minute), httpClient)

	result, err := client.GetJSON(context.Background(), "/calculadora/dados-abertos/versao")
	if err != nil {
		t.Fatalf("GetJSON após timeouts transitórios: %v", err)
	}
	if string(result.Body) != `{"ok":true}` {
		t.Errorf("body = %s", result.Body)
	}
	if got := tentativas.Load(); got != 3 {
		t.Fatalf("tentativas = %d, quer 3", got)
	}
}

// TestRetryRespeitaContexto: com o contexto expirando durante o backoff, a
// chamada aborta sem novas tentativas.
func TestRetryRespeitaContexto(t *testing.T) {
	var tentativas atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tentativas.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, "fora do ar")
	}))
	defer server.Close()

	client := rtc.NewClient(configFor(server.URL, 2*time.Second, time.Minute))

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	inicio := time.Now()
	_, err := client.PostJSON(ctx, "/calculadora/regime-geral", json.RawMessage(`{"id":"x"}`))
	elapsed := time.Since(inicio)
	if err == nil {
		t.Fatal("esperava erro de contexto")
	}
	var rtcErr *rtc.Error
	if !errors.As(err, &rtcErr) {
		t.Fatalf("erro = %v, quer *rtc.Error", err)
	}
	if rtcErr.Codigo != rtc.CodeUpstreamTimeout {
		t.Fatalf("codigo = %s, quer %s", rtcErr.Codigo, rtc.CodeUpstreamTimeout)
	}
	if got := tentativas.Load(); got != 1 {
		t.Fatalf("tentativas = %d, quer 1 (contexto expirou no backoff)", got)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("elapsed = %v, quer retorno rápido ao expirar o contexto", elapsed)
	}
}

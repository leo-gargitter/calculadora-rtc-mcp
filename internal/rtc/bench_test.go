package rtc_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

// Benchmarks do cliente HTTP contra httptest local: nenhuma rede externa.
// A latência simulada (20 ms) fixa o piso de cada chamada — diferenças acima
// disso são transporte/serialização do cliente, não o upstream real.

var sinkResult *rtc.Result

const latenciaSimulada = 20 * time.Millisecond

func benchServerComLatencia(b *testing.B) *httptest.Server {
	b.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-time.After(latenciaSimulada):
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		w.Header().Set("X-CALC-DB-VERSION", "V0074")
		_, _ = io.WriteString(w, `{"vBC":"1200.00"}`)
	}))
	b.Cleanup(server.Close)
	return server
}

func BenchmarkPostJSONComLatencia20ms(b *testing.B) {
	server := benchServerComLatencia(b)
	client := rtc.NewClient(configFor(server.URL, 5*time.Second, time.Minute))
	ctx := context.Background()
	payload := json.RawMessage(`{"id":"x","valor":"1200.00"}`)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := client.PostJSON(ctx, "/calculadora/regime-geral", payload)
		if err != nil {
			b.Fatalf("PostJSON: %v", err)
		}
		sinkResult = res
	}
}

func BenchmarkGetJSONComLatencia20ms(b *testing.B) {
	server := benchServerComLatencia(b)
	client := rtc.NewClient(configFor(server.URL, 5*time.Second, time.Minute))
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := client.GetJSON(ctx, "/calculadora/dados-abertos/ncm/vigentes?data=2026-12-10")
		if err != nil {
			b.Fatalf("GetJSON: %v", err)
		}
		sinkResult = res
	}
}

// BenchmarkCacheHit mede GetCachedJSON com a entrada já aquecida: nenhuma
// requisição HTTP acontece dentro do loop.

func BenchmarkCacheHit(b *testing.B) {
	server := benchServerComLatencia(b)
	client := rtc.NewClient(configFor(server.URL, 5*time.Second, time.Minute))
	ctx := context.Background()
	endpoint := "/calculadora/dados-abertos/ncm/vigentes?data=2026-12-10"

	if _, err := client.GetCachedJSON(ctx, endpoint); err != nil {
		b.Fatalf("aquecimento GetCachedJSON: %v", err)
	}
	if res, err := client.GetCachedJSON(ctx, endpoint); err != nil || !res.Cache {
		b.Fatalf("aquecimento deveria ser hit (res=%v err=%v)", res, err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := client.GetCachedJSON(ctx, endpoint)
		if err != nil {
			b.Fatalf("GetCachedJSON hit: %v", err)
		}
		sinkResult = res
	}
}

// BenchmarkCacheMiss usa um endpoint único por iteração para cada chamada
// ser um miss de verdade. A formatação da chave única faz parte do loop
// (1 alocação deliberada por iteração); o servidor dorme os mesmos 20 ms do
// hit, que nunca chega ao handler.

func BenchmarkCacheMiss(b *testing.B) {
	server := benchServerComLatencia(b)
	client := rtc.NewClient(configFor(server.URL, 5*time.Second, time.Minute))
	ctx := context.Background()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		endpoint := "/calculadora/dados-abertos/ncm/vigentes?data=2026-12-10&i=" + strconv.Itoa(i)
		res, err := client.GetCachedJSON(ctx, endpoint)
		if err != nil {
			b.Fatalf("GetCachedJSON miss: %v", err)
		}
		if res.Cache {
			b.Fatalf("iteração %d deveria ser miss", i)
		}
		sinkResult = res
	}
}

// BenchmarkRetry503SucessoNaTerceira mede o custo de recuperar de duas
// falhas transitórias (503, 503, 200). O número é dominado pelos backoffs
// fixos de 100 ms e 300 ms (+ jitter de até 25%) da política de retry — não
// pela latência do servidor, que aqui responde na hora. O contador avança de
// 3 em 3 a cada chamada bem-sucedida porque as chamadas do benchmark são
// sequenciais.

func BenchmarkRetry503SucessoNaTerceira(b *testing.B) {
	var tentativas atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if tentativas.Add(1)%3 != 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, "em manutenção")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		w.Header().Set("X-CALC-DB-VERSION", "V0074")
		_, _ = io.WriteString(w, `{"vBC":"1200.00"}`)
	}))
	b.Cleanup(server.Close)

	client := rtc.NewClient(configFor(server.URL, 5*time.Second, time.Minute))
	ctx := context.Background()
	payload := json.RawMessage(`{"id":"x","valor":"1200.00"}`)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res, err := client.PostJSON(ctx, "/calculadora/regime-geral", payload)
		if err != nil {
			b.Fatalf("PostJSON com retry: %v", err)
		}
		sinkResult = res
	}
}

package rtc_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
	"go.uber.org/goleak"
)

func configFor(baseURL string, timeout, ttl time.Duration) rtc.Config {
	return rtc.Config{BaseURL: baseURL, Timeout: timeout, CacheTTL: ttl}
}

func TestPostJSONProvenance(t *testing.T) {
	payload := json.RawMessage(`{"id":"x","valor":"1200.00","numero":1200.00}`)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("método = %s, quer POST", r.Method)
		}
		if r.URL.Path != "/calculadora/regime-geral" {
			t.Errorf("path = %s", r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != string(payload) {
			t.Errorf("payload = %s, quer %s", body, payload)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		w.Header().Set("X-CALC-DB-VERSION", "V0074")
		io.WriteString(w, `{"vBC":"1200.00"}`)
	}))
	defer server.Close()

	client := rtc.NewClient(configFor(server.URL, 2*time.Second, time.Minute))
	result, err := client.PostJSON(context.Background(), "/calculadora/regime-geral", payload)
	if err != nil {
		t.Fatalf("PostJSON: %v", err)
	}

	if string(result.Body) != `{"vBC":"1200.00"}` {
		t.Errorf("body = %s", result.Body)
	}
	if result.AppVersion != "1.7.3" || result.DBVersion != "V0074" {
		t.Errorf("versões do motor = %q/%q", result.AppVersion, result.DBVersion)
	}
	if result.Cache {
		t.Error("primeira chamada não deve ser cache")
	}
	sum := sha256.Sum256(payload)
	if result.RequestSha256 != hex.EncodeToString(sum[:]) {
		t.Errorf("requestSha256 = %s", result.RequestSha256)
	}

	prov := result.Provenance(server.URL)
	if prov.Engine != "calculadora-rtc 1.7.3" {
		t.Errorf("engine = %q", prov.Engine)
	}
	if prov.Endpoint != "/calculadora/regime-geral" {
		t.Errorf("endpoint = %q", prov.Endpoint)
	}
	if prov.RequestSha256 != result.RequestSha256 {
		t.Errorf("procedencia.requestSha256 = %q", prov.RequestSha256)
	}
	if prov.Cache {
		t.Error("procedencia.cache deve ser false na primeira chamada")
	}
}

func TestGetCachedJSONProvesCache(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		io.WriteString(w, `[{"ncm":"22030000"}]`)
	}))
	defer server.Close()

	client := rtc.NewClient(configFor(server.URL, 2*time.Second, time.Minute))
	endpoint := "/calculadora/dados-abertos/ncm/vigentes?data=2026-12-10"

	first, err := client.GetCachedJSON(context.Background(), endpoint)
	if err != nil {
		t.Fatalf("primeira chamada: %v", err)
	}
	second, err := client.GetCachedJSON(context.Background(), endpoint)
	if err != nil {
		t.Fatalf("segunda chamada: %v", err)
	}

	if got := requests.Load(); got != 1 {
		t.Fatalf("requisições HTTP = %d, quer 1 (cache deveria evitar a segunda)", got)
	}
	if first.Cache {
		t.Error("primeira chamada não deve ser cache")
	}
	if !second.Cache {
		t.Error("segunda chamada deve marcar procedencia.cache=true")
	}
	if string(first.Body) != string(second.Body) {
		t.Error("corpo do cache difere do original")
	}
}

func TestGetCachedJSONExpiraTTL(t *testing.T) {
	var requests atomic.Int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.7.3")
		io.WriteString(w, `{}`)
	}))
	defer server.Close()

	client := rtc.NewClient(configFor(server.URL, 2*time.Second, 10*time.Millisecond))
	endpoint := "/calculadora/dados-abertos/ncm/vigentes?data=2026-12-10"

	if _, err := client.GetCachedJSON(context.Background(), endpoint); err != nil {
		t.Fatal(err)
	}
	time.Sleep(25 * time.Millisecond)
	if _, err := client.GetCachedJSON(context.Background(), endpoint); err != nil {
		t.Fatal(err)
	}

	if got := requests.Load(); got != 2 {
		t.Fatalf("requisições HTTP = %d, quer 2 após expirar o TTL", got)
	}
}

func TestUpstreamTimeout(t *testing.T) {
	release := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-time.After(2 * time.Second):
		}
	}))
	defer server.Close()
	defer close(release)

	httpClient := &http.Client{
		Timeout:   20 * time.Millisecond,
		Transport: &http.Transport{DisableKeepAlives: true},
	}
	client := rtc.NewClientWithHTTP(configFor(server.URL, 20*time.Millisecond, time.Minute), httpClient)

	_, err := client.GetJSON(context.Background(), "/calculadora/dados-abertos/versao")
	var rtcErr *rtc.Error
	if !errors.As(err, &rtcErr) {
		t.Fatalf("erro = %v, quer *rtc.Error", err)
	}
	if rtcErr.Codigo != rtc.CodeUpstreamTimeout {
		t.Fatalf("codigo = %s, quer %s", rtcErr.Codigo, rtc.CodeUpstreamTimeout)
	}
}

func TestUpstreamTimeoutNoGoroutineLeak(t *testing.T) {
	defer goleak.VerifyNone(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	defer server.Close()

	httpClient := &http.Client{
		Timeout:   20 * time.Millisecond,
		Transport: &http.Transport{DisableKeepAlives: true},
	}
	client := rtc.NewClientWithHTTP(configFor(server.URL, 20*time.Millisecond, time.Minute), httpClient)
	if _, err := client.GetJSON(context.Background(), "/calculadora/dados-abertos/versao"); err == nil {
		t.Fatal("esperava timeout")
	}
	client.CloseIdleConnections()
}

func TestUpstreamHTTP5xx(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, "upstream em manutenção")
	}))
	defer server.Close()

	client := rtc.NewClient(configFor(server.URL, 2*time.Second, time.Minute))
	_, err := client.PostJSON(context.Background(), "/calculadora/regime-geral", json.RawMessage(`{}`))

	var rtcErr *rtc.Error
	if !errors.As(err, &rtcErr) {
		t.Fatalf("erro = %v, quer *rtc.Error", err)
	}
	if rtcErr.Codigo != "UPSTREAM_HTTP_503" {
		t.Fatalf("codigo = %s, quer UPSTREAM_HTTP_503", rtcErr.Codigo)
	}
}

func TestUpstreamInvalidJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, "isto não é json")
	}))
	defer server.Close()

	client := rtc.NewClient(configFor(server.URL, 2*time.Second, time.Minute))
	_, err := client.GetJSON(context.Background(), "/calculadora/dados-abertos/versao")

	var rtcErr *rtc.Error
	if !errors.As(err, &rtcErr) {
		t.Fatalf("erro = %v, quer *rtc.Error", err)
	}
	if rtcErr.Codigo != rtc.CodeUpstreamUnavailable {
		t.Fatalf("codigo = %s, quer %s", rtcErr.Codigo, rtc.CodeUpstreamUnavailable)
	}
}

func TestUpstreamUnavailable(t *testing.T) {
	client := rtc.NewClient(configFor("http://127.0.0.1:1", 500*time.Millisecond, time.Minute))
	_, err := client.GetJSON(context.Background(), "/calculadora/dados-abertos/versao")

	var rtcErr *rtc.Error
	if !errors.As(err, &rtcErr) {
		t.Fatalf("erro = %v, quer *rtc.Error", err)
	}
	if rtcErr.Codigo != rtc.CodeUpstreamUnavailable {
		t.Fatalf("codigo = %s, quer %s", rtcErr.Codigo, rtc.CodeUpstreamUnavailable)
	}
}

func TestPostJSONRejectsInvalidPayload(t *testing.T) {
	client := rtc.NewClient(configFor("http://127.0.0.1:1", time.Second, time.Minute))
	_, err := client.PostJSON(context.Background(), "/calculadora/regime-geral", json.RawMessage(`{invalido`))

	var rtcErr *rtc.Error
	if !errors.As(err, &rtcErr) {
		t.Fatalf("erro = %v, quer *rtc.Error", err)
	}
	if rtcErr.Codigo != rtc.CodeEntradaInvalida {
		t.Fatalf("codigo = %s, quer %s", rtcErr.Codigo, rtc.CodeEntradaInvalida)
	}
}

func TestVersaoDoMotorVemDoEndpointQuandoHeaderAusente(t *testing.T) {
	var versaoRequests atomic.Int64

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/calculadora/dados-abertos/versao" {
			versaoRequests.Add(1)
			io.WriteString(w, `{"versaoApp":"1.7.3","versaoDb":"V0074"}`)
			return
		}
		// Endpoint de validação, por exemplo, não publica X-CALC-APP-VERSION.
		io.WriteString(w, `{"ok":true}`)
	}))
	defer server.Close()

	client := rtc.NewClient(configFor(server.URL, 2*time.Second, time.Minute))

	first, err := client.PostRaw(context.Background(), "/calculadora/xml/validate?tipo=nfe", []byte("<xml/>"), "application/xml", "application/json")
	if err != nil {
		t.Fatalf("PostRaw: %v", err)
	}
	if first.AppVersion != "1.7.3" || first.DBVersion != "V0074" {
		t.Fatalf("versão = %q/%q, quer 1.7.3/V0074", first.AppVersion, first.DBVersion)
	}
	if proc := first.Provenance(server.URL); proc.Engine != "calculadora-rtc 1.7.3" {
		t.Errorf("procedencia.engine = %q", proc.Engine)
	}

	// Segunda chamada não deve consultar o endpoint de versão de novo.
	if _, err := client.PostRaw(context.Background(), "/calculadora/xml/validate?tipo=nfe", []byte("<xml/>"), "application/xml", "application/json"); err != nil {
		t.Fatalf("PostRaw 2: %v", err)
	}
	if got := versaoRequests.Load(); got != 1 {
		t.Errorf("consultas de versão = %d, quer 1 (cache)", got)
	}
}

package simples_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/simples"
)

func TestConfigFromEnvEMetadados(t *testing.T) {
	t.Setenv("SIMPLES_API_URL", "http://exemplo.local/api/")
	t.Setenv("SIMPLES_TIMEOUT", "5s")
	cfg := simples.ConfigFromEnv()
	if cfg.BaseURL != "http://exemplo.local/api" {
		t.Errorf("BaseURL = %q", cfg.BaseURL)
	}
	if cfg.Timeout != 5*time.Second {
		t.Errorf("Timeout = %v", cfg.Timeout)
	}

	t.Setenv("SIMPLES_API_URL", "")
	t.Setenv("SIMPLES_TIMEOUT", "invalido")
	cfg = simples.ConfigFromEnv()
	if cfg.BaseURL != "http://127.0.0.1:8082/api" {
		t.Errorf("BaseURL default = %q", cfg.BaseURL)
	}
	if cfg.Timeout != 30*time.Second {
		t.Errorf("Timeout default = %v", cfg.Timeout)
	}

	p := simples.New(cfg, nil)
	if p.ID() != "simples" {
		t.Errorf("ID = %q", p.ID())
	}
	if !strings.Contains(p.Title(), "Simples Nacional") {
		t.Errorf("Title = %q", p.Title())
	}
	if p.BaseURL() != cfg.BaseURL {
		t.Errorf("BaseURL = %q", p.BaseURL())
	}
	if !p.Configured() {
		t.Error("Configured = false")
	}
	if !strings.Contains(simples.EngineLabel(""), "desconhecida") {
		t.Errorf("EngineLabel vazio = %q", simples.EngineLabel(""))
	}
	if simples.EngineLabel("1.0.2") != "calculadora-rtc-simples-nacional 1.0.2" {
		t.Errorf("EngineLabel = %q", simples.EngineLabel("1.0.2"))
	}

	tools := p.Tools()
	if len(tools) != 6 {
		t.Fatalf("tools = %d, quer 6", len(tools))
	}
	for _, tool := range tools {
		if tool.Name == "" || tool.Description == "" || len(tool.InputSchema) == 0 || tool.Handler == nil {
			t.Errorf("tool incompleta: %+v", tool)
		}
	}
}

func TestHandlersDoSimples(t *testing.T) {
	var (
		mu      sync.Mutex
		pedidos []string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		pedidos = append(pedidos, r.URL.RequestURI())
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.0.2")
		if strings.HasSuffix(r.URL.Path, "/versao") {
			io.WriteString(w, `{"versaoApp":"1.0.2"}`)
			return
		}
		io.WriteString(w, `{"resultado":"ok"}`)
	}))
	defer server.Close()

	p := simples.New(simples.Config{BaseURL: server.URL, Timeout: time.Second}, nil)
	handlers := map[string]func(context.Context, json.RawMessage) (any, error){}
	for _, tool := range p.Tools() {
		handlers[tool.Name] = tool.Handler
	}

	okCalls := []struct {
		tool string
		args string
		want string
	}{
		{"simples_calcular_observabilidade", `{"payload":{"data":"2027-03-15","tpDoc":"55"}}`, "/calculadora/observabilidade/simples-nacional"},
		{"simples_calcular_nao_assistido", `{"payload":{"data":"2027-03-15","tpDoc":"91"}}`, "/calculadora/observabilidade/simples-nacional/nao-assistido"},
		{"simples_explicar_erro", `{"codigo":"VSN-001"}`, "/calculadora/observabilidade/simples-nacional/erros?codigo=VSN-001"},
		{"simples_atividades", `{"data":"2027-03-15","anexos":["I","III"],"tpDoc":"55","cClassTrib":"000001"}`, "/calculadora/simples-nacional/atividades?"},
		{"simples_atividade", `{"codigo":"09","data":"2027-03-15","tpDoc":"91","cClassTrib":"000001"}`, "/calculadora/simples-nacional/atividades/09?"},
		{"simples_versao", `{}`, "/versao"},
	}
	for _, call := range okCalls {
		handler := handlers[call.tool]
		if handler == nil {
			t.Fatalf("handler ausente para %s", call.tool)
		}
		if _, err := handler(context.Background(), json.RawMessage(call.args)); err != nil {
			t.Errorf("%s falhou: %v", call.tool, err)
		}
	}

	mu.Lock()
	if len(pedidos) != len(okCalls) {
		t.Fatalf("pedidos = %d, quer %d: %v", len(pedidos), len(okCalls), pedidos)
	}
	for i, call := range okCalls {
		if !strings.HasPrefix(pedidos[i], call.want) {
			t.Errorf("%s pediu %q, quer prefixo %q", call.tool, pedidos[i], call.want)
		}
	}
	mu.Unlock()

	mustFail := []struct {
		tool string
		args string
	}{
		{"simples_calcular_observabilidade", `{"payload":null}`},
		{"simples_calcular_observabilidade", `{"payload":`},
		{"simples_calcular_observabilidade", `{"payload":"texto"}`},
		{"simples_calcular_nao_assistido", `{"payload":[]}`},
		{"simples_explicar_erro", `{}`},
		{"simples_atividades", `{}`},
		{"simples_atividade", `{"codigo":"09"}`},
		{"simples_atividade", `{"data":"2027-03-15"}`},
		{"simples_atividades", `{`},
	}
	for _, call := range mustFail {
		if _, err := handlers[call.tool](context.Background(), json.RawMessage(call.args)); err == nil {
			t.Errorf("%s(%s) deveria falhar", call.tool, call.args)
		}
	}
}

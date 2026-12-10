package simples_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/simples"
)

func TestCalcularAceitaEnvelopeEEOperacaoPlana(t *testing.T) {
	var (
		mu     sync.Mutex
		bodies []string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(body))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-CALC-APP-VERSION", "1.0.2")
		io.WriteString(w, `{"objetos":[],"total":{}}`)
	}))
	defer server.Close()

	p := simples.New(simples.Config{BaseURL: server.URL, Timeout: time.Second}, nil)
	var handler func(context.Context, json.RawMessage) (any, error)
	for _, tool := range p.Tools() {
		if tool.Name == "simples_calcular_observabilidade" {
			handler = tool.Handler
		}
	}
	if handler == nil {
		t.Fatal("tool simples_calcular_observabilidade ausente")
	}

	operacao := `{"data":"2027-03-15","tpDoc":"55","CRT":"1","itens":[]}`
	for _, args := range []json.RawMessage{
		json.RawMessage(`{"payload":` + operacao + `}`),
		json.RawMessage(operacao),
	} {
		if _, err := handler(context.Background(), args); err != nil {
			t.Fatalf("handler(%s): %v", args, err)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 2 {
		t.Fatalf("corpos = %d, quer 2", len(bodies))
	}
	if bodies[0] != operacao || bodies[1] != operacao {
		t.Fatalf("upstream recebeu %q e %q", bodies[0], bodies[1])
	}
}

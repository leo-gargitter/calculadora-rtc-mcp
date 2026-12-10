//go:build integration

package simples_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/simples"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

func TestReferenciaSimplesObservabilidade(t *testing.T) {
	cfg := simples.ConfigFromEnv()
	p := simples.New(cfg, nil)

	payloadPath := filepath.Join("..", "..", "..", "testdata", "operacao-simples.json")
	payload, err := os.ReadFile(payloadPath)
	if err != nil {
		t.Fatalf("ler payload de referência: %v", err)
	}

	var tool *struct {
		Handler func(ctx context.Context, args json.RawMessage) (any, error)
	}
	for _, candidata := range p.Tools() {
		if candidata.Name == "simples_calcular_observabilidade" {
			tool = &struct {
				Handler func(ctx context.Context, args json.RawMessage) (any, error)
			}{Handler: candidata.Handler}
			break
		}
	}
	if tool == nil {
		t.Fatal("tool simples_calcular_observabilidade ausente")
	}

	args, err := json.Marshal(map[string]json.RawMessage{"payload": payload})
	if err != nil {
		t.Fatal(err)
	}

	out, err := tool.Handler(context.Background(), args)
	if err != nil {
		var rtcErr *rtcclient.Error
		if errors.As(err, &rtcErr) && (rtcErr.Codigo == rtcclient.CodeUpstreamUnavailable || rtcErr.Codigo == rtcclient.CodeUpstreamTimeout) {
			t.Skipf("upstream não respondeu em %s: %v", cfg.BaseURL, err)
		}
		t.Fatalf("chamar observabilidade do Simples: %v", err)
	}

	body, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}

	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var envelope struct {
		Resultado   map[string]any `json:"resultado"`
		Procedencia struct {
			Engine   string `json:"engine"`
			Endpoint string `json:"endpoint"`
		} `json:"procedencia"`
	}
	if err := decoder.Decode(&envelope); err != nil {
		t.Fatalf("envelope inválido: %v (%s)", err, body)
	}

	if !strings.HasPrefix(envelope.Procedencia.Engine, "calculadora-rtc-simples-nacional") {
		t.Errorf("procedencia.engine = %q", envelope.Procedencia.Engine)
	}
	if envelope.Procedencia.Endpoint != "/calculadora/observabilidade/simples-nacional" {
		t.Errorf("procedencia.endpoint = %q", envelope.Procedencia.Endpoint)
	}

	objetos, ok := envelope.Resultado["objetos"].([]any)
	if !ok || len(objetos) == 0 {
		t.Fatalf("resposta sem objetos: %v", envelope.Resultado["objetos"])
	}
	item, ok := objetos[0].(map[string]any)
	if !ok {
		t.Fatalf("objeto 1 não é mapa: %v", objetos[0])
	}
	igual(t, item, "estadoItem", "CALCULADO")

	tribCalc, ok := item["tribCalc"].(map[string]any)
	if !ok {
		t.Fatalf("tribCalc ausente: %v", item)
	}
	igual(t, tribCalc, "vBC", "100.00")
	igual(t, tribCalc, "vIBSSN", "0.10")
	igual(t, tribCalc, "vCBSSN", "0.90")
	igual(t, tribCalc, "totalItem", "1.00")

	total, ok := envelope.Resultado["total"].(map[string]any)
	if !ok {
		t.Fatalf("total ausente: %v", envelope.Resultado)
	}
	igual(t, total, "vIBSSNtot", "0.10")
	igual(t, total, "vCBSSNtot", "0.90")
	igual(t, total, "totalTributos", "1.00")
}

func igual(t *testing.T, origem map[string]any, chave, esperado string) {
	t.Helper()
	valor, ok := origem[chave]
	if !ok {
		t.Fatalf("campo %q ausente em %v", chave, origem)
	}
	if fmt.Sprint(valor) != esperado {
		t.Errorf("%s = %v, quer %q", chave, valor, esperado)
	}
}

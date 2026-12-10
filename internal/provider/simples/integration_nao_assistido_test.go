//go:build integration

package simples_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/simples"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

// TestReferenciaSimplesNaoAssistido cobre o cálculo não assistido: as alíquotas
// efetivas vêm na entrada (aliquotasEfetivas), não do motor.
func TestReferenciaSimplesNaoAssistido(t *testing.T) {
	cfg := simples.ConfigFromEnv()
	p := simples.New(cfg, nil)

	payload, err := os.ReadFile(filepath.Join("testdata", "nao-assistido.json"))
	if err != nil {
		t.Fatalf("ler payload: %v", err)
	}
	var entrada map[string]any
	if err := json.Unmarshal(payload, &entrada); err != nil {
		t.Fatalf("payload inválido: %v", err)
	}

	var handler func(context.Context, json.RawMessage) (any, error)
	for _, cand := range p.Tools() {
		if cand.Name == "simples_calcular_nao_assistido" {
			handler = cand.Handler
			break
		}
	}
	if handler == nil {
		t.Fatal("tool simples_calcular_nao_assistido ausente")
	}

	args, err := json.Marshal(map[string]any{"payload": entrada})
	if err != nil {
		t.Fatal(err)
	}
	out, err := handler(context.Background(), args)
	if err != nil {
		var rtcErr *rtcclient.Error
		if errors.As(err, &rtcErr) && (rtcErr.Codigo == rtcclient.CodeUpstreamUnavailable || rtcErr.Codigo == rtcclient.CodeUpstreamTimeout) {
			t.Skipf("upstream do Simples não respondeu em %s: %v", cfg.BaseURL, err)
		}
		t.Fatalf("chamar não assistido: %v", err)
	}

	body, _ := json.Marshal(out)
	var envelope struct {
		Resultado struct {
			Objetos []struct {
				EstadoItem string `json:"estadoItem"`
				TribCalc   struct {
					VBC    string `json:"vBC"`
					VIBSSN string `json:"vIBSSN"`
					VCBSSN string `json:"vCBSSN"`
				} `json:"tribCalc"`
			} `json:"objetos"`
		} `json:"resultado"`
		Procedencia struct {
			Engine string `json:"engine"`
		} `json:"procedencia"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("envelope inválido: %v", err)
	}
	if len(envelope.Resultado.Objetos) != 1 {
		t.Fatalf("objetos = %d, quer 1", len(envelope.Resultado.Objetos))
	}
	item := envelope.Resultado.Objetos[0]
	if item.EstadoItem != "CALCULADO" {
		t.Fatalf("estadoItem = %q", item.EstadoItem)
	}
	if item.TribCalc.VIBSSN != "0.10" || item.TribCalc.VCBSSN != "0.90" {
		t.Errorf("vIBSSN/vCBSSN = %s/%s, quer 0.10/0.90", item.TribCalc.VIBSSN, item.TribCalc.VCBSSN)
	}
	if envelope.Procedencia.Engine == "" {
		t.Error("procedencia.engine vazia")
	}
}

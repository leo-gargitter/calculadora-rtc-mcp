//go:build integration

package rtc_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider"
	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/catalogo"
	rtcprovider "github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/rtc"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

type chamada struct {
	Handler func(ctx context.Context, args json.RawMessage) (any, error)
}

func acharTool(t *testing.T, nome string) chamada {
	t.Helper()
	p := rtcprovider.New(rtcclient.ConfigFromEnv(), nil)
	catalogoLocal := catalogo.New(catalog.ConfigFromEnv(), nil)
	t.Cleanup(func() { _ = catalogoLocal.Close() })
	registry := provider.NewRegistry(p, catalogoLocal)
	for _, cand := range registry.Tools() {
		if cand.Name == nome {
			return chamada{Handler: cand.Handler}
		}
	}
	t.Fatalf("tool %s ausente", nome)
	return chamada{}
}

func executar(t *testing.T, tool chamada, args map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	out, err := tool.Handler(context.Background(), raw)
	if err != nil {
		var rtcErr *rtcclient.Error
		if errors.As(err, &rtcErr) && (rtcErr.Codigo == rtcclient.CodeUpstreamUnavailable || rtcErr.Codigo == rtcclient.CodeUpstreamTimeout) {
			t.Skipf("upstream não respondeu: %v", err)
		}
		t.Fatalf("chamar tool: %v", err)
	}
	body, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("envelope não é JSON: %v", err)
	}
	return envelope
}

// TestReferenciaXmlGerarEValidar cobre as duas tools de XML contra o motor
// oficial: o XML gerado a partir de uma operação calculada precisa passar na
// validação XSD do próprio motor.
func TestReferenciaXmlGerarEValidar(t *testing.T) {
	entrada, err := os.ReadFile(filepath.Join("testdata", "xml-entrada.json"))
	if err != nil {
		t.Fatalf("ler entrada: %v", err)
	}
	var roc any
	if err := json.Unmarshal(entrada, &roc); err != nil {
		t.Fatalf("entrada inválida: %v", err)
	}

	gerar := acharTool(t, "rtc_xml_gerar")
	envelope := executar(t, gerar, map[string]any{"tipo": "nfe", "payload": roc})

	resultado, ok := envelope["resultado"].(string)
	if !ok || !strings.Contains(resultado, "<infNFe") {
		t.Fatalf("resultado do xml_gerar não parece XML de NF-e: %v", envelope["resultado"])
	}
	procedencia, _ := envelope["procedencia"].(map[string]any)
	if engine, _ := procedencia["engine"].(string); !strings.HasPrefix(engine, "calculadora-rtc") {
		t.Errorf("procedencia.engine = %q", engine)
	}

	validar := acharTool(t, "rtc_xml_validar")
	envelopeValidacao := executar(t, validar, map[string]any{"tipo": "nfe", "subtipo": "grupo", "xml": resultado})
	if valido, _ := envelopeValidacao["resultado"].(bool); !valido {
		t.Fatalf("XML gerado não validou: %v", envelopeValidacao["resultado"])
	}
}

// TestReferenciaBaseCalculo cobre a base de cálculo unificada.
func TestReferenciaBaseCalculo(t *testing.T) {
	entrada, err := os.ReadFile(filepath.Join("testdata", "base-calculo.json"))
	if err != nil {
		t.Fatalf("ler entrada: %v", err)
	}
	var payload any
	if err := json.Unmarshal(entrada, &payload); err != nil {
		t.Fatalf("entrada inválida: %v", err)
	}

	tool := acharTool(t, "rtc_base_calculo")
	envelope := executar(t, tool, map[string]any{"documento": "nfe", "payload": payload})

	resultado, ok := envelope["resultado"].(map[string]any)
	if !ok {
		t.Fatalf("resultado não é objeto: %T", envelope["resultado"])
	}
	if base, _ := resultado["baseRG"].(float64); base != 100 {
		t.Errorf("baseRG = %v, quer 100", resultado["baseRG"])
	}
}

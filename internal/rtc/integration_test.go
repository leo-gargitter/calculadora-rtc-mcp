//go:build integration

package rtc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

func TestReferenciaExemplosOficiais(t *testing.T) {
	cfg := rtc.ConfigFromEnv()
	client := rtc.NewClient(cfg)

	payloadPath := filepath.Join("..", "..", "testdata", "operacao-exemplo.json")
	payload, err := os.ReadFile(payloadPath)
	if err != nil {
		t.Fatalf("ler payload de referência: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
	defer cancel()

	result, err := client.PostJSON(ctx, "/calculadora/observabilidade/regime-geral", payload)
	if err != nil {
		var rtcErr *rtc.Error
		if errors.As(err, &rtcErr) && (rtcErr.Codigo == rtc.CodeUpstreamUnavailable || rtcErr.Codigo == rtc.CodeUpstreamTimeout) {
			t.Skipf("upstream não respondeu em %s: %v", cfg.BaseURL, err)
		}
		t.Fatalf("POST observabilidade: %v", err)
	}

	root := decodificar(t, result.Body)

	item3 := encontrarItem(t, root, "3")
	tribCalc3 := mapa(t, item3, "tribCalc")
	ibscbs := mapa(t, tribCalc3, "IBSCBS")
	g := mapa(t, ibscbs, "gIBSCBS")
	igual(t, g, "vBC", "1200.00")
	igual(t, mapa(t, g, "gIBSUF"), "vIBSUF", "0.24")
	igual(t, mapa(t, g, "gIBSMun"), "vIBSMun", "0.24")
	igual(t, g, "vIBS", "0.48")
	igual(t, mapa(t, g, "gCBS"), "vCBS", "42.24")

	item4 := encontrarItem(t, root, "4")
	igual(t, item4, "estadoItem", "INCONSISTENCIA_ENTRADA")
	erros, ok := item4["erros"].([]any)
	if !ok || len(erros) == 0 {
		t.Fatalf("item 4 sem erros: %v", item4["erros"])
	}
	primeiroErro, ok := erros[0].(map[string]any)
	if !ok {
		t.Fatalf("erro[0] não é objeto: %v", erros[0])
	}
	igual(t, primeiroErro, "code", "REG-011")

	total := mapa(t, mapa(t, root, "total"), "tribCalc")
	igual(t, mapa(t, total, "ISTot"), "vIS", "15.00")
	ibscbsTot := mapa(t, total, "IBSCBSTot")
	igual(t, ibscbsTot, "vBCIBSCBS", "1465.00")
	igual(t, mapa(t, ibscbsTot, "gIBS"), "vIBS", "0.64")
	igual(t, mapa(t, ibscbsTot, "gCBS"), "vCBS", "56.76")
}

func decodificar(t *testing.T, body []byte) map[string]any {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var root map[string]any
	if err := decoder.Decode(&root); err != nil {
		t.Fatalf("resposta do upstream não é JSON: %v", err)
	}
	return root
}

func encontrarItem(t *testing.T, root map[string]any, numero string) map[string]any {
	t.Helper()
	objetos, ok := root["objetos"].([]any)
	if !ok {
		t.Fatalf("resposta sem 'objetos': %v", root)
	}
	for _, objeto := range objetos {
		item, ok := objeto.(map[string]any)
		if !ok {
			continue
		}
		if fmt.Sprint(item["nObj"]) == numero {
			return item
		}
	}
	t.Fatalf("item %s não encontrado", numero)
	return nil
}

func mapa(t *testing.T, origem map[string]any, chave string) map[string]any {
	t.Helper()
	valor, ok := origem[chave].(map[string]any)
	if !ok {
		t.Fatalf("%q não é objeto: %v", chave, origem[chave])
	}
	return valor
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

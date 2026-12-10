package catalogo_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog"
	catalogoprovider "github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/catalogo"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

func TestProviderTemCincoTools(t *testing.T) {
	p := catalogoprovider.New(catalog.Config{Path: filepath.Join(t.TempDir(), "ausente.db")}, nil)
	tools := p.Tools()
	if len(tools) != 5 {
		t.Fatalf("tools = %d, quer 5", len(tools))
	}
	esperadas := map[string]bool{
		"rtc_buscar":               false,
		"rtc_classificar_operacao": false,
		"rtc_aliquotas":            false,
		"rtc_schema_operacao":      false,
		"rtc_validar_operacao":     false,
	}
	for _, tool := range tools {
		if _, ok := esperadas[tool.Name]; !ok {
			t.Errorf("tool inesperada: %s", tool.Name)
			continue
		}
		esperadas[tool.Name] = true
		var schema map[string]any
		if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
			t.Errorf("%s schema inválido: %v", tool.Name, err)
		}
		if schema["type"] != "object" {
			t.Errorf("%s schema.type = %v", tool.Name, schema["type"])
		}
	}
	for nome, achada := range esperadas {
		if !achada {
			t.Errorf("tool %s ausente", nome)
		}
	}
}

func TestCatalogoIndisponivelNaoAfetaContrato(t *testing.T) {
	p := catalogoprovider.New(catalog.Config{Path: filepath.Join(t.TempDir(), "ausente.db")}, nil)
	tools := map[string]func(context.Context, json.RawMessage) (any, error){}
	for _, tool := range p.Tools() {
		tools[tool.Name] = tool.Handler
	}

	_, err := tools["rtc_buscar"](context.Background(), json.RawMessage(`{"dominio":"ncm","termo":"cerveja"}`))
	var rtcErr *rtcclient.Error
	if !errors.As(err, &rtcErr) {
		t.Fatalf("erro = %T, quer *rtc.Error", err)
	}
	if rtcErr.Codigo != rtcclient.CodeCatalogoIndisponivel {
		t.Fatalf("codigo = %q", rtcErr.Codigo)
	}

	out, err := tools["rtc_schema_operacao"](context.Background(), json.RawMessage(`{"perfil":"regime-geral"}`))
	if err != nil {
		t.Fatalf("schema deveria funcionar sem banco: %v", err)
	}
	body, _ := json.Marshal(out)
	var envelope struct {
		Procedencia struct {
			Fonte string `json:"fonte"`
		} `json:"procedencia"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Procedencia.Fonte != "catalogo-local" {
		t.Errorf("fonte = %q", envelope.Procedencia.Fonte)
	}

	out, err = tools["rtc_validar_operacao"](context.Background(), json.RawMessage(`{"perfil":"simples-assistido","payload":{}}`))
	if err != nil {
		t.Fatalf("validar deveria funcionar sem banco: %v", err)
	}
	body, _ = json.Marshal(out)
	var validacao struct {
		Valido bool `json:"valido"`
		Erros  []struct {
			Code string `json:"code"`
		} `json:"erros"`
	}
	if err := json.Unmarshal(body, &validacao); err != nil {
		t.Fatal(err)
	}
	if validacao.Valido || len(validacao.Erros) < 4 {
		t.Fatalf("validação vazia inesperada: %s", body)
	}
}

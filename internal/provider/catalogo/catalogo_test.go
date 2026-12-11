package catalogo_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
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

type envelopeBusca struct {
	Itens []struct {
		Codigo string `json:"codigo"`
	} `json:"itens"`
	Procedencia struct {
		Fonte     string `json:"fonte"`
		Origem    string `json:"origem"`
		Caminho   string `json:"caminho"`
		DBVersion string `json:"dbVersion"`
	} `json:"procedencia"`
}

func buscarCerveja(t *testing.T, p *catalogoprovider.Provider) envelopeBusca {
	t.Helper()
	tools := map[string]func(context.Context, json.RawMessage) (any, error){}
	for _, tool := range p.Tools() {
		tools[tool.Name] = tool.Handler
	}
	out, err := tools["rtc_buscar"](context.Background(), json.RawMessage(`{"dominio":"ncm","termo":"cerveja","data":"2026-12-10"}`))
	if err != nil {
		t.Fatalf("rtc_buscar: %v", err)
	}
	body, _ := json.Marshal(out)
	var envelope envelopeBusca
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("resposta inválida: %v (%s)", err, body)
	}
	return envelope
}

// Sem RTC_DB_PATH, a procedência diz origem=embutido, o caminho extraído no
// cache e a versão da base embutida — e a busca responde de verdade.
func TestProcedenciaEmbutidoSemRTCDBPath(t *testing.T) {
	t.Setenv("RTC_DB_PATH", "")
	cacheRoot := t.TempDir()
	p := catalogoprovider.New(catalog.Config{
		UserCacheDir: func() (string, error) { return cacheRoot, nil },
	}, nil)

	t.Cleanup(func() { _ = p.Close() })
	envelope := buscarCerveja(t, p)
	proc := envelope.Procedencia
	if proc.Origem != "embutido" {
		t.Errorf("procedencia.origem = %q, quer embutido", proc.Origem)
	}
	esperado := filepath.Join(cacheRoot, "rtc-mcp", catalog.EmbeddedFileName())
	if proc.Caminho != esperado {
		t.Errorf("procedencia.caminho = %q, quer %q", proc.Caminho, esperado)
	}
	if proc.DBVersion != "V0074" {
		t.Errorf("procedencia.dbVersion = %q, quer V0074", proc.DBVersion)
	}
	if len(envelope.Itens) == 0 || envelope.Itens[0].Codigo != "22030000" {
		t.Errorf("primeiro item = %+v, quer 22030000", envelope.Itens)
	}
}

// Com RTC_DB_PATH (Path explícito), a procedência diz origem=RTC_DB_PATH e o
// caminho do override.
func TestProcedenciaOverrideRTCDBPath(t *testing.T) {
	cacheRoot := t.TempDir()
	extraido, err := catalog.ExtractEmbeddedDB(cacheRoot)
	if err != nil {
		t.Fatalf("extrair banco para override: %v", err)
	}
	p := catalogoprovider.New(catalog.Config{Path: extraido}, nil)

	t.Cleanup(func() { _ = p.Close() })
	envelope := buscarCerveja(t, p)
	proc := envelope.Procedencia
	if proc.Origem != "RTC_DB_PATH" {
		t.Errorf("procedencia.origem = %q, quer RTC_DB_PATH", proc.Origem)
	}
	if proc.Caminho != extraido {
		t.Errorf("procedencia.caminho = %q, quer %q", proc.Caminho, extraido)
	}
	if !strings.HasSuffix(proc.Caminho, ".db") {
		t.Errorf("procedencia.caminho sem sufixo .db: %q", proc.Caminho)
	}
}

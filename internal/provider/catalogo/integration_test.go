//go:build integration

package catalogo_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog"
	catalogoprovider "github.com/leo-gargitter/calculadora-rtc-mcp/internal/provider/catalogo"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

func realProvider(t *testing.T) (*catalogoprovider.Provider, map[string]func(context.Context, json.RawMessage) (any, error)) {
	t.Helper()
	path := strings.TrimSpace(os.Getenv("RTC_DB_PATH"))
	if path == "" {
		t.Skip("RTC_DB_PATH não definido; pulando integração do catálogo")
	}
	if _, err := os.Stat(path); err != nil {
		t.Skipf("RTC_DB_PATH não está acessível: %v", err)
	}
	p := catalogoprovider.New(catalog.Config{Path: path}, nil)
	tools := map[string]func(context.Context, json.RawMessage) (any, error){}
	for _, tool := range p.Tools() {
		tools[tool.Name] = tool.Handler
	}
	return p, tools
}

func chamar(t *testing.T, tools map[string]func(context.Context, json.RawMessage) (any, error), nome string, args map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	out, err := tools[nome](context.Background(), raw)
	if err != nil {
		t.Fatalf("%s: %v", nome, err)
	}
	body, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("%s devolveu JSON inválido: %v (%s)", nome, err, body)
	}
	return envelope
}

func itens(envelope map[string]any) []any {
	lista, _ := envelope["itens"].([]any)
	return lista
}

func TestA2BuscarNCMCerveja(t *testing.T) {
	_, tools := realProvider(t)
	// Aquece o driver e mede o melhor de 5 chamadas para não punir o teste por
	// contenção de CPU quando a suíte completa roda em paralelo.
	var envelope map[string]any
	melhor := time.Hour
	for i := 0; i < 5; i++ {
		inicio := time.Now()
		envelope = chamar(t, tools, "rtc_buscar", map[string]any{"dominio": "ncm", "termo": "cerveja"})
		if d := time.Since(inicio); d < melhor {
			melhor = d
		}
	}
	t.Logf("melhor latência de rtc_buscar{ncm,cerveja}: %v", melhor)

	body, _ := json.Marshal(envelope)
	if len(body) > 8*1024 {
		t.Errorf("payload = %d bytes, quer <= 8 KB", len(body))
	}
	if melhor > 20*time.Millisecond {
		t.Errorf("busca levou %v, quer < 20 ms", melhor)
	}
	codigos := map[string]bool{}
	for _, item := range itens(envelope) {
		m := item.(map[string]any)
		codigos[m["codigo"].(string)] = true
	}
	if !codigos["22030000"] || !codigos["22029100"] {
		t.Fatalf("códigos ausentes: %+v", codigos)
	}
}

func TestA3ClassificarCerveja(t *testing.T) {
	_, tools := realProvider(t)
	envelope := chamar(t, tools, "rtc_classificar_operacao", map[string]any{
		"ncm":       "22030000",
		"descricao": "venda de cerveja",
		"data":      "2027-03-15",
	})
	var achou bool
	for _, item := range itens(envelope) {
		m := item.(map[string]any)
		if m["cst"] == "000" && m["cclassTrib"] != "" {
			achou = true
			if m["tratamento"] == "" || m["tipoAliquota"] == "" {
				t.Errorf("classificação incompleta: %+v", m)
			}
		}
	}
	if !achou {
		t.Fatalf("par cst=000/cclassTrib ausente: %s", envelope)
	}
}

func TestA4BuscarMunicipioPortoAlegre(t *testing.T) {
	_, tools := realProvider(t)
	envelope := chamar(t, tools, "rtc_buscar", map[string]any{"dominio": "municipio", "termo": "Porto Alegre"})
	for _, item := range itens(envelope) {
		if item.(map[string]any)["codigo"] == "4314902" {
			return
		}
	}
	t.Fatalf("4314902 não apareceu: %s", envelope)
}

func TestA5BuscarAtividadeSimples(t *testing.T) {
	_, tools := realProvider(t)
	envelope := chamar(t, tools, "rtc_buscar", map[string]any{
		"dominio": "atividade-simples",
		"termo":   "revenda",
		"data":    "2027-03-15",
	})
	for _, item := range itens(envelope) {
		m := item.(map[string]any)
		if m["codigo"] == "01" {
			extras, _ := m["extras"].(map[string]any)
			if extras["anexoSemFatorR"] == "" || extras["rotuloCurto"] == "" {
				t.Errorf("anexos ausentes: %+v", extras)
			}
			return
		}
	}
	t.Fatalf("atividade 01 não apareceu: %s", envelope)
}

func TestA6AliquotasComEVigencia(t *testing.T) {
	_, tools := realProvider(t)
	em2026 := chamar(t, tools, "rtc_aliquotas", map[string]any{"data": "2026-12-10"})
	uniao, _ := em2026["uniao"].(map[string]any)
	if uniao["disponivel"] != true {
		t.Fatalf("União 2026 indisponível: %+v", uniao)
	}
	aliquotas, _ := uniao["aliquotas"].([]any)
	if len(aliquotas) == 0 {
		t.Fatalf("União 2026 sem alíquotas: %+v", uniao)
	}
	primeira := aliquotas[0].(map[string]any)
	vig, _ := primeira["vigencia"].(map[string]any)
	if vig["inicio"] == "" {
		t.Errorf("vigência ausente: %+v", primeira)
	}

	em2027 := chamar(t, tools, "rtc_aliquotas", map[string]any{"data": "2027-03-15"})
	uniao, _ = em2027["uniao"].(map[string]any)
	if uniao["disponivel"] == true {
		t.Fatalf("União 2027 não deveria ter alíquota: %+v", uniao)
	}
	if lista, _ := uniao["aliquotas"].([]any); len(lista) != 0 {
		t.Fatalf("alíquotas inventadas em 2027: %+v", uniao)
	}
	if lista, _ := uniao["periodosDisponiveis"].([]any); len(lista) == 0 {
		t.Errorf("períodos disponíveis ausentes: %+v", uniao)
	}
}

func TestA7SchemaExemploPassaNaValidacao(t *testing.T) {
	_, tools := realProvider(t)
	envelope := chamar(t, tools, "rtc_schema_operacao", map[string]any{"perfil": "regime-geral"})
	schema, _ := envelope["schema"].(map[string]any)
	required, _ := schema["required"].([]any)
	if len(required) == 0 {
		t.Fatalf("required vazio: %+v", schema)
	}
	exemplo, _ := envelope["exemplo"].(map[string]any)
	if exemplo == nil {
		t.Fatalf("exemplo ausente: %+v", envelope)
	}
	validacao := chamar(t, tools, "rtc_validar_operacao", map[string]any{
		"perfil":  "regime-geral",
		"payload": exemplo,
	})
	if validacao["valido"] != true {
		t.Fatalf("exemplo não validou: %s", validacao)
	}
}

func TestA8ValidarDevolveTodosOsErros(t *testing.T) {
	_, tools := realProvider(t)
	envelope := chamar(t, tools, "rtc_validar_operacao", map[string]any{
		"perfil":  "simples-assistido",
		"payload": map[string]any{},
	})
	if envelope["valido"] == true {
		t.Fatal("payload vazio deveria ser inválido")
	}
	erros, _ := envelope["erros"].([]any)
	if len(erros) < 4 {
		t.Fatalf("erros = %d, quer >= 4: %s", len(erros), envelope)
	}
	for _, erro := range erros {
		m := erro.(map[string]any)
		if !strings.HasPrefix(m["code"].(string), "LOCAL-") || m["pointer"] == "" || m["detail"] == "" {
			t.Errorf("erro fora do formato: %+v", m)
		}
	}
}

func TestA9CatalogoIndisponivelMantemContrato(t *testing.T) {
	path := strings.TrimSpace(os.Getenv("RTC_DB_PATH"))
	if path == "" {
		t.Skip("RTC_DB_PATH não definido")
	}
	p := catalogoprovider.New(catalog.Config{Path: filepath.Join(t.TempDir(), "inexistente.db")}, nil)
	tools := map[string]func(context.Context, json.RawMessage) (any, error){}
	for _, tool := range p.Tools() {
		tools[tool.Name] = tool.Handler
	}
	_, err := tools["rtc_buscar"](context.Background(), json.RawMessage(`{"dominio":"ncm","termo":"cerveja"}`))
	var rtcErr *rtcclient.Error
	if !errors.As(err, &rtcErr) || rtcErr.Codigo != rtcclient.CodeCatalogoIndisponivel {
		t.Fatalf("erro = %v, quer CATALOGO_INDISPONIVEL", err)
	}
	if !strings.Contains(rtcErr.Detalhe, "inexistente.db") || !strings.Contains(rtcErr.Acao, "RTC_DB_PATH") {
		t.Errorf("erro sem caminho/ação: %+v", rtcErr)
	}
	if _, err := tools["rtc_schema_operacao"](context.Background(), json.RawMessage(`{"perfil":"regime-geral"}`)); err != nil {
		t.Fatalf("schema deveria seguir funcionando: %v", err)
	}
}

func TestA10TetoDeResposta(t *testing.T) {
	_, tools := realProvider(t)
	envelope := chamar(t, tools, "rtc_buscar", map[string]any{"dominio": "ncm", "termo": "a"})
	body, _ := json.Marshal(envelope)
	if len(body) > 50*1024 {
		t.Fatalf("resposta = %d bytes, quer <= ~50 KB", len(body))
	}
}

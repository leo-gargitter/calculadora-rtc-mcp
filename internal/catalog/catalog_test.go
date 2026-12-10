package catalog_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

func fixtureDB(t *testing.T) *catalog.DB {
	t.Helper()
	return fixtureDBComArquivos(t, "testdata/fixture.sql")
}

func fixtureDBComArquivos(t *testing.T, arquivos ...string) *catalog.DB {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.db")

	var ddl []byte
	for _, arquivo := range arquivos {
		conteudo, err := os.ReadFile(arquivo)
		if err != nil {
			t.Fatalf("ler %s: %v", arquivo, err)
		}
		ddl = append(ddl, conteudo...)
		ddl = append(ddl, '\n')
	}
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("abrir fixture: %v", err)
	}
	if _, err := conn.Exec(string(ddl)); err != nil {
		conn.Close()
		t.Fatalf("criar fixture: %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("fechar fixture: %v", err)
	}

	db, err := catalog.Open(path)
	if err != nil {
		t.Fatalf("catalog.Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestOpenLeVersaoDaBase(t *testing.T) {
	db := fixtureDB(t)
	if db.Version() != "V0026" {
		t.Fatalf("version = %q, quer V0026", db.Version())
	}
}

func TestBuscarNCMRankingEVigencia(t *testing.T) {
	db := fixtureDB(t)
	result, err := db.Buscar(context.Background(), "ncm", "cerveja", "2027-03-15", 8)
	if err != nil {
		t.Fatalf("Buscar: %v", err)
	}
	if len(result.Itens) < 2 {
		t.Fatalf("itens = %d, quer ao menos 2", len(result.Itens))
	}
	if result.Itens[0].Codigo != "22030000" {
		t.Errorf("primeiro item = %s, quer 22030000 (início da descrição)", result.Itens[0].Codigo)
	}
	codigos := map[string]bool{}
	for _, item := range result.Itens {
		codigos[item.Codigo] = true
		if item.Codigo == "11111111" {
			t.Error("item fora de vigência foi devolvido")
		}
	}
	if !codigos["22029100"] {
		t.Error("22029100 deveria estar entre os primeiros")
	}
}

func TestBuscarMunicipioPortoAlegre(t *testing.T) {
	db := fixtureDB(t)
	result, err := db.Buscar(context.Background(), "municipio", "Porto Alegre", "2026-12-10", 8)
	if err != nil {
		t.Fatalf("Buscar: %v", err)
	}
	var achou bool
	for _, item := range result.Itens {
		if item.Codigo == "4314902" {
			achou = true
			if item.Extras["uf"] != "RS" {
				t.Errorf("extras.uf = %v, quer RS", item.Extras["uf"])
			}
		}
	}
	if !achou {
		t.Fatalf("4314902 não apareceu em %+v", result.Itens)
	}
}

func TestBuscarMunicipioRankingExatoPrimeiro(t *testing.T) {
	db := fixtureDB(t)
	result, err := db.Buscar(context.Background(), "municipio", "Porto Alegre", "2026-12-10", 8)
	if err != nil {
		t.Fatalf("Buscar: %v", err)
	}
	esperado := []string{"4314902", "1718006", "2208551", "5106778"}
	if len(result.Itens) < len(esperado) {
		t.Fatalf("itens = %+v, quer ao menos %d", result.Itens, len(esperado))
	}
	for i, codigo := range esperado {
		if result.Itens[i].Codigo != codigo {
			t.Fatalf("posição %d = %s, quer %s (ranking: %+v)", i, result.Itens[i].Codigo, codigo, result.Itens)
		}
	}
}

func TestBuscarDescricaoSemHTML(t *testing.T) {
	db := fixtureDBComArquivos(t, "testdata/fixture.sql", "testdata/regressao-sanitizacao.sql")
	result, err := db.Buscar(context.Background(), "ncm", "pellets", "2027-03-15", 8)
	if err != nil {
		t.Fatalf("Buscar: %v", err)
	}
	if len(result.Itens) == 0 {
		t.Fatal("nenhum NCM casou com 'pellets'")
	}
	descricao := result.Itens[0].Descricao
	if strings.Contains(descricao, "<") || strings.Contains(descricao, ">") {
		t.Errorf("descrição ainda tem tags HTML: %q", descricao)
	}
	if strings.Contains(descricao, "&amp;") {
		t.Errorf("entidade não decodificada: %q", descricao)
	}
	if !strings.Contains(descricao, "pellets") || !strings.Contains(descricao, "& afins") {
		t.Errorf("descrição sanitizada inesperada: %q", descricao)
	}
	if strings.Contains(descricao, "  ") {
		t.Errorf("espaços não normalizados: %q", descricao)
	}
}

func TestBuscarAtividadeSimplesComAnexos(t *testing.T) {
	db := fixtureDB(t)
	result, err := db.Buscar(context.Background(), "atividade-simples", "revenda", "2027-03-15", 8)
	if err != nil {
		t.Fatalf("Buscar: %v", err)
	}
	if len(result.Itens) == 0 || result.Itens[0].Codigo != "01" {
		t.Fatalf("primeiro item = %+v, quer atividade 01", result.Itens)
	}
	if result.Itens[0].Extras["anexoSemFatorR"] != "I" || result.Itens[0].Extras["rotuloCurto"] != "I" {
		t.Errorf("anexos = %+v", result.Itens[0].Extras)
	}
}

func TestBuscarDicaQuandoNaoCasa(t *testing.T) {
	db := fixtureDB(t)
	result, err := db.Buscar(context.Background(), "ncm", "serviço de hospedagem", "2027-03-15", 8)
	if err != nil {
		t.Fatalf("Buscar: %v", err)
	}
	if len(result.Itens) != 0 {
		t.Fatalf("itens = %+v, quer vazio", result.Itens)
	}
	if !strings.Contains(result.Dica, "nbs") {
		t.Errorf("dica = %q, quer sugestão de nbs", result.Dica)
	}
}

func TestClassificarOperacaoCompleta(t *testing.T) {
	db := fixtureDB(t)
	result, err := db.Classificar(context.Background(), "22030000", "", "venda de cerveja", "2027-03-15")
	if err != nil {
		t.Fatalf("Classificar: %v", err)
	}
	if result.Total == 0 {
		t.Fatal("nenhuma classificação")
	}
	var achouCST000 bool
	for _, item := range result.Itens {
		if item.Descricao == "Situações tributadas integralmente pelo IBS e CBS." {
			t.Error("prefixo mais curto (22) foi usado em vez do mais longo (2203)")
		}
		if item.CST == "000" && item.CClassTrib == "000001" {
			achouCST000 = true
			if item.CSTDescricao != "Tributado com Imposto Seletivo" {
				t.Errorf("cstDescricao = %q", item.CSTDescricao)
			}
			if item.Tratamento == "" || item.TipoAliquota == "" {
				t.Errorf("tratamento/tipoAliquota vazios: %+v", item)
			}
			if !item.PossuiReducao || len(item.Reducoes) == 0 {
				t.Errorf("reduções não vieram: %+v", item)
			}
			if item.Reducoes[0].Sigla != "CBS" || item.Reducoes[0].Percentual != "60.0" {
				t.Errorf("redução = %+v", item.Reducoes[0])
			}
		}
	}
	if !achouCST000 {
		t.Fatalf("par cst=000/cclassTrib=000001 ausente: %+v", result.Itens)
	}
}

func TestAliquotasUniaoComEVigencia(t *testing.T) {
	db := fixtureDB(t)
	em2026, err := db.Aliquotas(context.Background(), "", "", "2026-12-10")
	if err != nil {
		t.Fatalf("Aliquotas 2026: %v", err)
	}
	if !em2026.Uniao.Disponivel || len(em2026.Uniao.Aliquotas) == 0 {
		t.Fatalf("União 2026 sem alíquota: %+v", em2026.Uniao)
	}
	if em2026.Uniao.Aliquotas[0].Vigencia.Inicio != "2026-01-01" {
		t.Errorf("vigencia = %+v", em2026.Uniao.Aliquotas[0].Vigencia)
	}

	em2027, err := db.Aliquotas(context.Background(), "", "", "2027-03-15")
	if err != nil {
		t.Fatalf("Aliquotas 2027: %v", err)
	}
	if em2027.Uniao.Disponivel {
		t.Fatalf("União 2027 não deveria ter referência: %+v", em2027.Uniao)
	}
	if len(em2027.Uniao.Aliquotas) != 0 {
		t.Errorf("alíquotas inventadas em 2027: %+v", em2027.Uniao.Aliquotas)
	}
	if len(em2027.Uniao.PeriodosDisponiveis) == 0 {
		t.Error("deveria informar os períodos disponíveis")
	}
}

func TestAliquotasDoEnte(t *testing.T) {
	db := fixtureDB(t)
	result, err := db.Aliquotas(context.Background(), "RS", "4314902", "2026-12-10")
	if err != nil {
		t.Fatalf("Aliquotas: %v", err)
	}
	if result.Ente == nil || result.Ente.Codigo != "4314902" {
		t.Fatalf("ente = %+v", result.Ente)
	}
	if !result.Ente.Disponivel || len(result.Ente.Aliquotas) == 0 {
		t.Errorf("alíquotas do município ausentes: %+v", result.Ente)
	}
}

func TestBuscaRespeitaTetoDeTamanho(t *testing.T) {
	db := fixtureDB(t)
	result, err := db.Buscar(context.Background(), "ncm", "a", "2027-03-15", catalog.DefaultLimite)
	if err != nil {
		t.Fatalf("Buscar: %v", err)
	}
	body, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if len(body) > 50*1024 {
		t.Fatalf("resposta = %d bytes, quer <= 50 KB", len(body))
	}
}

func TestCatalogoIndisponivelTemCaminhoEAcao(t *testing.T) {
	_, err := catalog.Open(filepath.Join(t.TempDir(), "nao-existe.db"))
	if err == nil {
		t.Fatal("esperava erro")
	}
	var rtcErr *rtcclient.Error
	if !errors.As(err, &rtcErr) {
		t.Fatalf("erro = %T, quer *rtc.Error", err)
	}
	if rtcErr.Codigo != rtcclient.CodeCatalogoIndisponivel {
		t.Errorf("codigo = %q", rtcErr.Codigo)
	}
	if !strings.Contains(rtcErr.Detalhe, "nao-existe.db") {
		t.Errorf("detalhe sem caminho: %s", rtcErr.Detalhe)
	}
	if !strings.Contains(rtcErr.Acao, "RTC_DB_PATH") || !strings.Contains(rtcErr.Acao, "embutido") {
		t.Errorf("acao sem instrução de override/embutido: %s", rtcErr.Acao)
	}
}

package catalog_test

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog"
)

// abrirEmbutidoBusca abre o banco embutido real (V0074) com cache temporário,
// como os testes de busca sobre dados oficiais da SPEC 0004.
func abrirEmbutidoBusca(t *testing.T) *catalog.DB {
	t.Helper()
	cacheRoot := t.TempDir()
	db, err := catalog.OpenConfig(catalog.Config{
		UserCacheDir: func() (string, error) { return cacheRoot, nil },
	})
	if err != nil {
		t.Fatalf("OpenConfig embutido: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func indiceDoCodigo(itens []catalog.Item, codigo string) int {
	for i, item := range itens {
		if item.Codigo == codigo {
			return i
		}
	}
	return -1
}

// Sem acento no termo, a busca acha a folha 09012100: a descrição oficial
// dela é só o fragmento "-- Não descafeinado"; quem casa é o heading pai
// 09012 ("- Café torrado:"), e a folha é devolvida como folha dele.
func TestBuscaSemAcento(t *testing.T) {
	db := abrirEmbutidoBusca(t)

	result, err := db.Buscar(context.Background(), "ncm", "cafe torrado", "2026-12-11", 8)
	if err != nil {
		t.Fatalf("Buscar: %v", err)
	}
	i := indiceDoCodigo(result.Itens, "09012100")
	if i < 0 {
		t.Fatalf("'cafe torrado' não achou 09012100: %+v", result.Itens)
	}
	if folha := result.Itens[i].FolhaDaPosicao; folha != "09012" {
		t.Errorf("09012100.folhaDaPosicao = %q, quer 09012", folha)
	}

	// Maiúsculas, acento e espaços repetidos no termo equivalem ao mesmo texto.
	result2, err := db.Buscar(context.Background(), "ncm", "  CAFÉ   Torrado ", "2026-12-11", 8)
	if err != nil {
		t.Fatalf("Buscar com acento/maiúsculas: %v", err)
	}
	if indiceDoCodigo(result2.Itens, "09012100") < 0 {
		t.Fatalf("'CAFÉ Torrado' não achou 09012100: %+v", result2.Itens)
	}
}

func TestPosicaoDevolveFolhas(t *testing.T) {
	db := abrirEmbutidoBusca(t)

	result, err := db.Buscar(context.Background(), "ncm", "09012", "2026-12-11", 8)
	if err != nil {
		t.Fatalf("Buscar: %v", err)
	}
	if len(result.Itens) == 0 || result.Itens[0].Codigo != "09012" {
		t.Fatalf("primeiro item = %+v, quer a posição 09012", result.Itens)
	}
	if result.Itens[0].FolhaDaPosicao != "" {
		t.Errorf("a própria posição não deveria ter folhaDaPosicao: %q", result.Itens[0].FolhaDaPosicao)
	}
	for _, folha := range []string{"09012100", "09012200"} {
		i := indiceDoCodigo(result.Itens, folha)
		if i < 0 {
			t.Fatalf("posição 09012 não devolveu a folha %s: %+v", folha, result.Itens)
		}
		if got := result.Itens[i].FolhaDaPosicao; got != "09012" {
			t.Errorf("%s.folhaDaPosicao = %q, quer 09012", folha, got)
		}
	}

	body, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"folhaDaPosicao":"09012"`) {
		t.Errorf("JSON sem o campo folhaDaPosicao: %s", body)
	}

	// O limite continua valendo com a expansão das folhas.
	limitada, err := db.Buscar(context.Background(), "ncm", "09012", "2026-12-11", 1)
	if err != nil {
		t.Fatalf("Buscar com limite 1: %v", err)
	}
	if len(limitada.Itens) != 1 {
		t.Errorf("limite 1 devolveu %d itens, quer 1", len(limitada.Itens))
	}
}

func TestRankingPrefixo(t *testing.T) {
	db := fixtureDB(t)

	// Código exato vem primeiro.
	result, err := db.Buscar(context.Background(), "ncm", "22030000", "2027-03-15", 8)
	if err != nil {
		t.Fatalf("Buscar: %v", err)
	}
	if len(result.Itens) == 0 || result.Itens[0].Codigo != "22030000" {
		t.Fatalf("primeiro item = %+v, quer o código exato 22030000", result.Itens)
	}

	// Prefixo de código: acima de início/contém da descrição; empate no
	// mesmo nível resolvido pelo código crescente (22029100 < 22030000).
	result, err = db.Buscar(context.Background(), "ncm", "220", "2027-03-15", 8)
	if err != nil {
		t.Fatalf("Buscar prefixo: %v", err)
	}
	if len(result.Itens) < 2 || result.Itens[0].Codigo != "22029100" || result.Itens[1].Codigo != "22030000" {
		t.Fatalf("prefixo 220 = %+v, quer [22029100 22030000]", result.Itens)
	}
}

// 100 buscas no índice quente (já construído), p95 abaixo de 5 ms —
// critério da SPEC 0004.
func TestBuscaLatencia(t *testing.T) {
	if testing.Short() {
		t.Skip("pulando teste de latência em -short")
	}
	db := abrirEmbutidoBusca(t)

	// Aquecimento: a primeira busca constrói o índice (lazy); o que se
	// mede aqui é a busca sobre o índice já pronto.
	if _, err := db.Buscar(context.Background(), "ncm", "cafe torrado", "2026-12-11", 8); err != nil {
		t.Fatalf("aquecimento: %v", err)
	}

	const buscas = 100
	duracoes := make([]time.Duration, 0, buscas)
	for i := 0; i < buscas; i++ {
		inicio := time.Now()
		result, err := db.Buscar(context.Background(), "ncm", "cafe torrado", "2026-12-11", 8)
		duracoes = append(duracoes, time.Since(inicio))
		if err != nil {
			t.Fatalf("busca %d: %v", i, err)
		}
		if indiceDoCodigo(result.Itens, "09012100") < 0 {
			t.Fatalf("busca %d sem 09012100: %+v", i, result.Itens)
		}
	}
	sort.Slice(duracoes, func(a, b int) bool { return duracoes[a] < duracoes[b] })
	p95 := duracoes[int(0.95*float64(buscas))-1]
	t.Logf("%d buscas: p50=%v p95=%v max=%v", buscas, duracoes[buscas/2], p95, duracoes[buscas-1])
	if p95 >= 5*time.Millisecond {
		t.Fatalf("p95 = %v, quer < 5ms", p95)
	}
}

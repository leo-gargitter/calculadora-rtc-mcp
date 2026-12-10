package catalog_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog"
	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

// hashDoArquivoEmbutido lê o .db versionado no repositório e devolve o
// SHA-256 (hex) calculado aqui, de forma independente do código sob teste.
func hashDoArquivoEmbutido(t *testing.T) string {
	t.Helper()
	conteudo, err := os.ReadFile(filepath.Join("embedded", "calculadora-pro.db"))
	if err != nil {
		t.Fatalf("ler banco embutido do repositório: %v", err)
	}
	sum := sha256.Sum256(conteudo)
	return hex.EncodeToString(sum[:])
}

func TestHashDoArquivoEmbutidoConfereComONome(t *testing.T) {
	hashEsperado := hashDoArquivoEmbutido(t)
	if got := catalog.EmbeddedSHA256(); got != hashEsperado {
		t.Fatalf("EmbeddedSHA256 = %s, quer sha256 do arquivo embutido %s", got, hashEsperado)
	}
	nomeEsperado := "calculadora-pro-" + hashEsperado[:12] + ".db"
	if got := catalog.EmbeddedFileName(); got != nomeEsperado {
		t.Fatalf("EmbeddedFileName = %s, quer %s (12 primeiros chars do sha256)", got, nomeEsperado)
	}
	if len(hashEsperado[:12]) != 12 {
		t.Fatalf("prefixo do hash = %d chars, quer 12", len(hashEsperado[:12]))
	}
}

func TestExtrairEmbutidoCriaArquivoComNomePeloHash(t *testing.T) {
	cacheRoot := t.TempDir()
	dest, err := catalog.ExtractEmbeddedDB(cacheRoot)
	if err != nil {
		t.Fatalf("ExtractEmbeddedDB: %v", err)
	}
	esperado := filepath.Join(cacheRoot, "rtc-mcp", "calculadora-pro-"+catalog.EmbeddedSHA256()[:12]+".db")
	if dest != esperado {
		t.Fatalf("destino = %s, quer %s", dest, esperado)
	}
	infoOrigem, err := os.Stat(filepath.Join("embedded", "calculadora-pro.db"))
	if err != nil {
		t.Fatalf("stat origem: %v", err)
	}
	infoDest, err := os.Stat(dest)
	if err != nil {
		t.Fatalf("arquivo extraído não existe: %v", err)
	}
	if infoDest.Size() != infoOrigem.Size() {
		t.Fatalf("tamanho extraído = %d, quer %d (o do embutido)", infoDest.Size(), infoOrigem.Size())
	}
	conteudo, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("ler extraído: %v", err)
	}
	sum := sha256.Sum256(conteudo)
	if got := hex.EncodeToString(sum[:]); got != catalog.EmbeddedSHA256() {
		t.Fatalf("sha256 do extraído = %s, quer %s", got, catalog.EmbeddedSHA256())
	}
	// Nenhum temporário sobrou no diretório (tmp + rename concluído).
	entradas, err := os.ReadDir(filepath.Dir(dest))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entradas {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("temporário leftover após extração: %s", e.Name())
		}
	}
}

func TestExtrairEmbutidoIdempotenteENaoSobrescreve(t *testing.T) {
	cacheRoot := t.TempDir()
	dest, err := catalog.ExtractEmbeddedDB(cacheRoot)
	if err != nil {
		t.Fatalf("primeira extração: %v", err)
	}
	info1, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	conteudo1, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}

	// Segunda extração: mesmo caminho, mesmo conteúdo, sem reescrever.
	dest2, err := catalog.ExtractEmbeddedDB(cacheRoot)
	if err != nil {
		t.Fatalf("segunda extração: %v", err)
	}
	if dest2 != dest {
		t.Fatalf("segunda extração = %s, quer %s", dest2, dest)
	}
	info2, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !info2.ModTime().Equal(info1.ModTime()) {
		t.Errorf("mtime mudou na segunda extração: %v -> %v (arquivo foi reescrito)", info1.ModTime(), info2.ModTime())
	}
	conteudo2, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(conteudo2) != string(conteudo1) {
		t.Error("conteúdo mudou na segunda extração")
	}

	// Sem sobrescrever: um conteúdo sentinela já presente com o mesmo nome
	// (mesmo hash) é preservado tal qual.
	sentinela := []byte("conteudo-sentinela-nao-sobrescrever")
	if err := os.WriteFile(dest, sentinela, 0o644); err != nil {
		t.Fatal(err)
	}
	dest3, err := catalog.ExtractEmbeddedDB(cacheRoot)
	if err != nil {
		t.Fatalf("extração com sentinela: %v", err)
	}
	if dest3 != dest {
		t.Fatalf("extração com sentinela = %s, quer %s", dest3, dest)
	}
	depois, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(depois) != string(sentinela) {
		t.Fatalf("arquivo existente foi sobrescrito: %q", depois)
	}
}

func TestAbrirEmbutidoEBuscaCerveja(t *testing.T) {
	cacheRoot := t.TempDir()
	cfg := catalog.Config{
		UserCacheDir: func() (string, error) { return cacheRoot, nil },
	}
	db, err := catalog.OpenConfig(cfg)
	if err != nil {
		t.Fatalf("OpenConfig embutido: %v", err)
	}
	defer db.Close()

	if db.Origin() != catalog.OrigemEmbutido || db.Origin() != "embutido" {
		t.Errorf("Origin = %q, quer embutido", db.Origin())
	}
	esperado := filepath.Join(cacheRoot, "rtc-mcp", catalog.EmbeddedFileName())
	if db.Path() != esperado {
		t.Errorf("Path = %s, quer %s", db.Path(), esperado)
	}
	if db.Version() != "V0074" {
		t.Errorf("Version = %q, quer V0074 (VERSAO_BASE_DADO do embutido)", db.Version())
	}

	result, err := db.Buscar(context.Background(), "ncm", "cerveja", "2026-12-10", 8)
	if err != nil {
		t.Fatalf("Buscar no embutido: %v", err)
	}
	var achou bool
	for _, item := range result.Itens {
		if item.Codigo == "22030000" {
			achou = true
		}
	}
	if !achou {
		t.Fatalf("22030000 ausente na busca no embutido: %+v", result.Itens)
	}
}

func TestBuscaSemRTCDBPathUsaEmbutido(t *testing.T) {
	t.Setenv("RTC_DB_PATH", "")
	cacheRoot := t.TempDir()

	cfg := catalog.ConfigFromEnv()
	if cfg.Path != "" {
		t.Fatalf("sem RTC_DB_PATH, ConfigFromEnv.Path = %q, quer vazio (embutido)", cfg.Path)
	}
	// Só o diretório de cache é injetado (temporário); a decisão
	// override-vs-embutido vem de ConfigFromEnv.
	cfg.UserCacheDir = func() (string, error) { return cacheRoot, nil }

	db, err := catalog.OpenConfig(cfg)
	if err != nil {
		t.Fatalf("OpenConfig sem RTC_DB_PATH: %v", err)
	}
	defer db.Close()
	if db.Origin() != "embutido" {
		t.Fatalf("Origin = %q, quer embutido", db.Origin())
	}
	result, err := db.Buscar(context.Background(), "ncm", "cerveja", "2026-12-10", 8)
	if err != nil {
		t.Fatalf("Buscar sem RTC_DB_PATH: %v", err)
	}
	if len(result.Itens) == 0 || result.Itens[0].Codigo != "22030000" {
		t.Fatalf("primeiro item = %+v, quer 22030000", result.Itens)
	}
}

func TestOverrideRTCDBPathValidoUsaOrigemRTCDBPath(t *testing.T) {
	// O caminho extraído serve como arquivo do override: explícito, então a
	// origem é RTC_DB_PATH mesmo com o conteúdo do embutido.
	cacheRoot := t.TempDir()
	extraido, err := catalog.ExtractEmbeddedDB(cacheRoot)
	if err != nil {
		t.Fatalf("extrair para override: %v", err)
	}
	db, err := catalog.OpenConfig(catalog.Config{Path: extraido})
	if err != nil {
		t.Fatalf("OpenConfig com override válido: %v", err)
	}
	defer db.Close()
	if db.Origin() != "RTC_DB_PATH" {
		t.Errorf("Origin = %q, quer RTC_DB_PATH", db.Origin())
	}
	if db.Path() != extraido {
		t.Errorf("Path = %s, quer %s", db.Path(), extraido)
	}
	if db.Version() != "V0074" {
		t.Errorf("Version = %q, quer V0074", db.Version())
	}
}

func TestOverrideRTCDBPathInexistenteErroClaro(t *testing.T) {
	inexistente := filepath.Join(t.TempDir(), "nao-existe-override.db")
	t.Setenv("RTC_DB_PATH", inexistente)

	cfg := catalog.ConfigFromEnv()
	if cfg.Path != inexistente {
		t.Fatalf("ConfigFromEnv.Path = %q, quer %q", cfg.Path, inexistente)
	}
	_, err := catalog.OpenConfig(cfg)
	if err == nil {
		t.Fatal("override inexistente deveria retornar erro")
	}
	var rtcErr *rtcclient.Error
	if !errors.As(err, &rtcErr) {
		t.Fatalf("erro = %T, quer *rtc.Error", err)
	}
	if rtcErr.Codigo != rtcclient.CodeCatalogoIndisponivel {
		t.Errorf("codigo = %q, quer CATALOGO_INDISPONIVEL", rtcErr.Codigo)
	}
	if !strings.Contains(rtcErr.Detalhe, inexistente) {
		t.Errorf("detalhe sem o caminho do override: %s", rtcErr.Detalhe)
	}
	if !strings.Contains(rtcErr.Detalhe, "não encontrado") {
		t.Errorf("detalhe sem causa clara: %s", rtcErr.Detalhe)
	}
	if !strings.Contains(rtcErr.Acao, "RTC_DB_PATH") || !strings.Contains(rtcErr.Acao, "embutido") {
		t.Errorf("acao deveria citar RTC_DB_PATH e o embutido: %s", rtcErr.Acao)
	}
}

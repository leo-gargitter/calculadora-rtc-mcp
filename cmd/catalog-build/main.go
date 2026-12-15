// catalog-build: gera o banco do catálogo (SQLite) aplicando os scripts SQL
// oficiais da RFB em Go puro — sem Java/Maven/Flyway no pipeline.
//
// Uso:
//
//	catalog-build [--sql-dir DIR] [--out ARQUIVO] [--upstream-ref REF]
//
// Sem --upstream-ref nenhum acesso à rede é feito: os scripts vêm de
// --sql-dir (default ./flyway/sql). Com --upstream-ref (branch ou tag),
// clona https://github.com/ReceitaFederal/calculadora-rtc-regime-regular
// em profundidade 1, usa o flyway/sql de lá e grava o SHA do commit em
// meta_build.ref.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	fs := flag.NewFlagSet("catalog-build", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	sqlDir := fs.String("sql-dir", "./flyway/sql", "diretório flyway/sql com criacao/ e manutencao/ (scripts oficiais)")
	out := fs.String("out", "internal/catalog/embedded/calculadora-pro.db", "arquivo do banco gerado")
	upstreamRef := fs.String("upstream-ref", "", "branch ou tag do repositório oficial; clona em profundidade 1 e usa o flyway/sql de lá (ignora --sql-dir; sem rede quando vazio)")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Uso: catalog-build [--sql-dir DIR] [--out ARQUIVO] [--upstream-ref REF]\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "catalog-build: argumentos inesperados: %s\n", strings.Join(fs.Args(), " "))
		fs.Usage()
		return 2
	}

	ctx := context.Background()
	dir, ref := *sqlDir, ""
	var data time.Time
	if *upstreamRef != "" {
		visitouSQLDir := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "sql-dir" {
				visitouSQLDir = true
			}
		})
		if visitouSQLDir {
			fmt.Fprintln(os.Stderr, "catalog-build: aviso: --upstream-ref tem precedência; --sql-dir informado será ignorado")
		}
		tmp, sha, quando, err := cloneUpstream(ctx, *upstreamRef)
		if err != nil {
			fmt.Fprintf(os.Stderr, "catalog-build: %v\n", err)
			return 1
		}
		defer os.RemoveAll(tmp)
		dir, ref, data = filepath.Join(tmp, "flyway", "sql"), sha, quando
	}

	sum, err := buildCatalogComData(ctx, dir, *out, ref, data)
	if err != nil {
		fmt.Fprintf(os.Stderr, "catalog-build: %v\n", err)
		return 1
	}
	printSummary(os.Stdout, sum)
	return 0
}

// cloneUpstream clona o repositório oficial em profundidade 1 (na branch/tag
// ref, ou no HEAD se ref for "HEAD") num diretório temporário e devolve o
// caminho, o SHA e a data do commit clonado (usada como relógio reprodutível).
func cloneUpstream(ctx context.Context, ref string) (string, string, time.Time, error) {
	dir, err := os.MkdirTemp("", "catalog-build-upstream-*")
	if err != nil {
		return "", "", time.Time{}, fmt.Errorf("criando diretório temporário para o clone: %w", err)
	}
	args := []string{"clone", "--depth", "1"}
	if ref != "HEAD" && ref != "head" {
		args = append(args, "--branch", ref)
	}
	args = append(args, upstreamURL, dir)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		_ = os.RemoveAll(dir)
		return "", "", time.Time{}, fmt.Errorf("git clone --depth 1 de %s (ref %q) falhou: %w — confira a rede e o nome da branch/tag", upstreamURL, ref, err)
	}
	saida, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", "", time.Time{}, fmt.Errorf("git rev-parse HEAD em %s: %w", dir, err)
	}
	dataSaida, err := exec.CommandContext(ctx, "git", "-C", dir, "log", "-1", "--format=%ct").Output()
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", "", time.Time{}, fmt.Errorf("git log -1 em %s: %w", dir, err)
	}
	segundos, err := strconv.ParseInt(strings.TrimSpace(string(dataSaida)), 10, 64)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", "", time.Time{}, fmt.Errorf("data do commit upstream inválida %q: %w", strings.TrimSpace(string(dataSaida)), err)
	}
	return dir, strings.TrimSpace(string(saida)), time.Unix(segundos, 0).UTC(), nil
}

func printSummary(w *os.File, s *buildSummary) {
	fmt.Fprintf(w, "banco: %s\n", s.OutPath)
	fmt.Fprintf(w, "origem: %s", metaOrigem)
	if s.Ref != "" {
		fmt.Fprintf(w, " (ref %s)", s.Ref)
	}
	fmt.Fprintf(w, "\n")
	fmt.Fprintf(w, "gerado em: %s\n", s.GeradoEm)
	fmt.Fprintf(w, "scripts executados: %d (última migração: %s)\n", s.Scripts, s.UltimaVersao)
	if s.VersaoBase != "" {
		fmt.Fprintf(w, "versão da base: %s (VRBD_ID=%d, %s) — %s\n", s.VersaoBase, s.VersaoID, s.VersaoData, s.VersaoDescricao)
	} else {
		fmt.Fprintf(w, "versão da base: (VERSAO_BASE_DADO sem linhas)\n")
	}
	fmt.Fprintf(w, "tamanho: %d bytes (%.1f MB)\n", s.TamanhoBytes, float64(s.TamanhoBytes)/1024/1024)
	fmt.Fprintf(w, "tempo: %s\n", s.Duracao.Round(time.Millisecond))
	fmt.Fprintln(w, "linhas:")
	for _, t := range tabelasPrincipais {
		if n, ok := s.Contagens[t]; ok {
			fmt.Fprintf(w, "  %s: %d\n", t, n)
		} else {
			fmt.Fprintf(w, "  %s: (tabela ausente)\n", t)
		}
	}
}

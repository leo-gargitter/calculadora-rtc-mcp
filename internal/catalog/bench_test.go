package catalog_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/leo-gargitter/calculadora-rtc-mcp/internal/catalog"
)

// Os benchmarks do catálogo abrem o banco embutido real
// (embedded/calculadora-pro.db, 15.162 NCMs na V0074), e não a fixture de
// teste: com 4 linhas a busca seria dominada pelo overhead do driver e não
// revelaria custo de varredura/ordenação. O arquivo é versionado, aberto em
// modo somente-leitura e sem rede, então o benchmark é determinístico o
// suficiente para CI. A data é fixa para não depender do relógio.

var (
	sinkBusca       catalog.BuscaResult
	sinkClassificar catalog.ClassificarResult
	sinkAliquotas   catalog.AliquotasResult
)

func benchDB(b *testing.B) *catalog.DB {
	b.Helper()
	path := filepath.Join("embedded", "calculadora-pro.db")
	if _, err := os.Stat(path); err != nil {
		b.Skipf("banco embutido ausente (%s): %v", path, err)
	}
	db, err := catalog.Open(path)
	if err != nil {
		b.Fatalf("catalog.Open(%s): %v", path, err)
	}
	b.Cleanup(func() { _ = db.Close() })
	return db
}

func BenchmarkBuscar(b *testing.B) {
	db := benchDB(b)
	ctx := context.Background()

	casos := []struct {
		nome   string
		termo  string
		data   string
		limite int
	}{
		{"cafe_torrado", "café torrado", "2027-03-15", catalog.DefaultLimite},
		{"cerveja", "cerveja", "2027-03-15", catalog.DefaultLimite},
		// Termo de uma letra: casa a maioria das descrições; devolve só
		// DefaultLimite itens. É o caso que expõe custo de materializar e
		// ordenar antes de truncar (ver RELATORIO_BENCH.md).
		{"a", "a", "2027-03-15", catalog.DefaultLimite},
		{"codigo_exato_09012100", "09012100", "2027-03-15", catalog.DefaultLimite},
	}

	for _, tc := range casos {
		tc := tc
		// Aquecimento: paga caches frios do SQLite/OS fora da medição.
		if _, err := db.Buscar(ctx, catalog.DominioNCM, tc.termo, tc.data, tc.limite); err != nil {
			b.Fatalf("aquecimento Buscar(%q): %v", tc.termo, err)
		}
		b.Run(tc.nome, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				res, err := db.Buscar(ctx, catalog.DominioNCM, tc.termo, tc.data, tc.limite)
				if err != nil {
					b.Fatalf("Buscar(%q): %v", tc.termo, err)
				}
				sinkBusca = res
			}
		})
	}
}

func BenchmarkClassificar(b *testing.B) {
	db := benchDB(b)
	ctx := context.Background()

	casos := []struct {
		nome      string
		ncm       string
		descricao string
	}{
		{"com_descricao", "22030000", "venda de cerveja"},
		{"sem_descricao", "22030000", ""},
	}

	for _, tc := range casos {
		tc := tc
		if _, err := db.Classificar(ctx, tc.ncm, "", tc.descricao, "2027-03-15"); err != nil {
			b.Fatalf("aquecimento Classificar(%q): %v", tc.ncm, err)
		}
		b.Run(tc.nome, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				res, err := db.Classificar(ctx, tc.ncm, "", tc.descricao, "2027-03-15")
				if err != nil {
					b.Fatalf("Classificar(%q): %v", tc.ncm, err)
				}
				sinkClassificar = res
			}
		})
	}
}

func BenchmarkAliquotas(b *testing.B) {
	db := benchDB(b)
	ctx := context.Background()

	casos := []struct {
		nome      string
		uf        string
		municipio string
	}{
		{"uniao", "", ""},
		{"uf_rs", "RS", ""},
		{"municipio_porto_alegre", "RS", "4314902"},
	}

	for _, tc := range casos {
		tc := tc
		if _, err := db.Aliquotas(ctx, tc.uf, tc.municipio, "2026-12-10"); err != nil {
			b.Fatalf("aquecimento Aliquotas(uf=%q municipio=%q): %v", tc.uf, tc.municipio, err)
		}
		b.Run(tc.nome, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				res, err := db.Aliquotas(ctx, tc.uf, tc.municipio, "2026-12-10")
				if err != nil {
					b.Fatalf("Aliquotas(uf=%q municipio=%q): %v", tc.uf, tc.municipio, err)
				}
				sinkAliquotas = res
			}
		})
	}
}

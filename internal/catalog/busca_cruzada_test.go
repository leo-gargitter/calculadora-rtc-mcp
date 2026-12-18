package catalog

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func abrirFixtureBuscaCruzada(t *testing.T) *DB {
	t.Helper()
	ddl, err := os.ReadFile(filepath.Join("testdata", "fixture.sql"))
	if err != nil {
		t.Fatalf("ler fixture: %v", err)
	}
	path := filepath.Join(t.TempDir(), "fixture.db")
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
	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func codigosDosItens(itens []Item) []string {
	codigos := make([]string, len(itens))
	for i, item := range itens {
		codigos[i] = item.Codigo
	}
	return codigos
}

func TestBuscaIndiceIgualBuscaSQL(t *testing.T) {
	dbIndice := abrirFixtureBuscaCruzada(t)
	dbSQL := abrirFixtureBuscaCruzada(t)
	dbSQL.indiceOnce.Do(func() {
		dbSQL.indiceErr = errors.New("índice indisponível: forçando o caminho SQL no teste")
	})

	casos := []struct {
		nome     string
		dominio  string
		termo    string
		data     string
		limite   int
		esperado []string
	}{
		{
			nome:     "cafe_torrado_com_acento",
			dominio:  DominioNCM,
			termo:    "café torrado",
			data:     "2027-03-15",
			limite:   8,
			esperado: []string{"09012", "09012100", "09012200"},
		},
		{
			nome:     "cafe_torrado_sem_acento",
			dominio:  DominioNCM,
			termo:    "cafe torrado",
			data:     "2027-03-15",
			limite:   8,
			esperado: []string{"09012", "09012100", "09012200"},
		},
		{
			nome:     "cafe_torrado_sem_acento_maiusculas_espacos",
			dominio:  DominioNCM,
			termo:    "  CAFÉ   Torrado ",
			data:     "2027-03-15",
			limite:   8,
			esperado: []string{"09012", "09012100", "09012200"},
		},
		{
			nome:     "cerveja",
			dominio:  DominioNCM,
			termo:    "cerveja",
			data:     "2027-03-15",
			limite:   8,
			esperado: []string{"22030000", "22029100", "23033000"},
		},
		{
			nome:     "codigo_exato",
			dominio:  DominioNCM,
			termo:    "22030000",
			data:     "2027-03-15",
			limite:   8,
			esperado: []string{"22030000"},
		},
		{
			nome:     "prefixo_codigo",
			dominio:  DominioNCM,
			termo:    "220",
			data:     "2027-03-15",
			limite:   8,
			esperado: []string{"22029100", "22030000", "09012200"},
		},
		{
			nome:     "nbs_sem_acento",
			dominio:  DominioNBS,
			termo:    "servicos",
			data:     "2027-03-15",
			limite:   8,
			esperado: []string{"115021000"},
		},
		{
			nome:     "nbs_codigo_exato",
			dominio:  DominioNBS,
			termo:    "115021000",
			data:     "2027-03-15",
			limite:   8,
			esperado: []string{"115021000"},
		},
		{
			nome:     "municipio_sem_acento",
			dominio:  DominioMunicipio,
			termo:    "porto alegre",
			data:     "2026-12-10",
			limite:   8,
			esperado: []string{"4314902", "1718006", "2208551", "5106778"},
		},
		{
			nome:     "municipio_codigo_exato",
			dominio:  DominioMunicipio,
			termo:    "4314902",
			data:     "2026-12-10",
			limite:   8,
			esperado: []string{"4314902"},
		},
	}

	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			ctx := context.Background()
			doIndice, err := dbIndice.Buscar(ctx, tc.dominio, tc.termo, tc.data, tc.limite)
			if err != nil {
				t.Fatalf("Buscar (índice): %v", err)
			}
			doSQL, err := dbSQL.Buscar(ctx, tc.dominio, tc.termo, tc.data, tc.limite)
			if err != nil {
				t.Fatalf("Buscar (SQL): %v", err)
			}

			if got := codigosDosItens(doIndice.Itens); !reflect.DeepEqual(got, tc.esperado) {
				t.Errorf("ranking do índice = %v, quer %v", got, tc.esperado)
			}
			if !reflect.DeepEqual(doIndice, doSQL) {
				t.Fatalf("ranking diverge entre índice e SQL:\níndice: %+v\nSQL:    %+v", doIndice, doSQL)
			}
		})
	}
}

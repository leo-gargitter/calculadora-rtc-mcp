package main

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func writeScript(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// scriptsMinimos monta o layout oficial em miniatura. V0002 e V00010 existem
// para provar a ordenação NUMÉRICA: lexicalmente "V00010" < "V0002", mas
// numericamente 2 < 10 — a ordem gravada em registro_ordem denuncia o erro.
func scriptsMinimos(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeScript(t, root, "criacao/beforeMigrate.sql", `
PRAGMA foreign_keys = ON;
CREATE TABLE registro_ordem (etapa TEXT);
INSERT INTO registro_ordem VALUES ('before');
`)
	writeScript(t, root, "criacao/B0001__base.sql", `
PRAGMA foreign_keys = OFF;
CREATE TABLE item (id INTEGER PRIMARY KEY, nome TEXT NOT NULL);
CREATE TABLE pai (id INTEGER PRIMARY KEY);
CREATE TABLE filho (id INTEGER PRIMARY KEY, pai_id INTEGER NOT NULL REFERENCES pai(id));
INSERT INTO pai VALUES (1);
INSERT INTO filho VALUES (1, 1);
INSERT INTO item VALUES (1, 'um');
INSERT INTO registro_ordem VALUES ('B0001');
CREATE TABLE VERSAO_BASE_DADO (
	VRBD_ID INTEGER PRIMARY KEY, VRBD_DATA TEXT, VRBD_DESCRICAO TEXT, VRBD_VERSAO_BASE_DADO TEXT);
INSERT INTO VERSAO_BASE_DADO VALUES (1, '2026-01-01', 'base mínima', 'V0001');
PRAGMA foreign_keys = ON;
`)
	// defer_foreign_keys só vale dentro da transação da migração: apagar o
	// pai antes do filho orfana a linha até o COMMIT (é o caso real da
	// V0011:941). Sem transação por arquivo, este script falharia aqui.
	writeScript(t, root, "manutencao/V0002__insere.sql", `
PRAGMA defer_foreign_keys = ON;
DELETE FROM pai WHERE id = 1;
DELETE FROM filho WHERE id = 1;
INSERT INTO item VALUES (2, 'dois');
INSERT INTO registro_ordem VALUES ('V0002');
`)
	// O ALTER com REFERENCES e DEFAULT não-nulo só passa com FK desligada —
	// o toggle do arquivo precisa valer, logo esta migração NÃO pode rodar
	// em transação (é o caso real da V0044).
	writeScript(t, root, "manutencao/V0003__toggle_fk.sql", `
PRAGMA foreign_keys = OFF;
ALTER TABLE filho ADD COLUMN pai_ref INTEGER NOT NULL DEFAULT 1 REFERENCES pai(id);
PRAGMA foreign_keys = ON;
INSERT INTO registro_ordem VALUES ('V0003');
`)
	writeScript(t, root, "manutencao/V00010__depois.sql", `
INSERT INTO registro_ordem VALUES ('V0010');
INSERT INTO VERSAO_BASE_DADO VALUES (10, '2026-01-02', 'versão dez', 'V0010');
`)
	writeScript(t, root, "criacao/afterMigrate.sql", `
INSERT INTO registro_ordem VALUES ('after');
`)
	return root
}

func openResult(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func queryStrings(t *testing.T, db *sql.DB, q string) []string {
	t.Helper()
	rows, err := db.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestBuildOrdemConteudoEMeta(t *testing.T) {
	sqlDir := scriptsMinimos(t)
	out := filepath.Join(t.TempDir(), "saida", "banco.db")

	sum, err := buildCatalog(context.Background(), sqlDir, out, "abc123sha")
	if err != nil {
		t.Fatalf("buildCatalog: %v", err)
	}
	if sum.UltimaVersao != "V0010" {
		t.Errorf("UltimaVersao = %q, esperado V0010", sum.UltimaVersao)
	}
	if sum.VersaoBase != "V0010" || sum.VersaoID != 10 {
		t.Errorf("versão pelo SELECT = %q (id %d), esperado V0010 (id 10)", sum.VersaoBase, sum.VersaoID)
	}
	if sum.Scripts != 6 {
		t.Errorf("Scripts = %d, esperado 6 (before+B0001+V0002+V0003+V0010+after)", sum.Scripts)
	}
	if len(sum.TabelasAusentes) != len(tabelasPrincipais) {
		t.Errorf("TabelasAusentes = %v, esperado as 5 tabelas oficiais ausentes no banco mínimo", sum.TabelasAusentes)
	}

	db := openResult(t, out)
	ordem := queryStrings(t, db, "SELECT etapa FROM registro_ordem ORDER BY rowid")
	esperado := []string{"before", "B0001", "V0002", "V0003", "V0010", "after"}
	if strings.Join(ordem, ",") != strings.Join(esperado, ",") {
		t.Errorf("ordem de aplicação = %v, esperado %v", ordem, esperado)
	}
	itens := queryStrings(t, db, "SELECT nome FROM item ORDER BY id")
	if strings.Join(itens, ",") != "um,dois" {
		t.Errorf("conteúdo final de item = %v, esperado [um dois]", itens)
	}

	meta := map[string]string{}
	rows, err := db.Query("SELECT nome, valor FROM meta_build")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var n, v string
		if err := rows.Scan(&n, &v); err != nil {
			t.Fatal(err)
		}
		meta[n] = v
	}
	if meta["origem"] != "calculadora-rtc-regime-regular" {
		t.Errorf("meta origem = %q", meta["origem"])
	}
	if meta["ref"] != "abc123sha" {
		t.Errorf("meta ref = %q, esperado abc123sha", meta["ref"])
	}
	if meta["versao_base"] != "V0010" {
		t.Errorf("meta versao_base = %q, esperado V0010", meta["versao_base"])
	}
	if meta["scripts"] != "6" {
		t.Errorf("meta scripts = %q, esperado 6", meta["scripts"])
	}
	var temColunaRef int
	if err := db.QueryRow("SELECT COUNT(*) FROM PRAGMA_table_info('filho') WHERE name='pai_ref'").Scan(&temColunaRef); err != nil {
		t.Fatal(err)
	}
	if temColunaRef != 1 {
		t.Error("coluna pai_ref da V0003 (toggle de FK) não foi criada")
	}
	if _, err := time.Parse(time.RFC3339, meta["gerado_em"]); err != nil {
		t.Errorf("meta gerado_em %q não é RFC3339: %v", meta["gerado_em"], err)
	}
	// nosso banco não é do Flyway
	var temFlyway int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='flyway_schema_history'").Scan(&temFlyway); err != nil {
		t.Fatal(err)
	}
	if temFlyway != 0 {
		t.Error("flyway_schema_history não deveria existir no banco gerado")
	}

	// sem --upstream-ref, a linha ref simplesmente não existe
	out2 := filepath.Join(t.TempDir(), "banco2.db")
	if _, err := buildCatalog(context.Background(), sqlDir, out2, ""); err != nil {
		t.Fatal(err)
	}
	db2 := openResult(t, out2)
	var refRows int
	if err := db2.QueryRow("SELECT COUNT(*) FROM meta_build WHERE nome='ref'").Scan(&refRows); err != nil {
		t.Fatal(err)
	}
	if refRows != 0 {
		t.Errorf("meta_build.ref presente sem --upstream-ref (%d linhas)", refRows)
	}
}

func TestBuildErroDDLInvalido(t *testing.T) {
	root := t.TempDir()
	writeScript(t, root, "criacao/beforeMigrate.sql", "CREATE TABLE item (id INTEGER PRIMARY KEY);\n")
	writeScript(t, root, "criacao/B0001__base.sql", "INSERT INTO item VALUES (1);\n")
	// statement inválido na linha 3
	writeScript(t, root, "manutencao/V0002__quebrado.sql",
		"-- comentário\nINSERT INTO item VALUES (2);\nCREATE TABLEx quebrado (\n")
	writeScript(t, root, "criacao/afterMigrate.sql", "SELECT 1;\n")

	outDir := filepath.Join(t.TempDir(), "saida")
	out := filepath.Join(outDir, "banco.db")
	_, err := buildCatalog(context.Background(), root, out, "")
	if err == nil {
		t.Fatal("esperava erro, build teve sucesso")
	}
	if !strings.Contains(err.Error(), "V0002__quebrado.sql") {
		t.Errorf("erro não cita o arquivo: %v", err)
	}
	if !strings.Contains(err.Error(), "V0002__quebrado.sql:3") {
		t.Errorf("erro não cita a linha 3: %v", err)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Errorf("banco parcial não deveria existir em %s (stat err=%v)", out, statErr)
	}
	entradas, _ := os.ReadDir(outDir)
	if len(entradas) != 0 {
		t.Errorf("temporários sobrando em %s: %v", outDir, entradas)
	}
}

func TestBuildReprodutivelComRelogioFixo(t *testing.T) {
	root := t.TempDir()
	writeScript(t, root, "criacao/beforeMigrate.sql", "CREATE TABLE evento (ts TEXT, origem TEXT);\n")
	writeScript(t, root, "criacao/B0001__base.sql", `
CREATE TABLE VERSAO_BASE_DADO (VRBD_ID INTEGER PRIMARY KEY, VRBD_DATA TEXT, VRBD_DESCRICAO TEXT, VRBD_VERSAO_BASE_DADO TEXT);
INSERT INTO VERSAO_BASE_DADO VALUES (1, datetime('now'), 'agora', 'V0001');
INSERT INTO VERSAO_BASE_DADO VALUES (2, datetime('2026-11-26'), 'literal', 'V0002');
INSERT INTO evento VALUES (datetime('now'), 'dinamico');
INSERT INTO evento VALUES (datetime('2026-11-26'), 'literal');
`)
	writeScript(t, root, "manutencao/V0002__v2.sql", "-- apenas versão\n")

	quando := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	out1 := filepath.Join(t.TempDir(), "a.db")
	out2 := filepath.Join(t.TempDir(), "b.db")
	if _, err := buildCatalogComData(context.Background(), root, out1, "abc", quando); err != nil {
		t.Fatalf("build 1: %v", err)
	}
	if _, err := buildCatalogComData(context.Background(), root, out2, "abc", quando); err != nil {
		t.Fatalf("build 2: %v", err)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if string(b1) != string(b2) {
		t.Fatal("duas gerações com a mesma data de origem produziram arquivos diferentes")
	}

	db := openResult(t, out1)
	if got := queryStrings(t, db, "SELECT ts FROM evento ORDER BY rowid"); strings.Join(got, ",") != "2026-01-02 03:04:05,2026-11-26 00:00:00" {
		t.Errorf("evento = %v", got)
	}
	if got := queryStrings(t, db, "SELECT VRBD_DATA FROM VERSAO_BASE_DADO ORDER BY VRBD_ID"); strings.Join(got, ",") != "2026-01-02 03:04:05,2026-11-26 00:00:00" {
		t.Errorf("VERSAO_BASE_DADO = %v", got)
	}
	if got := queryStrings(t, db, "SELECT valor FROM meta_build WHERE nome='gerado_em'"); len(got) != 1 || got[0] != "2026-01-02T03:04:05Z" {
		t.Errorf("meta gerado_em = %v", got)
	}
}

func TestSplitStatements(t *testing.T) {
	sql := `
CREATE TABLE t (x TEXT);
INSERT INTO t VALUES ('a;b'), ('it''s; ok');
CREATE TRIGGER trg AFTER INSERT ON t BEGIN
	SELECT RAISE(ABORT, 'falhou; feio');
END;
-- comentário com ; também
UPDATE t SET x = 'fim';
`
	stmts := splitStatements(sql)
	if len(stmts) != 4 {
		t.Fatalf("splitStatements = %d statements, esperado 4: %+v", len(stmts), stmts)
	}
	if stmts[2].startLine == 0 || !strings.Contains(stmts[2].text, "CREATE TRIGGER") {
		t.Errorf("trigger mal segmentada: %+v", stmts[2])
	}
	if !strings.Contains(stmts[3].text, "UPDATE t") {
		t.Errorf("statement pós-trigger errado: %+v", stmts[3])
	}
}

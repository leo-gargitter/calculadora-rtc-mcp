// Package catalog lê o banco SQLite oficial que acompanha a Calculadora de
// Tributos da RFB. O banco é somente leitura: este pacote nunca cria, altera
// ou redistribui o arquivo.
package catalog

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"

	_ "modernc.org/sqlite"
)

// DefaultPath é o mesmo caminho usado pelo motor oficial.
const DefaultPath = "./calculadora/db/calculadora-pro.db"

// requiredTables são as tabelas usadas pelas tools de catálogo. Validadas no
// start para falhar com mensagem clara quando o schema interno mudar.
var requiredTables = []string{
	"NCM",
	"NCM_APLICAVEL",
	"NBS",
	"NBS_APLICAVEL",
	"MUNICIPIO",
	"UF",
	"ATIVIDADE_SIMPLES_NACIONAL",
	"SITUACAO_TRIBUTARIA",
	"CLASSIFICACAO_TRIBUTARIA",
	"TRATAMENTO_TRIBUTARIO",
	"TRATAMENTO_CLASSIFICACAO",
	"PERCENTUAL_REDUCAO",
	"TRIBUTO",
	"ALIQUOTA_REFERENCIA",
	"ALIQUOTA_AD_VALOREM",
	"ALIQUOTA_AD_REM",
	"FUNDAMENTACAO_LEGAL",
	"VERSAO_BASE_DADO",
}

// Config agrupa a configuração do catálogo local.
type Config struct {
	Path string
}

// ConfigFromEnv lê RTC_DB_PATH e aplica o default do motor oficial.
func ConfigFromEnv() Config {
	path := strings.TrimSpace(os.Getenv("RTC_DB_PATH"))
	if path == "" {
		path = DefaultPath
	}
	return Config{Path: path}
}

// DB é a conexão somente leitura com o catálogo.
type DB struct {
	path    string
	conn    *sql.DB
	version string
}

// Open abre o banco em modo somente leitura e valida as tabelas usadas.
func Open(path string) (*DB, error) {
	if strings.TrimSpace(path) == "" {
		path = DefaultPath
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, indisponivel(path, "não foi possível resolver o caminho: "+err.Error())
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, indisponivel(abs, "arquivo do catálogo não encontrado: "+err.Error())
	}
	if info.IsDir() {
		return nil, indisponivel(abs, "o caminho configurado é um diretório, não o arquivo SQLite")
	}

	dsn := "file:" + filepath.ToSlash(abs) + "?mode=ro&immutable=1"
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, indisponivel(abs, "não foi possível abrir o SQLite: "+err.Error())
	}
	conn.SetMaxOpenConns(4)

	db := &DB{path: abs, conn: conn}
	if err := conn.PingContext(context.Background()); err != nil {
		conn.Close()
		return nil, indisponivel(abs, "falha ao ler o SQLite: "+err.Error())
	}
	if err := db.validate(); err != nil {
		conn.Close()
		return nil, err
	}
	if err := db.loadVersion(); err != nil {
		conn.Close()
		return nil, indisponivel(abs, "falha ao ler a versão da base: "+err.Error())
	}
	return db, nil
}

func (db *DB) validate() error {
	rows, err := db.conn.Query(`SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		return indisponivel(db.path, "falha ao listar as tabelas: "+err.Error())
	}
	defer rows.Close()

	existentes := map[string]bool{}
	for rows.Next() {
		var nome string
		if err := rows.Scan(&nome); err != nil {
			return indisponivel(db.path, "falha ao ler sqlite_master: "+err.Error())
		}
		existentes[strings.ToUpper(nome)] = true
	}
	if err := rows.Err(); err != nil {
		return indisponivel(db.path, "falha ao ler sqlite_master: "+err.Error())
	}

	var faltando []string
	for _, tabela := range requiredTables {
		if !existentes[tabela] {
			faltando = append(faltando, tabela)
		}
	}
	if len(faltando) > 0 {
		return indisponivel(db.path, "schema incompatível; tabelas ausentes: "+strings.Join(faltando, ", "))
	}
	return nil
}

func (db *DB) loadVersion() error {
	var versao sql.NullString
	err := db.conn.QueryRow(`
		SELECT VRBD_VERSAO_BASE_DADO
		FROM VERSAO_BASE_DADO
		ORDER BY VRBD_ID DESC
		LIMIT 1`).Scan(&versao)
	if err != nil {
		return err
	}
	if versao.Valid {
		db.version = versao.String
	}
	return nil
}

func indisponivel(path, detalhe string) *rtcclient.Error {
	return rtcclient.NewError(
		rtcclient.CodeCatalogoIndisponivel,
		fmt.Sprintf("catálogo local indisponível em %s: %s", path, detalhe),
		"Defina RTC_DB_PATH para o arquivo calculadora-pro.db do motor oficial. "+
			"O banco é gerado pelo Flyway do repositório ReceitaFederal/calculadora-rtc-regime-regular "+
			"(a mesma máquina que roda o motor já o possui).",
	)
}

// Close libera a conexão.
func (db *DB) Close() error {
	if db == nil || db.conn == nil {
		return nil
	}
	return db.conn.Close()
}

// Path devolve o caminho absoluto do banco aberto.
func (db *DB) Path() string { return db.path }

// Version devolve VERSAO_BASE_DADO mais recente (ex.: V0074).
func (db *DB) Version() string { return db.version }

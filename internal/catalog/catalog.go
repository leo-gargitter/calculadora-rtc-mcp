// Package catalog lê o banco SQLite oficial que acompanha a Calculadora de
// Tributos da RFB. O banco vai embutido no binário (embedded.go) e é extraído
// uma única vez para o cache do usuário; a conexão é somente leitura — este
// pacote nunca altera o arquivo aberto.
package catalog

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"

	_ "modernc.org/sqlite"
)

// DefaultPath é o caminho usado pelo motor oficial. Mantido para compatibilidade
// de quem aponta explicitamente para o banco do motor Java; sem RTC_DB_PATH o
// MCP usa o banco embutido, não este caminho.
const DefaultPath = "./calculadora/db/calculadora-pro.db"

// Origens do catálogo, expostas na procedência de toda resposta.
const (
	OrigemEmbutido  = "embutido"
	OrigemRTCDBPath = "RTC_DB_PATH"
)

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
//
// Path vazio significa o banco embutido (caminho normal, sem configuração).
// Path não vazio é o override avançado — o mesmo valor de RTC_DB_PATH — para
// apontar ao banco do motor Java quando a base dele for mais nova; caminho
// inexistente nesse modo é erro claro, sem fallback silencioso para o embutido.
type Config struct {
	Path string
	// UserCacheDir resolve a raiz do cache do usuário onde o banco embutido
	// é extraído. nil usa os.UserCacheDir. Injetável para testes.
	UserCacheDir func() (string, error)
}

// ConfigFromEnv lê RTC_DB_PATH como override avançado. Sem a variável, Path
// fica vazio e a abertura usa o banco embutido — nenhuma configuração é
// necessária para o catálogo funcionar. Nada de rede em nenhum dos dois modos.
func ConfigFromEnv() Config {
	return Config{
		Path:         strings.TrimSpace(os.Getenv("RTC_DB_PATH")),
		UserCacheDir: os.UserCacheDir,
	}
}

// DB é a conexão somente leitura com o catálogo.
type DB struct {
	path    string
	origin  string
	conn    *sql.DB
	version string

	// indice é o índice de busca em memória (busca_indice.go), construído
	// preguiçosamente no primeiro uso. O banco continua somente leitura:
	// nada é escrito no .db, o índice vive só em RAM.
	indiceOnce sync.Once
	indice     *indiceCatalogo
	indiceErr  error
}

// Open abre o catálogo em modo somente leitura. Path não vazio é tratado como
// o override de RTC_DB_PATH (erro claro se não existir); path vazio abre o
// banco embutido, extraído para o cache do usuário na primeira vez.
func Open(path string) (*DB, error) {
	return OpenConfig(Config{Path: strings.TrimSpace(path), UserCacheDir: os.UserCacheDir})
}

// OpenConfig abre o catálogo a partir da configuração: override RTC_DB_PATH
// quando Config.Path está definido; caso contrário, extrai (ou reaproveita) o
// banco embutido em os.UserCacheDir()/rtc-mcp/ e o abre somente leitura.
func OpenConfig(cfg Config) (*DB, error) {
	if path := strings.TrimSpace(cfg.Path); path != "" {
		return openFile(path, OrigemRTCDBPath)
	}
	userCacheDir := cfg.UserCacheDir
	if userCacheDir == nil {
		userCacheDir = os.UserCacheDir
	}
	cacheRoot, err := userCacheDir()
	if err != nil {
		return nil, erroExtracao("", err)
	}
	extracted, err := ExtractEmbeddedDB(cacheRoot)
	if err != nil {
		return nil, err
	}
	return openFile(extracted, OrigemEmbutido)
}

func openFile(path, origin string) (*DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, indisponivel(path, origin, "não foi possível resolver o caminho: "+err.Error())
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, indisponivel(abs, origin, "arquivo do catálogo não encontrado: "+err.Error())
	}
	if info.IsDir() {
		return nil, indisponivel(abs, origin, "o caminho configurado é um diretório, não o arquivo SQLite")
	}

	dsn := "file:" + filepath.ToSlash(abs) + "?mode=ro&immutable=1"
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, indisponivel(abs, origin, "não foi possível abrir o SQLite: "+err.Error())
	}
	conn.SetMaxOpenConns(4)

	db := &DB{path: abs, origin: origin, conn: conn}
	if err := conn.PingContext(context.Background()); err != nil {
		conn.Close()
		return nil, indisponivel(abs, origin, "falha ao ler o SQLite: "+err.Error())
	}
	if err := db.validate(); err != nil {
		conn.Close()
		return nil, err
	}
	if err := db.loadVersion(); err != nil {
		conn.Close()
		return nil, indisponivel(abs, origin, "falha ao ler a versão da base: "+err.Error())
	}
	return db, nil
}

func (db *DB) validate() error {
	rows, err := db.conn.Query(`SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		return indisponivel(db.path, db.origin, "falha ao listar as tabelas: "+err.Error())
	}
	defer rows.Close()

	existentes := map[string]bool{}
	for rows.Next() {
		var nome string
		if err := rows.Scan(&nome); err != nil {
			return indisponivel(db.path, db.origin, "falha ao ler sqlite_master: "+err.Error())
		}
		existentes[strings.ToUpper(nome)] = true
	}
	if err := rows.Err(); err != nil {
		return indisponivel(db.path, db.origin, "falha ao ler sqlite_master: "+err.Error())
	}

	var faltando []string
	for _, tabela := range requiredTables {
		if !existentes[tabela] {
			faltando = append(faltando, tabela)
		}
	}
	if len(faltando) > 0 {
		return indisponivel(db.path, db.origin, "schema incompatível; tabelas ausentes: "+strings.Join(faltando, ", "))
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

// indisponivel monta o CATALOGO_INDISPONIVEL com caminho no detalhe e ação
// conforme a origem: no override, a ação é conferir RTC_DB_PATH ou removê-lo
// para voltar ao embutido; no embutido, a ação é liberar o cache (a extração
// em si já falharia antes, então aqui é schema/arquivo corrompido).
func indisponivel(path, origin, detalhe string) *rtcclient.Error {
	acao := "Confira RTC_DB_PATH (caminho acima), que deve apontar para o arquivo calculadora-pro.db do motor oficial, " +
		"ou remova RTC_DB_PATH para usar o banco embutido no binário. O MCP não baixa o banco pela rede."
	if origin == OrigemEmbutido {
		acao = "Apague o arquivo do cache do usuário indicado acima e reinicie o MCP para reextrair o banco embutido, " +
			"ou defina RTC_DB_PATH para o arquivo calculadora-pro.db do motor oficial. O MCP não baixa o banco pela rede."
	}
	return rtcclient.NewError(
		rtcclient.CodeCatalogoIndisponivel,
		fmt.Sprintf("catálogo local indisponível em %s: %s", path, detalhe),
		acao,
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

// Caminho é o mesmo caminho de Path, com o nome usado na procedência.
func (db *DB) Caminho() string { return db.path }

// Origin devolve a origem do banco: "embutido" ou "RTC_DB_PATH".
func (db *DB) Origin() string { return db.origin }

// Origem é o mesmo valor de Origin, com o nome usado na procedência.
func (db *DB) Origem() string { return db.origin }

// Version devolve VERSAO_BASE_DADO mais recente (ex.: V0074).
func (db *DB) Version() string { return db.version }

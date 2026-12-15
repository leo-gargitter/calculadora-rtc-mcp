// Gera o banco do catálogo aplicando, em Go puro (driver modernc.org/sqlite),
// os scripts SQL oficiais publicados em flyway/sql pelo repositório da RFB —
// sem Java, Maven ou Flyway no pipeline.
//
// Ordem de aplicação (uma única conexão, como no Flyway):
// beforeMigrate.sql → B0001__*.sql → V<numero>__*.sql em manutencao/
// ordenados numericamente → afterMigrate.sql (se existir).
//
// Cada arquivo é executado inteiro via um único Exec, sem parsing próprio:
// o driver aceita múltiplos statements e o próprio SQLite segmenta o texto.
// PRAGMAs não suportados não geram erro (o SQLite ignora nomes desconhecidos),
// portanto a tolerância a PRAGMA é inerente a esse caminho; qualquer erro
// devolvido é de DDL/DML de verdade e aborta o build citando arquivo e linha
// (a linha é localizada apenas no caminho de erro, ver split.go).
//
// Transação só onde o script pede — reproduz a semântica do Flyway
// (flyway-pro.conf: flyway.mixed=true e foreign_keys=ON na URL JDBC):
//   - beforeMigrate, B0001 e afterMigrate rodam FORA de transação, porque
//     alternam PRAGMA foreign_keys — inócuo dentro de transação. O B0001
//     termina religando a checagem, que vale para as migrações seguintes.
//   - V com "PRAGMA defer_foreign_keys = ON" (V0011, V0013, V0027, V0035,
//     V0041, V0062) roda dentro de BEGIN/COMMIT: sem transação o defer é
//     inócuo e um DELETE que orfana uma linha falha na hora (V0011:941).
//   - as demais V rodam em autocommit. Para elas o efeito nos dados é o
//     mesmo de uma transação com FK imediata, e é o único modo que honra o
//     "PRAGMA foreign_keys = OFF" da V0044 — sem o qual o ALTER TABLE ...
//     ADD COLUMN ... REFERENCES ... NOT NULL DEFAULT 1 dela é rejeitado
//     pelo SQLite ("Cannot add a REFERENCES column with non-NULL default").
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const upstreamURL = "https://github.com/ReceitaFederal/calculadora-rtc-regime-regular"
const metaOrigem = "calculadora-rtc-regime-regular"

// tabelasPrincipais são as tabelas cujo total de linhas o resumo imprime.
var tabelasPrincipais = []string{"NCM", "CLASSIFICACAO_TRIBUTARIA", "NCM_APLICAVEL", "NBS", "MUNICIPIO"}

type scriptKind string

const (
	kindBefore   scriptKind = "before"
	kindBaseline scriptKind = "baseline"
	kindVersao   scriptKind = "versao"
	kindAfter    scriptKind = "after"
)

type scriptFile struct {
	path    string // caminho completo
	rel     string // caminho relativo a sql-dir, com "/"
	name    string // nome base
	kind    scriptKind
	version int // só para kindVersao
}

type buildSummary struct {
	OutPath         string
	Ref             string
	GeradoEm        string
	UltimaVersao    string // último V aplicado ("V0074"); "B0001" se não houver V
	Scripts         int
	VersaoBase      string // VRBD_VERSAO_BASE_DADO da linha mais recente
	VersaoID        int64
	VersaoData      string
	VersaoDescricao string
	TamanhoBytes    int64
	Duracao         time.Duration
	Contagens       map[string]int64
	TabelasAusentes []string
}

var (
	reBaseline   = regexp.MustCompile(`^B0001(__.*)?\.sql$`)
	reVersao     = regexp.MustCompile(`(?i)^V(\d+)(__.*)?\.sql$`)
	reRelogioNow = regexp.MustCompile(`(?i)datetime\s*\(\s*['"]now['"]\s*\)`)
)

const sourceDatePadrao = "1980-01-01T00:00:00Z"

// dataFonte devolve o instante usado como relógio da geração: SOURCE_DATE_EPOCH
// quando definido (builds reprodutíveis) ou um instante fixo. O banco não pode
// depender de time.Now(): o catalog-refresh compara o arquivo byte a byte com o
// comitado e abriria PR semanalmente só por causa de timestamps.
func dataFonte() time.Time {
	if v := os.Getenv("SOURCE_DATE_EPOCH"); v != "" {
		if segundos, err := strconv.ParseInt(v, 10, 64); err == nil {
			return time.Unix(segundos, 0).UTC()
		}
	}
	t, _ := time.Parse(time.RFC3339, sourceDatePadrao)
	return t
}

// normalizarRelogio troca somente datetime('now') por um timestamp fixo; datas
// literais das migrações (datetime('2026-11-26') etc.) ficam intactas.
func normalizarRelogio(conteudo []byte, fixo string) []byte {
	return reRelogioNow.ReplaceAll(conteudo, []byte("datetime('"+fixo+"')"))
}

// discoverScripts lista os scripts de sqlDir na ordem de aplicação.
func discoverScripts(sqlDir string) ([]scriptFile, []string, error) {
	criacao := filepath.Join(sqlDir, "criacao")
	manutencao := filepath.Join(sqlDir, "manutencao")

	entCrit, err := os.ReadDir(criacao)
	if err != nil {
		return nil, nil, fmt.Errorf("lendo diretório de criação %s: %w", criacao, err)
	}
	var before, baseline, after *scriptFile
	for _, e := range entCrit {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		rec := func(kind scriptKind, version int) *scriptFile {
			return &scriptFile{
				path:    filepath.Join(criacao, name),
				rel:     "criacao/" + name,
				name:    name,
				kind:    kind,
				version: version,
			}
		}
		switch {
		case strings.EqualFold(name, "beforeMigrate.sql"):
			before = rec(kindBefore, -1)
		case strings.EqualFold(name, "afterMigrate.sql"):
			after = rec(kindAfter, -1)
		case reBaseline.MatchString(name):
			if baseline != nil {
				return nil, nil, fmt.Errorf("baseline duplicada em %s: %s e %s", criacao, baseline.name, name)
			}
			baseline = rec(kindBaseline, -1)
		}
	}
	if before == nil {
		return nil, nil, fmt.Errorf("%s: beforeMigrate.sql não encontrado (obrigatório: é ele que liga PRAGMA foreign_keys para a geração)", criacao)
	}
	if baseline == nil {
		return nil, nil, fmt.Errorf("%s: nenhum B0001__*.sql encontrado (baseline obrigatória)", criacao)
	}

	var versoes []scriptFile
	vistos := map[int]string{}
	entMan, err := os.ReadDir(manutencao)
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, fmt.Errorf("lendo diretório de manutenção %s: %w", manutencao, err)
	}
	for _, e := range entMan {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		m := reVersao.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		v, err := strconv.Atoi(m[1])
		if err != nil {
			return nil, nil, fmt.Errorf("%s: versão inválida em %q: %w", manutencao, name, err)
		}
		if outro, dup := vistos[v]; dup {
			return nil, nil, fmt.Errorf("%s: versão %d duplicada (%s e %s)", manutencao, v, outro, name)
		}
		vistos[v] = name
		versoes = append(versoes, scriptFile{
			path:    filepath.Join(manutencao, name),
			rel:     "manutencao/" + name,
			name:    name,
			kind:    kindVersao,
			version: v,
		})
	}
	// Ordenação NUMÉRICA pela versão: V0002 antes de V0010 (a lexical também
	// ordenaria assim com zeros à esquerda, mas V2 vs V10 se inverteria).
	sort.Slice(versoes, func(i, j int) bool { return versoes[i].version < versoes[j].version })

	scripts := []scriptFile{*before, *baseline}
	scripts = append(scripts, versoes...)
	var avisos []string
	if after != nil {
		scripts = append(scripts, *after)
	} else {
		avisos = append(avisos, fmt.Sprintf("%s: afterMigrate.sql ausente; seguindo sem ele", criacao))
	}
	return scripts, avisos, nil
}

func formatVersion(v int) string { return fmt.Sprintf("V%04d", v) }

// rodaEmTransacao: apenas migrações V que declaram defer_foreign_keys
// precisam de BEGIN/COMMIT (ver cabeçalho do pacote). A detecção é pela
// presença da declaração no texto — não é parsing para execução (o arquivo
// continua indo inteiro para um único Exec); é só a escolha do modo,
// espelhando o mixed=true do Flyway. Se um script futuro misturar defer
// com toggle de foreign_keys, o COMMIT cobra a conta.
func rodaEmTransacao(s scriptFile, conteudo []byte) bool {
	if s.kind != kindVersao {
		return false
	}
	return strings.Contains(strings.ToLower(string(conteudo)), "defer_foreign_keys")
}

// buildCatalog aplica todos os scripts de sqlDir e grava o banco em outPath.
// O banco é montado num arquivo temporário no mesmo diretório e renomeado só
// em sucesso: uma falha nunca deixa um .db parcial (nem apaga um bom anterior)
// no destino. ref é o SHA do upstream quando a origem é o clone --upstream-ref;
// vazio quando os scripts vêm de --sql-dir local.
func buildCatalog(ctx context.Context, sqlDir, outPath, ref string) (*buildSummary, error) {
	return buildCatalogComData(ctx, sqlDir, outPath, ref, dataFonte())
}

func buildCatalogComData(ctx context.Context, sqlDir, outPath, ref string, data time.Time) (*buildSummary, error) {
	inicio := time.Now()
	if data.IsZero() {
		data = dataFonte()
	}
	data = data.UTC()
	relogioFixo := data.Format("2006-01-02 15:04:05")
	scripts, avisos, err := discoverScripts(sqlDir)
	if err != nil {
		return nil, err
	}
	for _, a := range avisos {
		fmt.Fprintf(os.Stderr, "catalog-build: aviso: %s\n", a)
	}
	ultima := "B0001"
	for _, s := range scripts {
		if s.kind == kindVersao {
			ultima = formatVersion(s.version)
		}
	}

	absOut, err := filepath.Abs(outPath)
	if err != nil {
		return nil, fmt.Errorf("resolvendo --out %q: %w", outPath, err)
	}
	dirOut := filepath.Dir(absOut)
	if err := os.MkdirAll(dirOut, 0o755); err != nil {
		return nil, fmt.Errorf("criando diretório de saída %s: %w", dirOut, err)
	}
	tmp, err := os.CreateTemp(dirOut, ".catalog-build-*.db")
	if err != nil {
		return nil, fmt.Errorf("criando arquivo temporário em %s: %w", dirOut, err)
	}
	tmpPath := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return nil, fmt.Errorf("fechando arquivo temporário %s: %w", tmpPath, err)
	}
	limpar := true
	defer func() {
		if limpar {
			_ = os.Remove(tmpPath)
			_ = os.Remove(tmpPath + "-journal")
			_ = os.Remove(tmpPath + "-wal")
			_ = os.Remove(tmpPath + "-shm")
		}
	}()

	// Uma conexão só: os PRAGMAs do beforeMigrate (foreign_keys etc.) valem
	// por conexão, exatamente como na geração do Flyway.
	db, err := sql.Open("sqlite", "file:"+tmpPath)
	if err != nil {
		return nil, fmt.Errorf("abrindo banco temporário %s: %w", tmpPath, err)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("obtendo conexão com %s: %w", tmpPath, err)
	}
	defer conn.Close()

	for i, s := range scripts {
		conteudo, err := os.ReadFile(s.path)
		if err != nil {
			return nil, fmt.Errorf("lendo %s: %w", s.rel, err)
		}
		conteudo = normalizarRelogio(conteudo, relogioFixo)
		emTransacao := rodaEmTransacao(s, conteudo)
		if emTransacao {
			if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
				return nil, fmt.Errorf("%s: BEGIN: %w", s.rel, err)
			}
		}
		if _, err := conn.ExecContext(ctx, string(conteudo)); err != nil {
			if emTransacao {
				_, _ = conn.ExecContext(ctx, "ROLLBACK")
			}
			return nil, erroComLinha(ctx, scripts, i, err)
		}
		if emTransacao {
			if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
				_, _ = conn.ExecContext(ctx, "ROLLBACK")
				// Falha de FK adiada estoura no COMMIT, sem statement único:
				// o erro cita o arquivo (erroComLinha tentará localizar).
				return nil, erroComLinha(ctx, scripts, i, err)
			}
		}
	}

	if err := verificarIntegridade(ctx, conn); err != nil {
		return nil, err
	}

	geradoEm := data.Format(time.RFC3339)
	if err := gravarMeta(ctx, conn, metaBuild{Ref: ref, GeradoEm: geradoEm, UltimaVersao: ultima, Scripts: len(scripts)}); err != nil {
		return nil, err
	}

	sum := &buildSummary{
		OutPath:      absOut,
		Ref:          ref,
		GeradoEm:     geradoEm,
		UltimaVersao: ultima,
		Scripts:      len(scripts),
		Contagens:    map[string]int64{},
	}
	if err := lerResumo(ctx, conn, sum); err != nil {
		return nil, err
	}

	if err := conn.Close(); err != nil {
		return nil, fmt.Errorf("fechando conexão com %s: %w", tmpPath, err)
	}
	if err := db.Close(); err != nil {
		return nil, fmt.Errorf("fechando banco temporário %s: %w", tmpPath, err)
	}
	fi, err := os.Stat(tmpPath)
	if err != nil {
		return nil, fmt.Errorf("medindo %s: %w", tmpPath, err)
	}
	sum.TamanhoBytes = fi.Size()
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return nil, fmt.Errorf("ajustando permissões de %s: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, absOut); err != nil {
		return nil, fmt.Errorf("renomeando %s para %s: %w", tmpPath, absOut, err)
	}
	limpar = false
	sum.Duracao = time.Since(inicio)
	return sum, nil
}

// verificarIntegridade reproduz as checagens que o afterMigrate só imprime
// via SELECT (descartados pelo Exec): aqui elas viram erro de build.
func verificarIntegridade(ctx context.Context, conn *sql.Conn) error {
	rows, err := conn.QueryContext(ctx, "PRAGMA integrity_check")
	if err != nil {
		return fmt.Errorf("PRAGMA integrity_check: %w", err)
	}
	var problemas []string
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			rows.Close()
			return fmt.Errorf("PRAGMA integrity_check: %w", err)
		}
		if r != "ok" {
			problemas = append(problemas, r)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("PRAGMA integrity_check: %w", err)
	}
	rows.Close()
	if len(problemas) > 0 {
		return fmt.Errorf("integridade do banco gerado comprometida: %s", strings.Join(problemas, "; "))
	}

	var violacoes int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM PRAGMA_foreign_key_check").Scan(&violacoes); err != nil {
		return fmt.Errorf("PRAGMA foreign_key_check: %w", err)
	}
	if violacoes > 0 {
		return fmt.Errorf("banco gerado com %d violação(ões) de chave estrangeira", violacoes)
	}
	return nil
}

type metaBuild struct {
	Ref          string
	GeradoEm     string
	UltimaVersao string
	Scripts      int
}

// gravarMeta cria meta_build(nome, valor) — nosso substituto de
// flyway_schema_history: este banco não é validado pelo Flyway.
func gravarMeta(ctx context.Context, conn *sql.Conn, m metaBuild) error {
	if _, err := conn.ExecContext(ctx, "CREATE TABLE meta_build (nome TEXT PRIMARY KEY, valor TEXT NOT NULL)"); err != nil {
		return fmt.Errorf("criando meta_build: %w", err)
	}
	linhas := []struct{ nome, valor string }{
		{"origem", metaOrigem},
		{"gerado_em", m.GeradoEm},
		{"versao_base", m.UltimaVersao},
		{"scripts", strconv.Itoa(m.Scripts)},
	}
	if m.Ref != "" {
		linhas = append(linhas, struct{ nome, valor string }{"ref", m.Ref})
	}
	for _, l := range linhas {
		if _, err := conn.ExecContext(ctx, "INSERT INTO meta_build (nome, valor) VALUES (?, ?)", l.nome, l.valor); err != nil {
			return fmt.Errorf("gravando meta_build(%s): %w", l.nome, err)
		}
	}
	return nil
}

// lerResumo preenche versão da base e contagens das tabelas principais.
// Tabela ausente (ex.: scripts minúsculos de teste) não é erro: vai para
// TabelasAusentes e aparece como aviso no resumo.
func lerResumo(ctx context.Context, conn *sql.Conn, sum *buildSummary) error {
	var id int64
	var versao, data, descricao sql.NullString
	err := conn.QueryRowContext(ctx,
		"SELECT VRBD_ID, VRBD_VERSAO_BASE_DADO, VRBD_DATA, VRBD_DESCRICAO FROM VERSAO_BASE_DADO ORDER BY VRBD_ID DESC LIMIT 1").
		Scan(&id, &versao, &data, &descricao)
	switch {
	case err == nil:
		sum.VersaoID = id
		sum.VersaoBase = versao.String
		sum.VersaoData = data.String
		sum.VersaoDescricao = descricao.String
	case err == sql.ErrNoRows:
		// tabela existe mas vazia
	default:
		if !strings.Contains(err.Error(), "no such table") {
			return fmt.Errorf("consultando VERSAO_BASE_DADO: %w", err)
		}
	}
	for _, t := range tabelasPrincipais {
		var n int64
		err := conn.QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s", t)).Scan(&n)
		if err != nil {
			if strings.Contains(err.Error(), "no such table") {
				sum.TabelasAusentes = append(sum.TabelasAusentes, t)
				continue
			}
			return fmt.Errorf("contando linhas de %s: %w", t, err)
		}
		sum.Contagens[t] = n
	}
	return nil
}

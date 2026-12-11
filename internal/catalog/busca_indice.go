package catalog

import (
	"context"
	"database/sql"
	"sort"
	"strings"
	"unicode"

	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

// normalizarParaBusca prepara termo e textos indexados para comparação:
// remove acentos, passa para minúsculas e colapsa espaços. A pontuação é
// preservada (a descrição oficial devolvida ao agente não muda; só a chave
// de busca é normalizada). Não usa dependência externa: o mapa cobre os
// acentos do português e as marcas combinantes (ex.: "e" + acento agudo
// solto) são descartadas.
func normalizarParaBusca(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= 0x0300 && r <= 0x036f {
			continue // marca combinante já removida na base
		}
		b.WriteRune(unicode.ToLower(semAcento(r)))
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func semAcento(r rune) rune {
	switch r {
	case 'à', 'á', 'â', 'ã', 'ä', 'å', 'ā', 'ă', 'ą', 'À', 'Á', 'Â', 'Ã', 'Ä', 'Å', 'Ā', 'Ă', 'Ą':
		return 'a'
	case 'è', 'é', 'ê', 'ë', 'ē', 'ĕ', 'ė', 'ę', 'ě', 'È', 'É', 'Ê', 'Ë', 'Ē', 'Ĕ', 'Ė', 'Ę', 'Ě':
		return 'e'
	case 'ì', 'í', 'î', 'ï', 'ĩ', 'ī', 'ĭ', 'į', 'ı', 'Ì', 'Í', 'Î', 'Ï', 'Ĩ', 'Ī', 'Ĭ', 'Į', 'İ':
		return 'i'
	case 'ò', 'ó', 'ô', 'õ', 'ö', 'ø', 'ō', 'ŏ', 'ő', 'Ò', 'Ó', 'Ô', 'Õ', 'Ö', 'Ø', 'Ō', 'Ŏ', 'Ő':
		return 'o'
	case 'ù', 'ú', 'û', 'ü', 'ũ', 'ū', 'ŭ', 'ů', 'ű', 'ų', 'Ù', 'Ú', 'Û', 'Ü', 'Ũ', 'Ū', 'Ŭ', 'Ů', 'Ű', 'Ų':
		return 'u'
	case 'ç', 'ć', 'ĉ', 'ċ', 'č', 'Ç', 'Ć', 'Ĉ', 'Ċ', 'Č':
		return 'c'
	case 'ñ', 'ń', 'Ñ', 'Ń':
		return 'n'
	case 'ý', 'ÿ', 'Ý', 'Ÿ':
		return 'y'
	case 'ś', 'ŝ', 'ş', 'š', 'Ś', 'Ŝ', 'Ş', 'Š':
		return 's'
	case 'ť', 'ţ', 'Ť', 'Ţ':
		return 't'
	case 'ź', 'ż', 'ž', 'Ź', 'Ż', 'Ž':
		return 'z'
	case 'ł', 'Ł':
		return 'l'
	case 'đ', 'Đ':
		return 'd'
	case 'ŕ', 'Ř', 'ř', 'Ŕ':
		return 'r'
	default:
		return r
	}
}

// entradaIndice é uma linha do catálogo já sanitizada (como a resposta SQL
// devolvia) acompanhada das chaves normalizadas de busca e da vigência crua.
type entradaIndice struct {
	item          Item
	codigoNorm    string
	descricaoNorm string
	inicio        string
	fim           string
	inicioValido  bool
}

func (e *entradaIndice) vigenteNaData(data string) bool {
	if !e.inicioValido {
		return false
	}
	fim := e.fim
	if fim == "" {
		fim = "9999-12-31"
	}
	return data >= e.inicio && data <= fim
}

// dominioIndice guarda as entradas de um domínio indexado (NCM, NBS,
// município) em ordem de código.
type dominioIndice struct {
	entradas []entradaIndice
}

// indiceCatalogo é o índice em memória dos domínios de busca textual
// detalhado na SPEC 0004. Construído uma única vez, sob demanda; o banco
// SQLite permanece somente leitura (nenhuma escrita no arquivo).
type indiceCatalogo struct {
	porDominio map[string]*dominioIndice
}

// garantirIndice constrói o índice no primeiro uso (sync.Once). Usa
// context.Background: o ctx cancelado da primeira chamada não pode
// envenenar o Once para as chamadas seguintes.
func (db *DB) garantirIndice() (*indiceCatalogo, error) {
	db.indiceOnce.Do(func() {
		db.indice, db.indiceErr = db.construirIndice()
	})
	return db.indice, db.indiceErr
}

func erroIndice(err error) error {
	return rtcclient.NewError(
		rtcclient.CodeCatalogoIndisponivel,
		"falha ao construir o índice de busca do catálogo: "+err.Error(),
		"Confirme a versão do banco oficial e o schema das tabelas NCM, NBS e MUNICIPIO.",
	)
}

func (db *DB) construirIndice() (*indiceCatalogo, error) {
	indice := &indiceCatalogo{porDominio: map[string]*dominioIndice{}}

	ncm, err := db.carregarLinhas(
		`SELECT NCM_CD, NCM_DESCRICAO, NCM_INICIO_VIGENCIA, COALESCE(NCM_FIM_VIGENCIA, '')
		 FROM NCM ORDER BY NCM_CD`,
		func(rows *sql.Rows) (linhaIndice, error) {
			var codigo, descricao, inicio, fim string
			if err := rows.Scan(&codigo, &descricao, &inicio, &fim); err != nil {
				return linhaIndice{}, err
			}
			return linhaIndice{
				item:         Item{Codigo: codigo, Descricao: sanitizarTexto(descricao)},
				inicio:       inicio,
				fim:          fim,
				inicioValido: true,
			}, nil
		})
	if err != nil {
		return nil, erroIndice(err)
	}
	indice.porDominio[DominioNCM] = montarDominioIndice(ncm)

	nbs, err := db.carregarLinhas(
		`SELECT NBS_CD, NBS_DESCRICAO, NBS_LC_116, NBS_INICIO_VIGENCIA, COALESCE(NBS_FIM_VIGENCIA, '')
		 FROM NBS ORDER BY NBS_CD`,
		func(rows *sql.Rows) (linhaIndice, error) {
			var codigo, descricao, inicio, fim string
			var lc116 any
			if err := rows.Scan(&codigo, &descricao, &lc116, &inicio, &fim); err != nil {
				return linhaIndice{}, err
			}
			extras := sanitizarExtras(map[string]any{"lc116": lc116})
			return linhaIndice{
				item:         Item{Codigo: codigo, Descricao: sanitizarTexto(descricao), Extras: extras},
				inicio:       inicio,
				fim:          fim,
				inicioValido: true,
			}, nil
		})
	if err != nil {
		return nil, erroIndice(err)
	}
	indice.porDominio[DominioNBS] = montarDominioIndice(nbs)

	municipios, err := db.carregarLinhas(
		`SELECT CAST(m.MUNI_CD AS TEXT), m.MUNI_NOME, u.UF_SIGLA, CAST(m.MUNI_UF_CD AS TEXT),
		        m.MUNI_INICIO_VIGENCIA, COALESCE(m.MUNI_FIM_VIGENCIA, '')
		 FROM MUNICIPIO m JOIN UF u ON u.UF_CD = m.MUNI_UF_CD
		 ORDER BY CAST(m.MUNI_CD AS TEXT)`,
		func(rows *sql.Rows) (linhaIndice, error) {
			var codigo, nome, uf, codigoUf, inicio, fim string
			if err := rows.Scan(&codigo, &nome, &uf, &codigoUf, &inicio, &fim); err != nil {
				return linhaIndice{}, err
			}
			extras := sanitizarExtras(map[string]any{"uf": uf, "codigoUf": codigoUf})
			return linhaIndice{
				item:         Item{Codigo: codigo, Descricao: sanitizarTexto(nome), Extras: extras},
				inicio:       inicio,
				fim:          fim,
				inicioValido: true,
			}, nil
		})
	if err != nil {
		return nil, erroIndice(err)
	}
	indice.porDominio[DominioMunicipio] = montarDominioIndice(municipios)

	return indice, nil
}

type linhaIndice struct {
	item         Item
	inicio       string
	fim          string
	inicioValido bool
}

func montarDominioIndice(linhas []linhaIndice) *dominioIndice {
	entradas := make([]entradaIndice, len(linhas))
	for i, linha := range linhas {
		item := linha.item
		if linha.inicioValido && linha.inicio != "" {
			item.Vigencia = &Vigencia{Inicio: linha.inicio, Fim: linha.fim}
		}
		entradas[i] = entradaIndice{
			item:          item,
			codigoNorm:    normalizarParaBusca(item.Codigo),
			descricaoNorm: normalizarParaBusca(item.Descricao),
			inicio:        linha.inicio,
			fim:           linha.fim,
			inicioValido:  linha.inicioValido,
		}
	}
	return &dominioIndice{entradas: entradas}
}

func (db *DB) carregarLinhas(query string, ler func(*sql.Rows) (linhaIndice, error)) ([]linhaIndice, error) {
	rows, err := db.conn.QueryContext(context.Background(), query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var linhas []linhaIndice
	for rows.Next() {
		linha, err := ler(rows)
		if err != nil {
			return nil, err
		}
		linhas = append(linhas, linha)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return linhas, nil
}

// rankEntrada devolve o nível de correspondência da entrada normalizada
// contra o termo normalizado, ou -1 quando não casa. Níveis (SPEC 0004):
// exato > prefixo de código > início da descrição > início de palavra >
// contém. O início de palavra fica entre o início e o contém para manter
// a ordem já vigente (ex.: "Cervejas..." antes de "-- Cerveja...").
func rankEntrada(codigoNorm, descricaoNorm, termoNorm string) int {
	switch {
	case codigoNorm == termoNorm || descricaoNorm == termoNorm:
		return 0
	case strings.HasPrefix(codigoNorm, termoNorm):
		return 1
	case strings.HasPrefix(descricaoNorm, termoNorm):
		return 2
	case inicioDePalavra(descricaoNorm, termoNorm):
		return 3
	case strings.Contains(descricaoNorm, termoNorm) || strings.Contains(codigoNorm, termoNorm):
		return 4
	default:
		return -1
	}
}

type candidatoIndice struct {
	entrada int
	rank    int
}

// buscarNoIndice busca nos domínios indexados (NCM, NBS, município) varrendo
// as entradas em memória já normalizadas. Não toca o .db além da leitura
// inicial do índice.
func (db *DB) buscarNoIndice(ctx context.Context, dominio, termo, data string, limite int) ([]Item, error) {
	indice, err := db.garantirIndice()
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dom := indice.porDominio[dominio]
	if dom == nil {
		return nil, erroIndice(erroTexto("domínio sem índice: " + dominio))
	}

	termoNorm := normalizarParaBusca(termo)
	if termoNorm == "" {
		return nil, nil
	}

	var candidatos []candidatoIndice
	for i := range dom.entradas {
		entrada := &dom.entradas[i]
		if !entrada.vigenteNaData(data) {
			continue
		}
		rank := rankEntrada(entrada.codigoNorm, entrada.descricaoNorm, termoNorm)
		if rank < 0 {
			continue
		}
		candidatos = append(candidatos, candidatoIndice{entrada: i, rank: rank})
	}

	sort.Slice(candidatos, func(a, b int) bool {
		ca, cb := candidatos[a], candidatos[b]
		if ca.rank != cb.rank {
			return ca.rank < cb.rank
		}
		return dom.entradas[ca.entrada].item.Codigo < dom.entradas[cb.entrada].item.Codigo
	})
	if len(candidatos) > limite {
		candidatos = candidatos[:limite]
	}

	itens := make([]Item, 0, len(candidatos))
	for _, candidato := range candidatos {
		itens = append(itens, clonarItem(dom.entradas[candidato.entrada].item))
	}
	return itens, nil
}

// clonarItem devolve cópia rasa do item com Extras e Vigencia clonados,
// para que quem recebe o resultado não compartilhe estado com o índice.
func clonarItem(item Item) Item {
	if item.Extras != nil {
		extras := make(map[string]any, len(item.Extras))
		for chave, valor := range item.Extras {
			extras[chave] = valor
		}
		item.Extras = extras
	}
	if item.Vigencia != nil {
		vigencia := *item.Vigencia
		item.Vigencia = &vigencia
	}
	return item
}

type erroTexto string

func (e erroTexto) Error() string { return string(e) }

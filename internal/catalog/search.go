package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

// Domínios aceitos por rtc_buscar, exatamente como na SPEC 0003.
const (
	DominioNCM              = "ncm"
	DominioNBS              = "nbs"
	DominioMunicipio        = "municipio"
	DominioUF               = "uf"
	DominioAtividadeSimples = "atividade-simples"
	DominioCST              = "cst"
	DominioCClassTrib       = "cclasstrib"
	DominioFundamentacao    = "fundamentacao"
	DominioAliquota         = "aliquota"
	DominioReducao          = "reducao"
	DominioVersaoBase       = "versao-base"
)

// Dominios lista os domínios do catálogo.
var Dominios = []string{
	DominioNCM,
	DominioNBS,
	DominioMunicipio,
	DominioUF,
	DominioAtividadeSimples,
	DominioCST,
	DominioCClassTrib,
	DominioFundamentacao,
	DominioAliquota,
	DominioReducao,
	DominioVersaoBase,
}

// Vigencia é o intervalo de validade devolvido junto de um item.
type Vigencia struct {
	Inicio string `json:"inicio"`
	Fim    string `json:"fim,omitempty"`
}

// Item é uma linha do catálogo exposta por rtc_buscar.
type Item struct {
	Codigo    string         `json:"codigo"`
	Descricao string         `json:"descricao"`
	Extras    map[string]any `json:"extras,omitempty"`
	Vigencia  *Vigencia      `json:"vigencia,omitempty"`
}

// BuscaResult é o resultado de rtc_buscar.
type BuscaResult struct {
	Data    string `json:"data"`
	Dominio string `json:"dominio"`
	Termo   string `json:"termo"`
	Itens   []Item `json:"itens"`
	Total   int    `json:"total"`
	Dica    string `json:"dica,omitempty"`
}

// DefaultLimite e LimiteMaximo seguem a SPEC 0003.
const (
	DefaultLimite = 8
	LimiteMaximo  = 50
)

// Buscar faz a busca textual no domínio informado, filtrando vigência quando a
// tabela tem data. O ranking é: código exato > prefixo de código > início da
// descrição > contém.
func (db *DB) Buscar(ctx context.Context, dominio, termo, data string, limite int) (BuscaResult, error) {
	dominio = strings.ToLower(strings.TrimSpace(dominio))
	termo = strings.TrimSpace(termo)
	if termo == "" {
		return BuscaResult{}, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"campo 'termo' obrigatório",
			"Informe o texto a buscar (ex.: 'cerveja' para dominio='ncm').",
		)
	}
	if limite <= 0 {
		limite = DefaultLimite
	}
	if limite > LimiteMaximo {
		limite = LimiteMaximo
	}
	data = normalizarData(data)

	result := BuscaResult{Data: data, Dominio: dominio, Termo: termo}
	var itens []Item
	var err error

	switch dominio {
	case DominioNCM:
		itens, err = db.searchOne(ctx, termo, data, limite, searchSpec{
			from:   "NCM",
			code:   "NCM_CD",
			desc:   "NCM_DESCRICAO",
			extras: "'{}'",
			selIni: "NCM_INICIO_VIGENCIA",
			selFim: "NCM_FIM_VIGENCIA",
			vigencias: []vigenciaCond{
				{"NCM_INICIO_VIGENCIA", "NCM_FIM_VIGENCIA"},
			},
		})
	case DominioNBS:
		itens, err = db.searchOne(ctx, termo, data, limite, searchSpec{
			from:   "NBS",
			code:   "NBS_CD",
			desc:   "NBS_DESCRICAO",
			extras: "json_object('lc116', NBS_LC_116)",
			selIni: "NBS_INICIO_VIGENCIA",
			selFim: "NBS_FIM_VIGENCIA",
			vigencias: []vigenciaCond{
				{"NBS_INICIO_VIGENCIA", "NBS_FIM_VIGENCIA"},
			},
		})
	case DominioMunicipio:
		itens, err = db.searchOne(ctx, termo, data, limite, searchSpec{
			from:   "MUNICIPIO m JOIN UF u ON u.UF_CD = m.MUNI_UF_CD",
			code:   "CAST(m.MUNI_CD AS TEXT)",
			desc:   "m.MUNI_NOME",
			extras: "json_object('uf', u.UF_SIGLA, 'codigoUf', CAST(m.MUNI_UF_CD AS TEXT))",
			selIni: "m.MUNI_INICIO_VIGENCIA",
			selFim: "m.MUNI_FIM_VIGENCIA",
			vigencias: []vigenciaCond{
				{"m.MUNI_INICIO_VIGENCIA", "m.MUNI_FIM_VIGENCIA"},
			},
		})
	case DominioUF:
		itens, err = db.searchOne(ctx, termo, data, limite, searchSpec{
			from:   "UF",
			code:   "CAST(UF_CD AS TEXT)",
			desc:   "UF_NOME",
			extras: "json_object('sigla', UF_SIGLA)",
		})
	case DominioAtividadeSimples:
		itens, err = db.searchOne(ctx, termo, data, limite, searchSpec{
			from:   "ATIVIDADE_SIMPLES_NACIONAL",
			code:   "ATSN_CATIVSN",
			desc:   "ATSN_DESCRICAO",
			extras: "json_object('rotulo', ATSN_ROTULO, 'rotuloCurto', ATSN_ROTULO_CURTO, 'anexoSemFatorR', ATSN_ANEXO_SEM_FATOR_R, 'anexoComFatorR', ATSN_ANEXO_COM_FATOR_R, 'naoTributavel', ATSN_IN_NAO_TRIBUTAVEL, 'issNoSimples', ATSN_IN_ISS_NO_SIMPLES)",
			selIni: "ATSN_INICIO_VIGENCIA",
			selFim: "ATSN_FIM_VIGENCIA",
			vigencias: []vigenciaCond{
				{"ATSN_INICIO_VIGENCIA", "ATSN_FIM_VIGENCIA"},
			},
		})
	case DominioCST:
		itens, err = db.searchOne(ctx, termo, data, limite, searchSpec{
			from:   "SITUACAO_TRIBUTARIA",
			code:   "SITR_CD",
			desc:   "SITR_DESCRICAO",
			extras: "json_object('indGibsCbs', SITR_IND_GIBSCBS, 'indGibsCbsMono', SITR_IND_GIBSCBSMONO, 'indReducao', SITR_IND_GRED)",
			selIni: "SITR_INICIO_VIGENCIA",
			selFim: "SITR_FIM_VIGENCIA",
			vigencias: []vigenciaCond{
				{"SITR_INICIO_VIGENCIA", "SITR_FIM_VIGENCIA"},
			},
		})
	case DominioCClassTrib:
		itens, err = db.searchOne(ctx, termo, data, limite, searchSpec{
			from:   "CLASSIFICACAO_TRIBUTARIA c JOIN SITUACAO_TRIBUTARIA s ON s.SITR_ID = c.CLTR_SITR_ID",
			code:   "c.CLTR_CD",
			desc:   "c.CLTR_DESCRICAO",
			extras: "json_object('cst', s.SITR_CD, 'cstDescricao', s.SITR_DESCRICAO, 'tipoAliquota', c.CLTR_TIPO_ALIQUOTA, 'nomenclatura', c.CLTR_NOMENCLATURA)",
			selIni: "c.CLTR_INICIO_VIGENCIA",
			selFim: "c.CLTR_FIM_VIGENCIA",
			vigencias: []vigenciaCond{
				{"c.CLTR_INICIO_VIGENCIA", "c.CLTR_FIM_VIGENCIA"},
				{"s.SITR_INICIO_VIGENCIA", "s.SITR_FIM_VIGENCIA"},
			},
		})
	case DominioFundamentacao:
		itens, err = db.searchOne(ctx, termo, data, limite, searchSpec{
			from:   "FUNDAMENTACAO_LEGAL",
			code:   "CAST(FDLG_ID AS TEXT)",
			desc:   "FDLG_TEXTO_CURTO",
			extras: "json_object('referencia', FDLG_REFERENCIA_NORMATIVA)",
			selIni: "FDLG_INICIO_VIGENCIA",
			selFim: "FDLG_FIM_VIGENCIA",
			vigencias: []vigenciaCond{
				{"FDLG_INICIO_VIGENCIA", "FDLG_FIM_VIGENCIA"},
			},
		})
	case DominioAliquota:
		itens, err = db.buscarAliquotas(ctx, termo, data, limite)
	case DominioReducao:
		itens, err = db.searchOne(ctx, termo, data, limite, searchSpec{
			from:   "PERCENTUAL_REDUCAO p JOIN CLASSIFICACAO_TRIBUTARIA c ON c.CLTR_ID = p.PERE_CLTR_ID JOIN TRIBUTO t ON t.TBTO_ID = p.PERE_TBTO_ID",
			code:   "c.CLTR_CD || '/' || t.TBTO_SIGLA",
			desc:   "c.CLTR_DESCRICAO",
			extras: "json_object('percentual', CAST(p.PERE_VALOR AS TEXT), 'tributo', t.TBTO_NOME, 'sigla', t.TBTO_SIGLA, 'cclassTrib', c.CLTR_CD)",
			selIni: "p.PERE_INICIO_VIGENCIA",
			selFim: "p.PERE_FIM_VIGENCIA",
			vigencias: []vigenciaCond{
				{"p.PERE_INICIO_VIGENCIA", "p.PERE_FIM_VIGENCIA"},
				{"c.CLTR_INICIO_VIGENCIA", "c.CLTR_FIM_VIGENCIA"},
				{"t.TBTO_INICIO_VIGENCIA", "t.TBTO_FIM_VIGENCIA"},
			},
		})
	case DominioVersaoBase:
		itens, err = db.searchOne(ctx, termo, data, limite, searchSpec{
			from:   "VERSAO_BASE_DADO",
			code:   "VRBD_VERSAO_BASE_DADO",
			desc:   "VRBD_DESCRICAO",
			extras: "json_object('data', VRBD_DATA)",
		})
	default:
		return BuscaResult{}, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"domínio inválido: "+dominio,
			"Use um destes domínios: "+strings.Join(Dominios, ", ")+".",
		)
	}
	if err != nil {
		return BuscaResult{}, err
	}

	result.Itens = itens
	result.Total = len(itens)
	if len(itens) == 0 {
		result.Dica = dicaSemResultado(dominio, termo)
	}
	return result, nil
}

type vigenciaCond struct {
	inicio string
	fim    string
}

type searchSpec struct {
	from      string
	code      string
	desc      string
	extras    string
	selIni    string
	selFim    string
	vigencias []vigenciaCond
}

func (db *DB) searchOne(ctx context.Context, termo, data string, limite int, spec searchSpec) ([]Item, error) {
	itens, err := db.searchLimit(ctx, termo, data, limite, spec)
	if err != nil {
		return nil, err
	}
	return itens, nil
}

func (db *DB) searchLimit(ctx context.Context, termo, data string, limite int, spec searchSpec) ([]Item, error) {
	lowerTerm := strings.ToLower(termo)
	prefixo := escapeLike(lowerTerm) + "%"
	contem := "%" + escapeLike(lowerTerm) + "%"

	selIni, selFim := "''", "''"
	if spec.selIni != "" {
		selIni = spec.selIni
	}
	if spec.selFim != "" {
		selFim = "COALESCE(NULLIF(" + spec.selFim + ", ''), '')"
	}
	extras := spec.extras
	if extras == "" {
		extras = "'{}'"
	}

	// LIKE do SQLite já é case-insensitive para ASCII; evitar lower() em toda
	// a coluna mantém a busca dentro do orçamento de latência da SPEC.
	where := []string{fmt.Sprintf(
		"(%s = ? COLLATE NOCASE OR %s LIKE ? ESCAPE '\\' OR %s LIKE ? ESCAPE '\\' OR %s LIKE ? ESCAPE '\\' OR %s LIKE ? ESCAPE '\\')",
		spec.code, spec.code, spec.desc, spec.desc, spec.code,
	)}
	args := []any{termo, prefixo, prefixo, contem, contem}

	for _, v := range spec.vigencias {
		where = append(where, fmt.Sprintf(
			"(? BETWEEN %s AND COALESCE(NULLIF(%s, ''), '9999-12-31'))", v.inicio, v.fim,
		))
		args = append(args, data)
	}

	query := fmt.Sprintf(
		"SELECT %s AS codigo, %s AS descricao, %s AS extras, %s AS vig_ini, %s AS vig_fim FROM %s WHERE %s",
		spec.code, spec.desc, extras, selIni, selFim, spec.from, strings.Join(where, " AND "),
	)

	rows, err := db.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeCatalogoIndisponivel,
			"falha na busca do catálogo: "+err.Error(),
			"Confirme a versão do banco oficial e o schema das tabelas usadas.",
		)
	}
	defer rows.Close()

	var itens []Item
	for rows.Next() {
		var item Item
		var extras, ini, fim sql.NullString
		if err := rows.Scan(&item.Codigo, &item.Descricao, &extras, &ini, &fim); err != nil {
			return nil, rtcclient.NewError(
				rtcclient.CodeCatalogoIndisponivel,
				"falha ao ler resultado do catálogo: "+err.Error(),
				"Confirme a versão do banco oficial e o schema das tabelas usadas.",
			)
		}
		item.Descricao = sanitizarTexto(item.Descricao)
		if extras.Valid && extras.String != "" && extras.String != "{}" {
			if err := json.Unmarshal([]byte(extras.String), &item.Extras); err != nil {
				return nil, rtcclient.NewError(
					rtcclient.CodeCatalogoIndisponivel,
					"extras do catálogo não são JSON válido: "+err.Error(),
					"Confirme a versão do banco oficial.",
				)
			}
			item.Extras = sanitizarExtras(item.Extras)
		}
		if ini.Valid && ini.String != "" {
			item.Vigencia = &Vigencia{Inicio: ini.String, Fim: fim.String}
		}
		itens = append(itens, item)
	}
	if err := rows.Err(); err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeCatalogoIndisponivel,
			"falha ao percorrer resultado do catálogo: "+err.Error(),
			"Confirme a versão do banco oficial.",
		)
	}

	sort.SliceStable(itens, func(i, j int) bool {
		ri, rj := rankItem(itens[i], lowerTerm), rankItem(itens[j], lowerTerm)
		if ri != rj {
			return ri < rj
		}
		return itens[i].Codigo < itens[j].Codigo
	})
	if len(itens) > limite {
		itens = itens[:limite]
	}
	return itens, nil
}

func (db *DB) buscarAliquotas(ctx context.Context, termo, data string, limite int) ([]Item, error) {
	specs := []searchSpec{
		{
			from:   "ALIQUOTA_REFERENCIA a JOIN TRIBUTO t ON t.TBTO_ID = a.ALRE_TBTO_ID",
			code:   "t.TBTO_SIGLA",
			desc:   "t.TBTO_NOME",
			extras: "json_object('valor', CAST(a.ALRE_VALOR AS TEXT), 'tabela', 'ALIQUOTA_REFERENCIA', 'ente', t.TBTO_ENTE_FEDERATIVO)",
			selIni: "a.ALRE_INICIO_VIGENCIA",
			selFim: "a.ALRE_FIM_VIGENCIA",
			vigencias: []vigenciaCond{
				{"a.ALRE_INICIO_VIGENCIA", "a.ALRE_FIM_VIGENCIA"},
				{"t.TBTO_INICIO_VIGENCIA", "t.TBTO_FIM_VIGENCIA"},
			},
		},
		{
			from:   "ALIQUOTA_AD_VALOREM a JOIN TRIBUTO t ON t.TBTO_ID = a.AADV_TBTO_ID",
			code:   "t.TBTO_SIGLA",
			desc:   "t.TBTO_NOME",
			extras: "json_object('valor', CAST(a.AADV_VALOR AS TEXT), 'tabela', 'ALIQUOTA_AD_VALOREM', 'ente', t.TBTO_ENTE_FEDERATIVO)",
			selIni: "a.AADV_INICIO_VIGENCIA",
			selFim: "a.AADV_FIM_VIGENCIA",
			vigencias: []vigenciaCond{
				{"a.AADV_INICIO_VIGENCIA", "a.AADV_FIM_VIGENCIA"},
				{"t.TBTO_INICIO_VIGENCIA", "t.TBTO_FIM_VIGENCIA"},
			},
		},
		{
			from:   "ALIQUOTA_AD_REM a JOIN TRIBUTO t ON t.TBTO_ID = a.AARE_TBTO_ID",
			code:   "t.TBTO_SIGLA",
			desc:   "t.TBTO_NOME",
			extras: "json_object('valor', CAST(a.AARE_VALOR AS TEXT), 'tabela', 'ALIQUOTA_AD_REM', 'ente', t.TBTO_ENTE_FEDERATIVO, 'unidadeMedida', CAST(a.AARE_UNMD_ID AS TEXT))",
			selIni: "a.AARE_INICIO_VIGENCIA",
			selFim: "a.AARE_FIM_VIGENCIA",
			vigencias: []vigenciaCond{
				{"a.AARE_INICIO_VIGENCIA", "a.AARE_FIM_VIGENCIA"},
				{"t.TBTO_INICIO_VIGENCIA", "t.TBTO_FIM_VIGENCIA"},
			},
		},
	}

	var todos []Item
	for _, spec := range specs {
		itens, err := db.searchLimit(ctx, termo, data, limite, spec)
		if err != nil {
			return nil, err
		}
		todos = append(todos, itens...)
	}

	lowerTerm := strings.ToLower(termo)
	sort.SliceStable(todos, func(i, j int) bool {
		ri, rj := rankItem(todos[i], lowerTerm), rankItem(todos[j], lowerTerm)
		if ri != rj {
			return ri < rj
		}
		return todos[i].Codigo < todos[j].Codigo
	})
	if len(todos) > limite {
		todos = todos[:limite]
	}
	return todos, nil
}

// rankItem ordena por correspondência exata, prefixo, início de palavra e
// contém. O empate é resolvido pelo código crescente em quem chama.
func rankItem(item Item, lowerTerm string) int {
	codigo := strings.ToLower(item.Codigo)
	descricao := strings.ToLower(item.Descricao)
	switch {
	case codigo == lowerTerm || descricao == lowerTerm:
		return 0
	case strings.HasPrefix(codigo, lowerTerm) || strings.HasPrefix(descricao, lowerTerm):
		return 1
	case inicioDePalavra(descricao, lowerTerm):
		return 2
	case strings.Contains(descricao, lowerTerm) || strings.Contains(codigo, lowerTerm):
		return 3
	default:
		return 9
	}
}

func inicioDePalavra(texto, termo string) bool {
	if termo == "" {
		return false
	}
	for offset := 0; offset < len(texto); {
		i := strings.Index(texto[offset:], termo)
		if i < 0 {
			return false
		}
		pos := offset + i
		if pos == 0 {
			return true
		}
		anterior, _ := utf8.DecodeLastRuneInString(texto[:pos])
		if !unicode.IsLetter(anterior) && !unicode.IsDigit(anterior) {
			return true
		}
		offset = pos + len(termo)
		if offset >= len(texto) {
			return false
		}
	}
	return false
}

func dicaSemResultado(dominio, termo string) string {
	lower := strings.ToLower(termo)
	servico := strings.Contains(lower, "servi") || strings.Contains(lower, "serviço") || strings.Contains(lower, "servico")
	if dominio == DominioNCM && servico {
		return "Nenhum NCM casou; para serviços, use dominio:'nbs'."
	}
	if dominio == DominioNBS && !servico {
		return "Nenhum NBS casou; para bens, use dominio:'ncm'."
	}
	return "Nenhum item casou em '" + dominio + "'. Tente um termo mais curto ou confira os domínios: " + strings.Join(Dominios, ", ") + "."
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func normalizarData(data string) string {
	data = strings.TrimSpace(data)
	if data == "" {
		return time.Now().UTC().Format("2006-01-02")
	}
	return data
}

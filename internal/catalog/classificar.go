package catalog

import (
	"context"
	"database/sql"
	"sort"
	"strings"
	"unicode"

	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

// Reducao é um percentual de redução vigente por tributo.
type Reducao struct {
	Tributo    string    `json:"tributo"`
	Sigla      string    `json:"sigla"`
	Percentual string    `json:"percentual"`
	Vigencia   *Vigencia `json:"vigencia,omitempty"`
}

// Classificacao é o par CST/cClassTrib completo, com tratamento e reduções.
type Classificacao struct {
	CST                      string    `json:"cst"`
	CSTDescricao             string    `json:"cstDescricao"`
	CClassTrib               string    `json:"cclassTrib"`
	Descricao                string    `json:"descricao"`
	Tratamento               string    `json:"tratamento"`
	TipoAliquota             string    `json:"tipoAliquota"`
	ExigeGrupoDesoneracao    bool      `json:"exigeGrupoDesoneracao"`
	IncompativelComSuspensao bool      `json:"incompativelComSuspensao"`
	PossuiReducao            bool      `json:"possuiReducao"`
	Reducoes                 []Reducao `json:"reducoes"`
}

// ClassificarResult é o resultado de rtc_classificar_operacao.
type ClassificarResult struct {
	NCM       string          `json:"ncm,omitempty"`
	NBS       string          `json:"nbs,omitempty"`
	Descricao string          `json:"descricao,omitempty"`
	Data      string          `json:"data"`
	Itens     []Classificacao `json:"itens"`
	Total     int             `json:"total"`
}

// Classificar devolve as classificações completas vigentes para o NCM ou NBS.
// O mapa oficial usa prefixos (ex.: "2203" para o NCM 22030000); escolhemos o
// prefixo mais longo que casa com o código informado.
func (db *DB) Classificar(ctx context.Context, ncm, nbs, descricao, data string) (ClassificarResult, error) {
	ncm = strings.TrimSpace(ncm)
	nbs = strings.TrimSpace(nbs)
	if ncm == "" && nbs == "" {
		return ClassificarResult{}, rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"informe 'ncm' ou 'nbs'",
			"Exemplo: {\"ncm\":\"22030000\",\"descricao\":\"venda de cerveja\",\"data\":\"2027-03-15\"}.",
		)
	}
	data = normalizarData(data)
	result := ClassificarResult{NCM: ncm, NBS: nbs, Descricao: descricao, Data: data}

	var prefixo string
	var err error
	if ncm != "" {
		prefixo, err = db.prefixoAplicavel(ctx, "NCM_APLICAVEL", "NCMA_NCM_CD", "NCMA_INICIO_VIGENCIA", "NCMA_FIM_VIGENCIA", ncm, data)
	} else {
		prefixo, err = db.prefixoAplicavel(ctx, "NBS_APLICAVEL", "NBSA_NBS_CD", "NBSA_INICIO_VIGENCIA", "NBSA_FIM_VIGENCIA", nbs, data)
	}
	if err != nil {
		return ClassificarResult{}, err
	}
	if prefixo == "" {
		if nbs != "" {
			cltrs, err := db.classificacoesPorNBS(ctx, nbs, data)
			if err != nil {
				return ClassificarResult{}, err
			}
			reducoes, err := db.reducoesDoNBS(ctx, nbs, data)
			if err != nil {
				return ClassificarResult{}, err
			}
			aplicarReducoes(cltrs, reducoes)
			sortPorAderencia(cltrs, descricao)
			result.Itens = make([]Classificacao, len(cltrs))
			for i, c := range cltrs {
				result.Itens[i] = c.Classificacao
			}
			result.Total = len(result.Itens)
		}
		return result, nil
	}

	cltrs, err := db.classificacoesDoPrefixo(ctx, ncm != "", prefixo, data)
	if err != nil {
		return ClassificarResult{}, err
	}
	reducoes, err := db.reducoesDoPrefixo(ctx, ncm != "", prefixo, data)
	if err != nil {
		return ClassificarResult{}, err
	}
	aplicarReducoes(cltrs, reducoes)

	sortPorAderencia(cltrs, descricao)
	result.Itens = make([]Classificacao, len(cltrs))
	for i, c := range cltrs {
		result.Itens[i] = c.Classificacao
	}
	result.Total = len(result.Itens)
	return result, nil
}

type classificacaoInterna struct {
	Classificacao
	cstID int
}

func (db *DB) prefixoAplicavel(ctx context.Context, tabela, codigo, inicio, fim, valor, data string) (string, error) {
	query := "SELECT " + codigo + " FROM " + tabela +
		" WHERE ? LIKE " + codigo + " || '%'" +
		" AND ? BETWEEN " + inicio + " AND COALESCE(NULLIF(" + fim + ", ''), '9999-12-31')" +
		" ORDER BY length(" + codigo + ") DESC LIMIT 1"
	var prefixo string
	err := db.conn.QueryRowContext(ctx, query, valor, data).Scan(&prefixo)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", rtcclient.NewError(
			rtcclient.CodeCatalogoIndisponivel,
			"falha ao resolver prefixo aplicável: "+err.Error(),
			"Confirme a versão do banco oficial e a tabela "+tabela+".",
		)
	}
	return prefixo, nil
}

func (db *DB) classificacoesDoPrefixo(ctx context.Context, ehNCM bool, prefixo, data string) ([]classificacaoInterna, error) {
	tabela, codigo, inicio, fim := "NBS_APLICAVEL", "NBSA_NBS_CD", "NBSA_INICIO_VIGENCIA", "NBSA_FIM_VIGENCIA"
	if ehNCM {
		tabela, codigo, inicio, fim = "NCM_APLICAVEL", "NCMA_NCM_CD", "NCMA_INICIO_VIGENCIA", "NCMA_FIM_VIGENCIA"
	}

	query := `
SELECT c.CLTR_ID, c.CLTR_CD, s.SITR_CD, s.SITR_DESCRICAO, c.CLTR_DESCRICAO, c.CLTR_TIPO_ALIQUOTA,
       COALESCE(t.TRTR_DESCRICAO, ''),
       COALESCE(t.TRTR_IN_EXIGE_GRUPO_DESONERACAO, 0),
       COALESCE(t.TRTR_IN_INCOMPATIVEL_COM_SUSPENSAO, 0),
       COALESCE(t.TRTR_IN_POSSUI_PERCENTUAL_REDUCAO, 0)
FROM ` + tabela + ` a
JOIN CLASSIFICACAO_TRIBUTARIA c ON c.CLTR_ID = a.` + cltrColumn(ehNCM) + `
JOIN SITUACAO_TRIBUTARIA s ON s.SITR_ID = c.CLTR_SITR_ID
LEFT JOIN TRATAMENTO_CLASSIFICACAO tc
       ON tc.TRCL_CLTR_ID = c.CLTR_ID
      AND ? BETWEEN tc.TRCL_INICIO_VIGENCIA AND COALESCE(NULLIF(tc.TRCL_FIM_VIGENCIA, ''), '9999-12-31')
LEFT JOIN TRATAMENTO_TRIBUTARIO t
       ON t.TRTR_ID = tc.TRCL_TRTR_ID
      AND ? BETWEEN t.TRTR_INICIO_VIGENCIA AND COALESCE(NULLIF(t.TRTR_FIM_VIGENCIA, ''), '9999-12-31')
WHERE a.` + codigo + ` = ?
  AND ? BETWEEN a.` + inicio + ` AND COALESCE(NULLIF(a.` + fim + `, ''), '9999-12-31')
  AND ? BETWEEN c.CLTR_INICIO_VIGENCIA AND COALESCE(NULLIF(c.CLTR_FIM_VIGENCIA, ''), '9999-12-31')
  AND ? BETWEEN s.SITR_INICIO_VIGENCIA AND COALESCE(NULLIF(s.SITR_FIM_VIGENCIA, ''), '9999-12-31')
ORDER BY s.SITR_CD, c.CLTR_CD`

	rows, err := db.conn.QueryContext(ctx, query, data, data, prefixo, data, data, data)
	if err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeCatalogoIndisponivel,
			"falha ao ler classificações: "+err.Error(),
			"Confirme a versão do banco oficial e o schema de CLASSIFICACAO_TRIBUTARIA.",
		)
	}
	return lerClassificacoes(rows)
}

func lerClassificacoes(rows *sql.Rows) ([]classificacaoInterna, error) {
	defer rows.Close()

	porID := map[int]classificacaoInterna{}
	var ordem []int
	for rows.Next() {
		var c classificacaoInterna
		var exige, incompat, possui int
		if err := rows.Scan(&c.cstID, &c.CClassTrib, &c.CST, &c.CSTDescricao, &c.Descricao, &c.TipoAliquota, &c.Tratamento, &exige, &incompat, &possui); err != nil {
			return nil, rtcclient.NewError(
				rtcclient.CodeCatalogoIndisponivel,
				"falha ao ler classificação: "+err.Error(),
				"Confirme a versão do banco oficial.",
			)
		}
		c.CSTDescricao = sanitizarTexto(c.CSTDescricao)
		c.Descricao = sanitizarTexto(c.Descricao)
		c.Tratamento = sanitizarTexto(c.Tratamento)
		c.ExigeGrupoDesoneracao = exige != 0
		c.IncompativelComSuspensao = incompat != 0
		c.PossuiReducao = possui != 0
		c.Reducoes = []Reducao{}
		if _, existe := porID[c.cstID]; existe {
			continue
		}
		porID[c.cstID] = c
		ordem = append(ordem, c.cstID)
	}
	if err := rows.Err(); err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeCatalogoIndisponivel,
			"falha ao percorrer classificações: "+err.Error(),
			"Confirme a versão do banco oficial.",
		)
	}

	itens := make([]classificacaoInterna, 0, len(ordem))
	for _, id := range ordem {
		itens = append(itens, porID[id])
	}
	return itens, nil
}

// classificacoesPorNBS cobre os NBS que não têm linha em NBS_APLICAVEL: a
// classificação vigente está em CLASSIF_NBS_INDOP_LC (mesma fonte do endpoint
// oficial de situações/classificações tributárias da NFS-e).
func (db *DB) classificacoesPorNBS(ctx context.Context, nbs, data string) ([]classificacaoInterna, error) {
	query := `
SELECT c.CLTR_ID, c.CLTR_CD, s.SITR_CD, s.SITR_DESCRICAO, c.CLTR_DESCRICAO, c.CLTR_TIPO_ALIQUOTA,
       COALESCE(t.TRTR_DESCRICAO, ''),
       COALESCE(t.TRTR_IN_EXIGE_GRUPO_DESONERACAO, 0),
       COALESCE(t.TRTR_IN_INCOMPATIVEL_COM_SUSPENSAO, 0),
       COALESCE(t.TRTR_IN_POSSUI_PERCENTUAL_REDUCAO, 0)
FROM CLASSIF_NBS_INDOP_LC a
JOIN CLASSIFICACAO_TRIBUTARIA c ON c.CLTR_ID = a.CNIL_CLTR_ID
JOIN SITUACAO_TRIBUTARIA s ON s.SITR_ID = c.CLTR_SITR_ID
LEFT JOIN TRATAMENTO_CLASSIFICACAO tc
       ON tc.TRCL_CLTR_ID = c.CLTR_ID
      AND ? BETWEEN tc.TRCL_INICIO_VIGENCIA AND COALESCE(NULLIF(tc.TRCL_FIM_VIGENCIA, ''), '9999-12-31')
LEFT JOIN TRATAMENTO_TRIBUTARIO t
       ON t.TRTR_ID = tc.TRCL_TRTR_ID
      AND ? BETWEEN t.TRTR_INICIO_VIGENCIA AND COALESCE(NULLIF(t.TRTR_FIM_VIGENCIA, ''), '9999-12-31')
WHERE a.CNIL_NBS_CD = ?
  AND ? BETWEEN a.CNIL_INICIO_VIGENCIA AND COALESCE(NULLIF(a.CNIL_FIM_VIGENCIA, ''), '9999-12-31')
  AND ? BETWEEN c.CLTR_INICIO_VIGENCIA AND COALESCE(NULLIF(c.CLTR_FIM_VIGENCIA, ''), '9999-12-31')
  AND ? BETWEEN s.SITR_INICIO_VIGENCIA AND COALESCE(NULLIF(s.SITR_FIM_VIGENCIA, ''), '9999-12-31')
ORDER BY s.SITR_CD, c.CLTR_CD`

	rows, err := db.conn.QueryContext(ctx, query, data, data, nbs, data, data, data)
	if err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeCatalogoIndisponivel,
			"falha ao ler classificações do NBS: "+err.Error(),
			"Confirme a versão do banco oficial e o schema de CLASSIF_NBS_INDOP_LC.",
		)
	}
	return lerClassificacoes(rows)
}

func cltrColumn(ehNCM bool) string {
	if ehNCM {
		return "NCMA_CLTR_ID"
	}
	return "NBSA_CLTR_ID"
}

func aplicarReducoes(cltrs []classificacaoInterna, reducoes map[int][]Reducao) {
	for i := range cltrs {
		if r, ok := reducoes[cltrs[i].cstID]; ok {
			cltrs[i].Reducoes = r
			cltrs[i].PossuiReducao = true
		}
	}
}

func (db *DB) reducoesDoPrefixo(ctx context.Context, ehNCM bool, prefixo, data string) (map[int][]Reducao, error) {
	tabela, codigo, inicio, fim := "NBS_APLICAVEL", "NBSA_NBS_CD", "NBSA_INICIO_VIGENCIA", "NBSA_FIM_VIGENCIA"
	if ehNCM {
		tabela, codigo, inicio, fim = "NCM_APLICAVEL", "NCMA_NCM_CD", "NCMA_INICIO_VIGENCIA", "NCMA_FIM_VIGENCIA"
	}
	query := `
SELECT p.PERE_CLTR_ID, t.TBTO_NOME, t.TBTO_SIGLA, CAST(p.PERE_VALOR AS TEXT),
       p.PERE_INICIO_VIGENCIA, p.PERE_FIM_VIGENCIA
FROM PERCENTUAL_REDUCAO p
JOIN TRIBUTO t ON t.TBTO_ID = p.PERE_TBTO_ID
JOIN CLASSIFICACAO_TRIBUTARIA c ON c.CLTR_ID = p.PERE_CLTR_ID
WHERE c.CLTR_ID IN (
        SELECT a.` + cltrColumn(ehNCM) + ` FROM ` + tabela + ` a
        WHERE a.` + codigo + ` = ?
          AND ? BETWEEN a.` + inicio + ` AND COALESCE(NULLIF(a.` + fim + `, ''), '9999-12-31')
      )
  AND ? BETWEEN p.PERE_INICIO_VIGENCIA AND COALESCE(NULLIF(p.PERE_FIM_VIGENCIA, ''), '9999-12-31')
  AND ? BETWEEN c.CLTR_INICIO_VIGENCIA AND COALESCE(NULLIF(c.CLTR_FIM_VIGENCIA, ''), '9999-12-31')
  AND ? BETWEEN t.TBTO_INICIO_VIGENCIA AND COALESCE(NULLIF(t.TBTO_FIM_VIGENCIA, ''), '9999-12-31')
ORDER BY p.PERE_CLTR_ID, t.TBTO_SIGLA`

	return db.reducoesPorConsulta(ctx, query, prefixo, data, data, data, data)
}

// reducoesDoNBS carrega as reduções das classificações ligadas ao NBS em
// CLASSIF_NBS_INDOP_LC, o mesmo fallback usado quando não há linha em
// NBS_APLICAVEL.
func (db *DB) reducoesDoNBS(ctx context.Context, nbs, data string) (map[int][]Reducao, error) {
	query := `
SELECT p.PERE_CLTR_ID, t.TBTO_NOME, t.TBTO_SIGLA, CAST(p.PERE_VALOR AS TEXT),
       p.PERE_INICIO_VIGENCIA, p.PERE_FIM_VIGENCIA
FROM PERCENTUAL_REDUCAO p
JOIN TRIBUTO t ON t.TBTO_ID = p.PERE_TBTO_ID
JOIN CLASSIFICACAO_TRIBUTARIA c ON c.CLTR_ID = p.PERE_CLTR_ID
WHERE c.CLTR_ID IN (
        SELECT a.CNIL_CLTR_ID FROM CLASSIF_NBS_INDOP_LC a
        WHERE a.CNIL_NBS_CD = ?
          AND ? BETWEEN a.CNIL_INICIO_VIGENCIA AND COALESCE(NULLIF(a.CNIL_FIM_VIGENCIA, ''), '9999-12-31')
      )
  AND ? BETWEEN p.PERE_INICIO_VIGENCIA AND COALESCE(NULLIF(p.PERE_FIM_VIGENCIA, ''), '9999-12-31')
  AND ? BETWEEN c.CLTR_INICIO_VIGENCIA AND COALESCE(NULLIF(c.CLTR_FIM_VIGENCIA, ''), '9999-12-31')
  AND ? BETWEEN t.TBTO_INICIO_VIGENCIA AND COALESCE(NULLIF(t.TBTO_FIM_VIGENCIA, ''), '9999-12-31')
ORDER BY p.PERE_CLTR_ID, t.TBTO_SIGLA`

	return db.reducoesPorConsulta(ctx, query, nbs, data, data, data, data)
}

func (db *DB) reducoesPorConsulta(ctx context.Context, query string, args ...any) (map[int][]Reducao, error) {
	rows, err := db.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeCatalogoIndisponivel,
			"falha ao ler percentuais de redução: "+err.Error(),
			"Confirme a versão do banco oficial e a tabela PERCENTUAL_REDUCAO.",
		)
	}
	defer rows.Close()

	porCLTR := map[int][]Reducao{}
	for rows.Next() {
		var cltrID int
		var tributo, sigla, percentual string
		var ini, fim sql.NullString
		if err := rows.Scan(&cltrID, &tributo, &sigla, &percentual, &ini, &fim); err != nil {
			return nil, rtcclient.NewError(
				rtcclient.CodeCatalogoIndisponivel,
				"falha ao ler redução: "+err.Error(),
				"Confirme a versão do banco oficial.",
			)
		}
		r := Reducao{Tributo: sanitizarTexto(tributo), Sigla: sanitizarTexto(sigla), Percentual: percentual}
		if ini.Valid && ini.String != "" {
			r.Vigencia = &Vigencia{Inicio: ini.String, Fim: fim.String}
		}
		porCLTR[cltrID] = append(porCLTR[cltrID], r)
	}
	if err := rows.Err(); err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeCatalogoIndisponivel,
			"falha ao percorrer reduções: "+err.Error(),
			"Confirme a versão do banco oficial.",
		)
	}
	return porCLTR, nil
}

func sortPorAderencia(itens []classificacaoInterna, descricao string) {
	alvo := normalizarTexto(descricao)
	tokens := strings.Fields(alvo)
	pontuar := func(c classificacaoInterna) int {
		if alvo == "" {
			return 0
		}
		candidato := normalizarTexto(c.Descricao + " " + c.Tratamento)
		score := 0
		if strings.Contains(candidato, alvo) {
			score += 1000
		}
		for _, token := range tokens {
			if len([]rune(token)) < 3 {
				continue
			}
			if strings.Contains(candidato, token) {
				score += 10
			}
		}
		return score
	}
	sort.SliceStable(itens, func(i, j int) bool {
		si, sj := pontuar(itens[i]), pontuar(itens[j])
		if si != sj {
			return si > sj
		}
		if itens[i].CST != itens[j].CST {
			return itens[i].CST < itens[j].CST
		}
		return itens[i].CClassTrib < itens[j].CClassTrib
	})
}

func normalizarTexto(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	espaco := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			espaco = false
			continue
		}
		if !espaco {
			b.WriteByte(' ')
			espaco = true
		}
	}
	return strings.TrimSpace(b.String())
}

package catalog

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	rtcclient "github.com/leo-gargitter/calculadora-rtc-mcp/internal/rtc"
)

// Periodo descreve um intervalo em que há alíquota de referência.
type Periodo struct {
	Inicio string `json:"inicio"`
	Fim    string `json:"fim,omitempty"`
}

// AliquotaItem é uma alíquota com a vigência explícita.
type AliquotaItem struct {
	Tributo  string   `json:"tributo"`
	Sigla    string   `json:"sigla"`
	Valor    string   `json:"valor"`
	Origem   string   `json:"origem"`
	Vigencia Vigencia `json:"vigencia"`
}

// EnteAliquotas reúne as alíquotas de um ente federativo.
type EnteAliquotas struct {
	Ente                string         `json:"ente"`
	Codigo              string         `json:"codigo,omitempty"`
	Nome                string         `json:"nome,omitempty"`
	UF                  string         `json:"uf,omitempty"`
	Disponivel          bool           `json:"disponivel"`
	Aliquotas           []AliquotaItem `json:"aliquotas,omitempty"`
	Motivo              string         `json:"motivo,omitempty"`
	PeriodosDisponiveis []Periodo      `json:"periodosDisponiveis,omitempty"`
}

// AliquotasResult é o resultado de rtc_aliquotas.
type AliquotasResult struct {
	Data  string         `json:"data"`
	Uniao EnteAliquotas  `json:"uniao"`
	Ente  *EnteAliquotas `json:"ente,omitempty"`
}

// Aliquotas devolve a referência da União e, quando informado, a do ente.
// Fora de vigência, devolve os períodos existentes em vez de omitir a resposta.
func (db *DB) Aliquotas(ctx context.Context, uf, municipio, data string) (AliquotasResult, error) {
	uf = strings.TrimSpace(uf)
	municipio = strings.TrimSpace(municipio)
	data = normalizarData(data)

	result := AliquotasResult{Data: data}
	uniao, err := db.aliquotasDoEnte(ctx, "UNIÃO", "", "", data, "", "")
	if err != nil {
		return AliquotasResult{}, err
	}
	result.Uniao = uniao

	if uf == "" && municipio == "" {
		return result, nil
	}

	ufCodigo, ufSigla, ufNome, err := db.resolverUF(ctx, uf)
	if err != nil {
		return AliquotasResult{}, err
	}

	if municipio != "" {
		muniCodigo, muniNome, err := db.resolverMunicipio(ctx, municipio)
		if err != nil {
			return AliquotasResult{}, err
		}
		ente, err := db.aliquotasDoEnte(ctx, "MUNICÍPIO", ufCodigo, muniCodigo, data, muniNome, ufSigla)
		if err != nil {
			return AliquotasResult{}, err
		}
		ente.Codigo = muniCodigo
		ente.Nome = muniNome
		result.Ente = &ente
		return result, nil
	}

	ente, err := db.aliquotasDoEnte(ctx, "ESTADO", ufCodigo, "", data, ufNome, ufSigla)
	if err != nil {
		return AliquotasResult{}, err
	}
	ente.Codigo = ufCodigo
	ente.Nome = ufNome
	ente.UF = ufSigla
	result.Ente = &ente
	return result, nil
}

func (db *DB) aliquotasDoEnte(ctx context.Context, ente, ufCodigo, muniCodigo, data, nome, ufSigla string) (EnteAliquotas, error) {
	out := EnteAliquotas{Ente: ente, Nome: sanitizarTexto(nome), UF: ufSigla}

	if ufCodigo != "" || muniCodigo != "" {
		itens, err := db.aliquotasPadrao(ctx, ufCodigo, muniCodigo, data)
		if err != nil {
			return EnteAliquotas{}, err
		}
		if len(itens) > 0 {
			out.Disponivel = true
			out.Aliquotas = itens
			return out, nil
		}
	}

	itens, err := db.aliquotasReferencia(ctx, ente, data)
	if err != nil {
		return EnteAliquotas{}, err
	}
	if len(itens) > 0 {
		out.Disponivel = true
		out.Aliquotas = itens
		return out, nil
	}

	periodos, err := db.periodosReferencia(ctx, ente)
	if err != nil {
		return EnteAliquotas{}, err
	}
	out.Motivo = "não há alíquota de referência vigente para " + data + " no catálogo oficial"
	if len(periodos) > 0 {
		out.PeriodosDisponiveis = periodos
	}
	return out, nil
}

func (db *DB) aliquotasReferencia(ctx context.Context, ente, data string) ([]AliquotaItem, error) {
	query := `
SELECT t.TBTO_NOME, t.TBTO_SIGLA, CAST(a.ALRE_VALOR AS TEXT),
       a.ALRE_INICIO_VIGENCIA, COALESCE(NULLIF(a.ALRE_FIM_VIGENCIA, ''), '')
FROM ALIQUOTA_REFERENCIA a
JOIN TRIBUTO t ON t.TBTO_ID = a.ALRE_TBTO_ID
WHERE t.TBTO_ENTE_FEDERATIVO = ?
  AND ? BETWEEN a.ALRE_INICIO_VIGENCIA AND COALESCE(NULLIF(a.ALRE_FIM_VIGENCIA, ''), '9999-12-31')
  AND ? BETWEEN t.TBTO_INICIO_VIGENCIA AND COALESCE(NULLIF(t.TBTO_FIM_VIGENCIA, ''), '9999-12-31')
ORDER BY t.TBTO_SIGLA`
	return db.scanAliquotas(ctx, query, "ALIQUOTA_REFERENCIA", ente, data, data)
}

func (db *DB) aliquotasPadrao(ctx context.Context, ufCodigo, muniCodigo, data string) ([]AliquotaItem, error) {
	where := "p.ALPA_MUNI_CD = ?"
	arg := muniCodigo
	if muniCodigo == "" {
		where = "p.ALPA_UF_CD = ?"
		arg = ufCodigo
	}
	query := `
SELECT t.TBTO_NOME, t.TBTO_SIGLA, CAST(p.ALPA_VALOR AS TEXT),
       p.ALPA_INICIO_VIGENCIA, COALESCE(NULLIF(p.ALPA_FIM_VIGENCIA, ''), '')
FROM ALIQUOTA_PADRAO p
JOIN ALIQUOTA_REFERENCIA a ON a.ALRE_ID = p.ALPA_ALRE_ID
JOIN TRIBUTO t ON t.TBTO_ID = a.ALRE_TBTO_ID
WHERE ` + where + `
  AND ? BETWEEN p.ALPA_INICIO_VIGENCIA AND COALESCE(NULLIF(p.ALPA_FIM_VIGENCIA, ''), '9999-12-31')
  AND ? BETWEEN t.TBTO_INICIO_VIGENCIA AND COALESCE(NULLIF(t.TBTO_FIM_VIGENCIA, ''), '9999-12-31')
ORDER BY t.TBTO_SIGLA`
	return db.scanAliquotas(ctx, query, "ALIQUOTA_PADRAO", arg, data, data)
}

func (db *DB) scanAliquotas(ctx context.Context, query, origem string, args ...any) ([]AliquotaItem, error) {
	rows, err := db.conn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeCatalogoIndisponivel,
			"falha ao ler alíquotas: "+err.Error(),
			"Confirme a versão do banco oficial e as tabelas de alíquotas.",
		)
	}
	defer rows.Close()

	var itens []AliquotaItem
	for rows.Next() {
		var item AliquotaItem
		var inicio, fim string
		if err := rows.Scan(&item.Tributo, &item.Sigla, &item.Valor, &inicio, &fim); err != nil {
			return nil, rtcclient.NewError(
				rtcclient.CodeCatalogoIndisponivel,
				"falha ao ler alíquota: "+err.Error(),
				"Confirme a versão do banco oficial.",
			)
		}
		item.Tributo = sanitizarTexto(item.Tributo)
		item.Sigla = sanitizarTexto(item.Sigla)
		item.Origem = origem
		item.Vigencia = Vigencia{Inicio: inicio, Fim: fim}
		itens = append(itens, item)
	}
	if err := rows.Err(); err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeCatalogoIndisponivel,
			"falha ao percorrer alíquotas: "+err.Error(),
			"Confirme a versão do banco oficial.",
		)
	}
	return itens, nil
}

func (db *DB) periodosReferencia(ctx context.Context, ente string) ([]Periodo, error) {
	rows, err := db.conn.QueryContext(ctx, `
SELECT DISTINCT a.ALRE_INICIO_VIGENCIA, COALESCE(NULLIF(a.ALRE_FIM_VIGENCIA, ''), '')
FROM ALIQUOTA_REFERENCIA a
JOIN TRIBUTO t ON t.TBTO_ID = a.ALRE_TBTO_ID
WHERE t.TBTO_ENTE_FEDERATIVO = ?
ORDER BY a.ALRE_INICIO_VIGENCIA`, ente)
	if err != nil {
		return nil, rtcclient.NewError(
			rtcclient.CodeCatalogoIndisponivel,
			"falha ao ler períodos de alíquota: "+err.Error(),
			"Confirme a versão do banco oficial.",
		)
	}
	defer rows.Close()

	var periodos []Periodo
	for rows.Next() {
		var p Periodo
		if err := rows.Scan(&p.Inicio, &p.Fim); err != nil {
			return nil, rtcclient.NewError(
				rtcclient.CodeCatalogoIndisponivel,
				"falha ao ler período de alíquota: "+err.Error(),
				"Confirme a versão do banco oficial.",
			)
		}
		periodos = append(periodos, p)
	}
	return periodos, rows.Err()
}

func (db *DB) resolverUF(ctx context.Context, uf string) (codigo, sigla, nome string, err error) {
	if uf == "" {
		return "", "", "", nil
	}
	if n, convErr := strconv.Atoi(uf); convErr == nil {
		err = db.conn.QueryRowContext(ctx, `SELECT CAST(UF_CD AS TEXT), UF_SIGLA, UF_NOME FROM UF WHERE UF_CD = ?`, n).Scan(&codigo, &sigla, &nome)
	} else {
		err = db.conn.QueryRowContext(ctx, `SELECT CAST(UF_CD AS TEXT), UF_SIGLA, UF_NOME FROM UF WHERE upper(UF_SIGLA) = upper(?)`, uf).Scan(&codigo, &sigla, &nome)
	}
	if err == sql.ErrNoRows {
		return "", "", "", rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"UF não encontrada: "+uf,
			"Informe a sigla (ex.: RS) ou o código IBGE (ex.: 43).",
		)
	}
	if err != nil {
		return "", "", "", rtcclient.NewError(
			rtcclient.CodeCatalogoIndisponivel,
			"falha ao resolver UF: "+err.Error(),
			"Confirme a versão do banco oficial.",
		)
	}
	return codigo, sanitizarTexto(sigla), sanitizarTexto(nome), nil
}

func (db *DB) resolverMunicipio(ctx context.Context, municipio string) (codigo, nome string, err error) {
	if n, convErr := strconv.Atoi(municipio); convErr == nil {
		err = db.conn.QueryRowContext(ctx, `SELECT CAST(MUNI_CD AS TEXT), MUNI_NOME FROM MUNICIPIO WHERE MUNI_CD = ?`, n).Scan(&codigo, &nome)
	} else {
		err = db.conn.QueryRowContext(ctx, `SELECT CAST(MUNI_CD AS TEXT), MUNI_NOME FROM MUNICIPIO WHERE lower(MUNI_NOME) = lower(?) ORDER BY MUNI_CD LIMIT 1`, municipio).Scan(&codigo, &nome)
	}
	if err == sql.ErrNoRows {
		return "", "", rtcclient.NewError(
			rtcclient.CodeEntradaInvalida,
			"município não encontrado: "+municipio,
			"Informe o código IBGE (ex.: 4314902) ou o nome exato do município.",
		)
	}
	if err != nil {
		return "", "", rtcclient.NewError(
			rtcclient.CodeCatalogoIndisponivel,
			"falha ao resolver município: "+err.Error(),
			"Confirme a versão do banco oficial.",
		)
	}
	return codigo, sanitizarTexto(nome), nil
}

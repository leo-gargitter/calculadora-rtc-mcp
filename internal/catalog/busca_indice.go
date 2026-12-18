package catalog

import (
	"context"
	"database/sql"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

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
	// ehFolha indica que nenhum outro código do domínio tem este código
	// como prefixo próprio (ex.: 09012100 é folha; 09012 não é).
	ehFolha bool
	// ancestrais são os códigos normalizados que são prefixo próprio do
	// código desta entrada e existem no domínio, do mais longo ao mais
	// curto (ex.: para 09012100, ["09012", "0901", "09"]).
	ancestrais []string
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
// município) em ordem de código, com os mapas da hierarquia de códigos
// (porCodigo e folhasPorAncestral) usados para devolver as folhas de uma
// posição casada e o índice invertido por token da descrição
// (postingsPorToken) usado para não varrer o catálogo inteiro a cada busca.
type dominioIndice struct {
	entradas           []entradaIndice
	porCodigo          map[string]int
	folhasPorAncestral map[string][]int
	postingsPorToken   map[string][]int
	vocab              []string
	vocabPorTrigrama   map[string][]int
	todosIndices       []int
	codigosSoDigitos   bool
}

// limiarCandidatosToken é o tamanho máximo do conjunto de candidatos por
// token para valer a pena usá-lo; acima disso cai para a varredura total.
const limiarCandidatosToken = 4096

// penalidadeFolhaExpandida afasta as folhas acrescentadas por expansão
// dos correspondências diretas: quem casou pelo próprio código/descrição
// vem antes; a folha só aparece quando há espaço no limite.
const penalidadeFolhaExpandida = 10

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
	for _, dominio := range dominiosIndexados {
		linhas, err := db.carregarDominio(dominio)
		if err != nil {
			return nil, err
		}
		indice.porDominio[dominio] = montarDominioIndice(linhas)
	}
	return indice, nil
}

var dominiosIndexados = []string{DominioNCM, DominioNBS, DominioMunicipio}

func (db *DB) carregarDominio(dominio string) ([]linhaIndice, error) {
	switch dominio {
	case DominioNCM:
		linhas, err := db.carregarLinhas(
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
		return linhas, nil
	case DominioNBS:
		linhas, err := db.carregarLinhas(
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
		return linhas, nil
	case DominioMunicipio:
		linhas, err := db.carregarLinhas(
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
		return linhas, nil
	default:
		return nil, erroIndice(erroTexto("domínio sem índice: " + dominio))
	}
}

type linhaIndice struct {
	item         Item
	inicio       string
	fim          string
	inicioValido bool
}

func montarDominioIndice(linhas []linhaIndice) *dominioIndice {
	entradas := make([]entradaIndice, len(linhas))
	porCodigo := make(map[string]int, len(linhas))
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
			ehFolha:       true,
		}
		if _, existe := porCodigo[entradas[i].codigoNorm]; !existe {
			porCodigo[entradas[i].codigoNorm] = i
		}
	}

	// Hierarquia por prefixo de código: para cada entrada, os ancestrais
	// são os prefixos próprios presentes no domínio; uma entrada que é
	// ancestral de outra não é folha. As folhas são agrupadas pelo
	// ancestral para a expansão da busca (ver buscarNoIndice).
	folhasPorAncestral := map[string][]int{}
	for i := range entradas {
		codigoNorm := entradas[i].codigoNorm
		for tamanho := len(codigoNorm) - 1; tamanho >= 1; tamanho-- {
			prefixo := codigoNorm[:tamanho]
			ancestral, existe := porCodigo[prefixo]
			if !existe {
				continue
			}
			entradas[i].ancestrais = append(entradas[i].ancestrais, prefixo)
			entradas[ancestral].ehFolha = false
		}
	}
	for i := range entradas {
		if !entradas[i].ehFolha {
			continue
		}
		for _, ancestral := range entradas[i].ancestrais {
			folhasPorAncestral[ancestral] = append(folhasPorAncestral[ancestral], i)
		}
	}

	// Índice invertido por token da descrição normalizada e a marca de
	// que todos os códigos do domínio são só dígitos (condição para o
	// caminho rápido por token ser completo: termo com letra não casa
	// código algum).
	postingsPorToken := map[string][]int{}
	codigosSoDigitos := len(entradas) > 0
	todosIndices := make([]int, len(entradas))
	for i := range entradas {
		todosIndices[i] = i
		if codigosSoDigitos {
			for _, r := range entradas[i].codigoNorm {
				if !unicode.IsDigit(r) {
					codigosSoDigitos = false
					break
				}
			}
		}
		tokens := tokenizarBusca(entradas[i].descricaoNorm)
		sort.Strings(tokens)
		anterior := ""
		for _, token := range tokens {
			if token == anterior {
				continue
			}
			anterior = token
			postingsPorToken[token] = append(postingsPorToken[token], i)
		}
	}

	// Vocabulário ordenado com índice pela primeira trigrama de cada
	// token (todas as trigramas, na verdade): token do termo com 3+
	// letras só pode estar contido em vocábulos que contêm essa
	// trigrama, então a varredura do vocabulário encolhe de ~10 mil
	// entradas para uma lista curta.
	vocab := make([]string, 0, len(postingsPorToken))
	for token := range postingsPorToken {
		vocab = append(vocab, token)
	}
	sort.Strings(vocab)
	vocabPorTrigrama := map[string][]int{}
	for i, token := range vocab {
		runas := []rune(token)
		for j := 0; j+3 <= len(runas); j++ {
			trigrama := string(runas[j : j+3])
			vocabPorTrigrama[trigrama] = append(vocabPorTrigrama[trigrama], i)
		}
	}

	return &dominioIndice{
		entradas:           entradas,
		porCodigo:          porCodigo,
		folhasPorAncestral: folhasPorAncestral,
		postingsPorToken:   postingsPorToken,
		vocab:              vocab,
		vocabPorTrigrama:   vocabPorTrigrama,
		todosIndices:       todosIndices,
		codigosSoDigitos:   codigosSoDigitos,
	}
}

// tokenizarBusca quebra o texto normalizado em trechos de letras/dígitos
// (a pontuação vira separador). É a tokenização do índice invertido.
func tokenizarBusca(s string) []string {
	var tokens []string
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			continue
		}
		if b.Len() > 0 {
			tokens = append(tokens, b.String())
			b.Reset()
		}
	}
	if b.Len() > 0 {
		tokens = append(tokens, b.String())
	}
	return tokens
}

// candidatosPorToken devolve as entradas cuja descrição pode casar o termo
// (superconjunto, verificado depois por rankEntrada) ou ok=false para
// pedir a varredura total. Uma descrição que contém o termo contém cada
// token do termo como substring de um único token da descrição — logo a
// interseção dos conjuntos por token nunca perde correspondência real.
// Casamento só por código fica de fora de propósito: com letra no termo e
// códigos só de dígitos, código exato/prefixo/contém é impossível.
func (dom *dominioIndice) candidatosPorToken(termoNorm string) ([]int, bool) {
	if !dom.codigosSoDigitos || !strings.ContainsFunc(termoNorm, unicode.IsLetter) {
		return nil, false
	}
	tokens := tokenizarBusca(termoNorm)
	if len(tokens) == 0 {
		return nil, false
	}

	conjuntos := make([]map[int]bool, 0, len(tokens))
	for _, token := range tokens {
		conjunto := map[int]bool{}
		somarVocab := func(vocab string) {
			if !strings.Contains(vocab, token) {
				return
			}
			for _, i := range dom.postingsPorToken[vocab] {
				conjunto[i] = true
			}
		}
		if runas := []rune(token); len(runas) >= 3 {
			// Só vocábulos com a primeira trigrama do token podem contê-lo.
			for _, vi := range dom.vocabPorTrigrama[string(runas[:3])] {
				somarVocab(dom.vocab[vi])
			}
		} else {
			for _, vocab := range dom.vocab {
				somarVocab(vocab)
			}
		}
		if len(conjunto) == 0 {
			return []int{}, true
		}
		conjuntos = append(conjuntos, conjunto)
	}

	sort.Slice(conjuntos, func(a, b int) bool { return len(conjuntos[a]) < len(conjuntos[b]) })
	atual := conjuntos[0]
	for _, conjunto := range conjuntos[1:] {
		for i := range atual {
			if !conjunto[i] {
				delete(atual, i)
			}
		}
		if len(atual) == 0 {
			return []int{}, true
		}
	}
	if len(atual) > limiarCandidatosToken {
		return nil, false
	}

	indices := make([]int, 0, len(atual))
	for i := range atual {
		indices = append(indices, i)
	}
	sort.Ints(indices)
	return indices, true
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
	}
	// Uma única varredura da descrição: o índice da primeira ocorrência
	// decide entre início (0), início de palavra e contém.
	idx := strings.Index(descricaoNorm, termoNorm)
	if idx < 0 {
		if strings.Contains(codigoNorm, termoNorm) {
			return 4
		}
		return -1
	}
	if idx == 0 {
		return 2
	}
	for {
		anterior, _ := utf8.DecodeLastRuneInString(descricaoNorm[:idx])
		if !unicode.IsLetter(anterior) && !unicode.IsDigit(anterior) {
			return 3
		}
		resto := descricaoNorm[idx+len(termoNorm):]
		next := strings.Index(resto, termoNorm)
		if next < 0 {
			return 4
		}
		idx += len(termoNorm) + next
	}
}

type candidatoIndice struct {
	entrada   int
	rank      int
	expandido bool
}

// buscarNoIndice busca nos domínios indexados (NCM, NBS, município) varrendo
// as entradas em memória já normalizadas. Não toca o .db além da leitura
// inicial do índice. Nos domínios hierárquicos (NCM, NBS), quando a busca
// casa uma posição/heading intermediário, as folhas dele são acrescentadas
// (marcadas com folhaDaPosicao) — é assim que "cafe torrado" acha a folha
// 09012100, cuja própria descrição é só "Não descafeinado".
func (db *DB) buscarNoIndice(ctx context.Context, dominio, termo, data string, limite int) ([]Item, error) {
	indice, err := db.garantirIndice()
	if err != nil {
		return db.buscarPorSQL(ctx, dominio, termo, data, limite)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dom := indice.porDominio[dominio]
	if dom == nil {
		return nil, erroIndice(erroTexto("domínio sem índice: " + dominio))
	}
	return buscarEmDominio(dom, dominio, termo, data, limite)
}

// buscarPorSQL refaz a leitura das linhas do domínio no banco e aplica o
// mesmo ranking normalizado do índice. É o fallback quando o índice em
// memória não pôde ser construído; o resultado não muda, só o custo.
func (db *DB) buscarPorSQL(ctx context.Context, dominio, termo, data string, limite int) ([]Item, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	linhas, err := db.carregarDominio(dominio)
	if err != nil {
		return nil, err
	}
	return buscarEmDominio(montarDominioIndice(linhas), dominio, termo, data, limite)
}

func buscarEmDominio(dom *dominioIndice, dominio, termo, data string, limite int) ([]Item, error) {
	termoNorm := normalizarParaBusca(termo)
	if termoNorm == "" {
		return nil, nil
	}

	// Candidatos pelo índice invertido por token quando o termo permite;
	// senão, varredura de todas as entradas. Cada candidato é verificado
	// pela vigência e pelo ranking completo sobre código/descrição.
	indicesParaVarredura := dom.todosIndices
	if candidatosToken, ok := dom.candidatosPorToken(termoNorm); ok {
		indicesParaVarredura = candidatosToken
	}

	var candidatos []candidatoIndice
	posPorEntrada := map[int]int{}
	for _, i := range indicesParaVarredura {
		entrada := &dom.entradas[i]
		if !entrada.vigenteNaData(data) {
			continue
		}
		rank := rankEntrada(entrada.codigoNorm, entrada.descricaoNorm, termoNorm)
		if rank < 0 {
			continue
		}
		posPorEntrada[i] = len(candidatos)
		candidatos = append(candidatos, candidatoIndice{entrada: i, rank: rank})
	}

	hierarquico := dominio == DominioNCM || dominio == DominioNBS
	ancestraisCasados := map[string]bool{}
	if hierarquico {
		// Correspondências diretas em posições intermediárias disparam a
		// expansão para as folhas; a penalidade mantém as folhas depois
		// de todas as correspondências diretas.
		diretos := append([]candidatoIndice(nil), candidatos...)
		for _, direto := range diretos {
			entrada := &dom.entradas[direto.entrada]
			if entrada.ehFolha {
				continue
			}
			ancestraisCasados[entrada.codigoNorm] = true
			for _, folha := range dom.folhasPorAncestral[entrada.codigoNorm] {
				rankFolha := direto.rank + penalidadeFolhaExpandida
				if pos, existe := posPorEntrada[folha]; existe {
					if candidatos[pos].expandido && rankFolha < candidatos[pos].rank {
						candidatos[pos].rank = rankFolha
					}
					continue
				}
				if !dom.entradas[folha].vigenteNaData(data) {
					continue
				}
				posPorEntrada[folha] = len(candidatos)
				candidatos = append(candidatos, candidatoIndice{entrada: folha, rank: rankFolha, expandido: true})
			}
		}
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
		item := clonarItem(dom.entradas[candidato.entrada].item)
		if hierarquico {
			item.FolhaDaPosicao = posicaoDaFolha(dom, &dom.entradas[candidato.entrada], termoNorm, ancestraisCasados)
		}
		itens = append(itens, item)
	}
	return itens, nil
}

// posicaoDaFolha devolve a posição da qual a entrada é folha no contexto
// desta busca, ou "" quando não é folha de posição casada. Se o termo é
// prefixo próprio do código, a posição é o próprio termo ("09012");
// senão vale o ancestral casado mais longo (ex.: "cafe torrado" casa o
// heading 09012, e a folha 09012100 é folha de 09012).
func posicaoDaFolha(dom *dominioIndice, entrada *entradaIndice, termoNorm string, ancestraisCasados map[string]bool) string {
	if !entrada.ehFolha {
		return ""
	}
	if len(termoNorm) < len(entrada.codigoNorm) && strings.HasPrefix(entrada.codigoNorm, termoNorm) {
		if _, existe := dom.porCodigo[termoNorm]; existe {
			return termoNorm
		}
	}
	for _, ancestral := range entrada.ancestrais {
		if ancestraisCasados[ancestral] {
			if i, existe := dom.porCodigo[ancestral]; existe {
				return dom.entradas[i].item.Codigo
			}
			return ancestral
		}
	}
	return ""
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

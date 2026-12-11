package contrato

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Códigos estáveis da validação local.
const (
	CodeObrigatorio   = "LOCAL-001"
	CodeTipo          = "LOCAL-002"
	CodeEnum          = "LOCAL-003"
	CodeFormato       = "LOCAL-004"
	CodeIncoerencia   = "LOCAL-005"
	CodeItemSemNCMNBS = "LOCAL-006"
	CodeItemNCMeNBS   = "LOCAL-007"
	CodeListaVazia    = "LOCAL-008"
	CodeBaseCalculoIS = "LOCAL-009"
)

// ErroValidacao segue o formato do upstream: code, pointer e detail.
type ErroValidacao struct {
	Code    string `json:"code"`
	Pointer string `json:"pointer"`
	Detail  string `json:"detail"`
}

// ResultadoValidacao devolve todos os problemas encontrados de uma vez.
type ResultadoValidacao struct {
	Perfil string          `json:"perfil"`
	Valido bool            `json:"valido"`
	Erros  []ErroValidacao `json:"erros"`
}

var (
	reCST       = regexp.MustCompile(`^\d{3}$`)
	reCClass    = regexp.MustCompile(`^\d{6}$`)
	reData      = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	reDecimal13 = regexp.MustCompile(`^\d{1,13}(\.\d{1,2})?$`)
	reAliquota  = regexp.MustCompile(`^\d{1,3}(\.\d{1,34})?$`)
	reAtivSN    = regexp.MustCompile(`^\d{1,2}$`)
)

// Validar faz a pré-validação local completa de um payload por perfil.
func Validar(perfil string, payload json.RawMessage) (ResultadoValidacao, error) {
	if _, ok := perfis[perfil]; !ok {
		return ResultadoValidacao{}, perfilInvalido(perfil)
	}

	v := &validator{perfil: perfil}
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil {
		v.add(CodeTipo, "", "payload deve ser um objeto JSON: "+err.Error())
		return v.result(), nil
	}
	if obj == nil {
		v.add(CodeTipo, "", "payload deve ser um objeto JSON")
		return v.result(), nil
	}

	switch perfil {
	case PerfilRegimeGeral:
		v.validarRegimeGeral(obj)
	case PerfilSimplesAssistido:
		v.validarSimplesAssistido(obj)
	case PerfilSimplesNaoAssistido:
		v.validarSimplesNaoAssistido(obj, false)
	case PerfilNFSe:
		v.validarSimplesNaoAssistido(obj, true)
	}
	return v.result(), nil
}

type validator struct {
	perfil string
	erros  []ErroValidacao
}

func (v *validator) result() ResultadoValidacao {
	if v.erros == nil {
		v.erros = []ErroValidacao{}
	}
	return ResultadoValidacao{Perfil: v.perfil, Valido: len(v.erros) == 0, Erros: v.erros}
}

func (v *validator) add(code, pointer, detail string) {
	v.erros = append(v.erros, ErroValidacao{Code: code, Pointer: pointer, Detail: detail})
}

func (v *validator) required(obj map[string]any, chave, pointer string) (any, bool) {
	valor, ok := obj[chave]
	if !ok || valor == nil {
		v.add(CodeObrigatorio, pointer, "campo obrigatório ausente")
		return nil, false
	}
	return valor, true
}

func (v *validator) requiredString(obj map[string]any, chave, pointer string) (string, bool) {
	valor, ok := v.required(obj, chave, pointer)
	if !ok {
		return "", false
	}
	s, ok := valor.(string)
	if !ok || strings.TrimSpace(s) == "" {
		v.add(CodeTipo, pointer, "campo deve ser string não vazia")
		return "", false
	}
	return s, true
}

func (v *validator) requiredInt(obj map[string]any, chave, pointer string, min, max int64) (int64, bool) {
	valor, ok := v.required(obj, chave, pointer)
	if !ok {
		return 0, false
	}
	n, ok := inteiro(valor)
	if !ok {
		v.add(CodeTipo, pointer, "campo deve ser inteiro")
		return 0, false
	}
	if n < min || (max > 0 && n > max) {
		v.add(CodeFormato, pointer, "valor fora do intervalo permitido")
		return 0, false
	}
	return n, true
}

func (v *validator) requiredArray(obj map[string]any, chave, pointer string) ([]any, bool) {
	valor, ok := v.required(obj, chave, pointer)
	if !ok {
		return nil, false
	}
	lista, ok := valor.([]any)
	if !ok {
		v.add(CodeTipo, pointer, "campo deve ser uma lista")
		return nil, false
	}
	if len(lista) == 0 {
		v.add(CodeListaVazia, pointer, "lista deve conter ao menos um item")
		return nil, false
	}
	return lista, true
}

func (v *validator) validarRegimeGeral(obj map[string]any) {
	v.requiredString(obj, "id", "/id")
	v.requiredString(obj, "versao", "/versao")
	v.requiredInt(obj, "municipio", "/municipio", 1, 9999999)

	if valor, ok := obj["uf"]; ok && valor != nil {
		uf, ok := valor.(string)
		if !ok || len(uf) != 2 {
			v.add(CodeFormato, "/uf", "UF deve ter 2 caracteres")
		}
	}
	if valor, ok := obj["tpDoc"]; ok && valor != nil {
		v.requiredInt(obj, "tpDoc", "/tpDoc", 1, 999)
	}
	if valor, ok := obj["dhFatoGerador"]; ok && valor != nil {
		dh, ok := valor.(string)
		if !ok || !dataHoraValida(dh) {
			v.add(CodeFormato, "/dhFatoGerador", "data/hora deve estar em RFC 3339 (ex.: 2027-03-15T10:00:00-03:00)")
		}
	}

	lista, ok := v.requiredArray(obj, "itens", "/itens")
	if !ok {
		return
	}
	for i, item := range lista {
		pointer := "/itens/" + strconv.Itoa(i)
		itemObj, ok := item.(map[string]any)
		if !ok {
			v.add(CodeTipo, pointer, "item deve ser um objeto")
			continue
		}
		v.validarItem(itemObj, pointer, true, false)
	}
}

func (v *validator) validarSimplesAssistido(obj map[string]any) {
	v.requiredString(obj, "id", "/id")
	v.requiredString(obj, "versao", "/versao")
	v.validarDataObrigatoria(obj)
	tpDoc, okDoc := v.requiredString(obj, "tpDoc", "/tpDoc")
	if okDoc {
		v.validarEnum(tpDoc, "/tpDoc", []string{"55", "65"})
	}
	crt, okCRT := v.requiredString(obj, "CRT", "/CRT")
	if okCRT {
		v.validarEnum(crt, "/CRT", []string{"1", "2", "3", "4"})
	}

	tpRegime, temRegime := v.opcionalString(obj, "tpRegimeIBSCBS", "/tpRegimeIBSCBS")
	if temRegime {
		v.validarEnum(tpRegime, "/tpRegimeIBSCBS", []string{"1", "2"})
	}

	if okCRT {
		switch {
		case crt == "4":
			v.add(CodeIncoerencia, "/CRT", "CRT=4 (MEI) está fora do escopo deste endpoint")
		case tpRegime == "1":
			v.add(CodeIncoerencia, "/tpRegimeIBSCBS", "tpRegimeIBSCBS=1 (regime regular) está fora do escopo deste endpoint")
		case tpRegime == "2" && crt != "3":
			v.add(CodeIncoerencia, "/tpRegimeIBSCBS", "tpRegimeIBSCBS=2 só é admitido com CRT=3")
		case !temRegime && crt == "3":
			v.add(CodeIncoerencia, "/tpRegimeIBSCBS", "CRT=3 exige tpRegimeIBSCBS=2")
		}
	}

	v.validarItensSimples(obj)
}

func (v *validator) validarSimplesNaoAssistido(obj map[string]any, somenteNFSe bool) {
	v.requiredString(obj, "id", "/id")
	v.requiredString(obj, "versao", "/versao")
	v.validarDataObrigatoria(obj)

	tpDoc, okDoc := v.requiredString(obj, "tpDoc", "/tpDoc")
	if okDoc {
		v.validarEnum(tpDoc, "/tpDoc", []string{"55", "65", "57", "67", "63", "93", "62", "91"})
	}
	if somenteNFSe {
		if okDoc && tpDoc != "91" {
			v.add(CodeIncoerencia, "/tpDoc", "perfil nfse exige tpDoc=91 (NFS-e)")
		}
		if _, temCRT := obj["CRT"]; temCRT {
			v.add(CodeIncoerencia, "/CRT", "CRT é proibido na NFS-e")
		}
		if _, temRegime := obj["tpRegimeIBSCBS"]; temRegime {
			v.add(CodeIncoerencia, "/tpRegimeIBSCBS", "tpRegimeIBSCBS é proibido na NFS-e")
		}
		v.validarCoerenciaNFSe(obj)
		v.validarItensSimples(obj)
		return
	}

	ehNFSe := okDoc && tpDoc == "91"
	if ehNFSe {
		if _, temCRT := obj["CRT"]; temCRT {
			v.add(CodeIncoerencia, "/CRT", "CRT é proibido na NFS-e")
		}
		if _, temRegime := obj["tpRegimeIBSCBS"]; temRegime {
			v.add(CodeIncoerencia, "/tpRegimeIBSCBS", "tpRegimeIBSCBS é proibido na NFS-e")
		}
		v.validarCoerenciaNFSe(obj)
		v.validarItensSimples(obj)
		return
	}

	// Documentos com CRT (NF-e/NFC-e etc.).
	crt, okCRT := v.requiredString(obj, "CRT", "/CRT")
	if okCRT {
		v.validarEnum(crt, "/CRT", []string{"1", "2", "3", "4"})
	}
	if _, temOpSimp := obj["opSimpNac"]; temOpSimp {
		v.add(CodeIncoerencia, "/opSimpNac", "opSimpNac é exclusivo da NFS-e")
	}
	if _, temRegAp := obj["regApIBSCBSSN"]; temRegAp {
		v.add(CodeIncoerencia, "/regApIBSCBSSN", "regApIBSCBSSN é exclusivo da NFS-e")
	}
	if _, temRegAp := obj["regApTribSN"]; temRegAp {
		v.add(CodeIncoerencia, "/regApTribSN", "regApTribSN é exclusivo da NFS-e")
	}

	tpRegime, temRegime := v.opcionalString(obj, "tpRegimeIBSCBS", "/tpRegimeIBSCBS")
	if temRegime {
		v.validarEnum(tpRegime, "/tpRegimeIBSCBS", []string{"1", "2"})
	}
	if okCRT {
		switch {
		case tpRegime == "1" && crt != "1" && crt != "2":
			v.add(CodeIncoerencia, "/tpRegimeIBSCBS", "tpRegimeIBSCBS=1 exige CRT=1 ou CRT=2")
		case tpRegime == "2" && crt != "3":
			v.add(CodeIncoerencia, "/tpRegimeIBSCBS", "tpRegimeIBSCBS=2 exige CRT=3")
		}
	}

	if _, ok := v.required(obj, "aliquotasEfetivas", "/aliquotasEfetivas"); !ok {
		// O erro já foi registrado; o detalhe abaixo explica a regra.
	} else if _, ok := obj["aliquotasEfetivas"].(map[string]any); !ok {
		v.add(CodeTipo, "/aliquotasEfetivas", "aliquotasEfetivas deve ser um objeto")
	}

	v.validarItensSimples(obj)
}

func (v *validator) validarCoerenciaNFSe(obj map[string]any) {
	op, ok := v.requiredString(obj, "opSimpNac", "/opSimpNac")
	if ok {
		v.validarEnum(op, "/opSimpNac", []string{"1", "2", "3", "4"})
	}

	opta := ok && (op == "3" || op == "4")
	if reg, tem := v.opcionalString(obj, "regApIBSCBSSN", "/regApIBSCBSSN"); tem {
		v.validarEnum(reg, "/regApIBSCBSSN", []string{"1", "2", "3"})
		if !opta {
			v.add(CodeIncoerencia, "/regApIBSCBSSN", "regApIBSCBSSN é proibido com opSimpNac 1 ou 2")
		}
	} else if opta {
		v.add(CodeObrigatorio, "/regApIBSCBSSN", "obrigatório com opSimpNac 3 ou 4")
	}

	if reg, tem := v.opcionalString(obj, "regApTribSN", "/regApTribSN"); tem {
		v.validarEnum(reg, "/regApTribSN", []string{"1", "2", "3"})
		if !opta {
			v.add(CodeIncoerencia, "/regApTribSN", "regApTribSN é proibido com opSimpNac 1 ou 2")
		}
	} else if opta {
		v.add(CodeObrigatorio, "/regApTribSN", "obrigatório com opSimpNac 3 ou 4")
	}

	if opta {
		if _, ok := v.required(obj, "aliquotasEfetivas", "/aliquotasEfetivas"); !ok {
			// O erro já foi registrado.
		} else if _, ok := obj["aliquotasEfetivas"].(map[string]any); !ok {
			v.add(CodeTipo, "/aliquotasEfetivas", "aliquotasEfetivas deve ser um objeto")
		}
	}
}

func (v *validator) validarDataObrigatoria(obj map[string]any) {
	data, ok := v.requiredString(obj, "data", "/data")
	if !ok {
		return
	}
	if !dataValida(data) {
		v.add(CodeFormato, "/data", "data deve estar no formato YYYY-MM-DD")
	}
}

func (v *validator) validarItensSimples(obj map[string]any) {
	lista, ok := v.requiredArray(obj, "itens", "/itens")
	if !ok {
		return
	}
	for i, item := range lista {
		pointer := "/itens/" + strconv.Itoa(i)
		itemObj, ok := item.(map[string]any)
		if !ok {
			v.add(CodeTipo, pointer, "item deve ser um objeto")
			continue
		}
		v.validarItem(itemObj, pointer, false, true)
	}
}

func (v *validator) validarItem(item map[string]any, pointer string, exigeCST, exigeDecimalString bool) {
	v.requiredInt(item, "numero", pointer+"/numero", 1, 9999999)
	cclass, okCClass := v.requiredString(item, "cClassTrib", pointer+"/cClassTrib")
	if okCClass && !reCClass.MatchString(cclass) {
		v.add(CodeFormato, pointer+"/cClassTrib", "cClassTrib deve ter 6 dígitos")
	}
	if exigeCST {
		cst, ok := v.requiredString(item, "cst", pointer+"/cst")
		if ok && !reCST.MatchString(cst) {
			v.add(CodeFormato, pointer+"/cst", "cst deve ter 3 dígitos")
		}
	}

	ncm, temNCM := v.opcionalString(item, "ncm", pointer+"/ncm")
	nbs, temNBS := v.opcionalString(item, "nbs", pointer+"/nbs")
	if !temNCM && !temNBS {
		v.add(CodeItemSemNCMNBS, pointer+"/ncm", "informe ncm ou nbs")
	}
	if temNCM && temNBS {
		v.add(CodeItemNCMeNBS, pointer, "ncm e nbs não podem ser informados juntos")
	}
	if temNCM && ncm == "" {
		v.add(CodeFormato, pointer+"/ncm", "ncm não pode ser vazio")
	}
	if temNBS && nbs == "" {
		v.add(CodeFormato, pointer+"/nbs", "nbs não pode ser vazio")
	}

	if valor, ok := item["baseCalculo"]; ok && valor != nil {
		if exigeDecimalString {
			s, ok := valor.(string)
			if !ok || !reDecimal13.MatchString(s) {
				v.add(CodeFormato, pointer+"/baseCalculo", "baseCalculo deve ser string decimal 13v2 (ex.: 100.00)")
			}
		} else if !numero13v2(valor) {
			v.add(CodeFormato, pointer+"/baseCalculo", "baseCalculo deve ser decimal 13v2 não negativo")
		}
	}
	if valor, ok := item["valorImpostoSeletivo"]; ok && valor != nil {
		s, ok := valor.(string)
		if !ok || !reDecimal13.MatchString(s) {
			v.add(CodeFormato, pointer+"/valorImpostoSeletivo", "valorImpostoSeletivo deve ser string decimal 13v2 (ex.: 0.00)")
		}
	}
	for _, nome := range []string{"pIBSSN", "pCBSSN"} {
		if valor, ok := item[nome]; ok && valor != nil {
			s, ok := valor.(string)
			if !ok || !reAliquota.MatchString(s) {
				v.add(CodeFormato, pointer+"/"+nome, nome+" deve ser string numérica em pontos percentuais")
			}
		}
	}
	if valor, ok := item["cAtivSN"]; ok && valor != nil {
		s, ok := valor.(string)
		if !ok || !reAtivSN.MatchString(s) {
			v.add(CodeFormato, pointer+"/cAtivSN", "cAtivSN deve ter 1 ou 2 dígitos")
		}
	}

	if exigeCST {
		v.validarBaseCalculoImpostoSeletivo(item, pointer)
	}
}

// validarBaseCalculoImpostoSeletivo aplica a regra do regime regular: quando o
// item informa o grupo impostoSeletivo, a base de CBS/IBS é a base do IS mais o
// imposto informado (impostoInformado ausente equivale a zero).
func (v *validator) validarBaseCalculoImpostoSeletivo(item map[string]any, pointer string) {
	baseItem, temBaseItem := item["baseCalculo"]
	if !temBaseItem || baseItem == nil {
		return
	}
	is, ok := item["impostoSeletivo"].(map[string]any)
	if !ok || is == nil {
		return
	}
	baseIS, temBaseIS := is["baseCalculo"]
	if !temBaseIS || baseIS == nil {
		return
	}
	var imposto any = json.Number("0")
	if valor, ok := is["impostoInformado"]; ok && valor != nil {
		imposto = valor
	}

	baseItemRat, okItem := decimalRat(baseItem)
	baseISRat, okBaseIS := decimalRat(baseIS)
	impostoRat, okImposto := decimalRat(imposto)
	if !okItem || !okBaseIS || !okImposto {
		return
	}
	esperado := new(big.Rat).Add(baseISRat, impostoRat)
	if baseItemRat.Cmp(esperado) == 0 {
		return
	}
	detail := fmt.Sprintf(
		"baseCalculo do item (%s) deve ser a soma da baseCalculo do Imposto Seletivo (%s) com o impostoInformado (%s), ou seja, %s",
		formatarDecimal(baseItemRat),
		formatarDecimal(baseISRat),
		formatarDecimal(impostoRat),
		formatarDecimal(esperado),
	)
	v.add(CodeBaseCalculoIS, pointer+"/baseCalculo", detail)
}

func (v *validator) opcionalString(obj map[string]any, chave, pointer string) (string, bool) {
	valor, ok := obj[chave]
	if !ok || valor == nil {
		return "", false
	}
	s, ok := valor.(string)
	if !ok {
		v.add(CodeTipo, pointer, "campo deve ser string")
		return "", true
	}
	return s, true
}

func (v *validator) validarEnum(valor, pointer string, permitidos []string) {
	for _, p := range permitidos {
		if valor == p {
			return
		}
	}
	v.add(CodeEnum, pointer, "valor deve ser um de: "+strings.Join(permitidos, ", "))
}

func inteiro(valor any) (int64, bool) {
	numero, ok := valor.(json.Number)
	if !ok {
		return 0, false
	}
	if n, err := numero.Int64(); err == nil {
		return n, true
	}
	f, err := numero.Float64()
	if err != nil || f != float64(int64(f)) {
		return 0, false
	}
	return int64(f), true
}

func numero13v2(valor any) bool {
	numero, ok := valor.(json.Number)
	if !ok {
		return false
	}
	s := numero.String()
	if strings.ContainsAny(s, "eE") || strings.HasPrefix(s, "-") {
		return false
	}
	return reDecimal13.MatchString(s)
}

func decimalRat(valor any) (*big.Rat, bool) {
	var s string
	switch v := valor.(type) {
	case json.Number:
		s = v.String()
	case string:
		s = strings.TrimSpace(v)
	case float64:
		s = strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		s = strconv.Itoa(v)
	case int64:
		s = strconv.FormatInt(v, 10)
	default:
		return nil, false
	}
	if s == "" {
		return nil, false
	}
	if strings.ContainsAny(s, "eE") {
		f, _, err := big.ParseFloat(s, 10, 256, big.ToNearestEven)
		if err != nil {
			return nil, false
		}
		r, _ := f.Rat(nil)
		return r, true
	}
	r, ok := new(big.Rat).SetString(s)
	return r, ok
}

func formatarDecimal(r *big.Rat) string {
	s := r.FloatString(18)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	if s == "" || s == "-0" {
		return "0.00"
	}
	if i := strings.Index(s, "."); i < 0 {
		return s + ".00"
	} else if len(s)-i-1 == 1 {
		return s + "0"
	}
	return s
}

func dataValida(s string) bool {
	if !reData.MatchString(s) {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func dataHoraValida(s string) bool {
	_, err := time.Parse(time.RFC3339, s)
	return err == nil
}

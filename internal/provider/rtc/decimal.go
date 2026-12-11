package rtc

import (
	"errors"
	"math/big"
	"strings"
)

// decimal é um decimal exato com escala própria. Usa math/big.Int para somar
// e subtrair valores do upstream sem passar por float64 nem arredondar.
type decimal struct {
	value *big.Int
	scale int
}

var errDecimalInvalido = errors.New("decimal inválido")

func parseDecimal(input string) (decimal, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return decimal{}, errDecimalInvalido
	}
	negativo := false
	switch s[0] {
	case '-':
		negativo = true
		s = s[1:]
	case '+':
		s = s[1:]
	}
	if s == "" {
		return decimal{}, errDecimalInvalido
	}
	if strings.Count(s, ".") > 1 {
		return decimal{}, errDecimalInvalido
	}
	inteiro, fracao, temPonto := strings.Cut(s, ".")
	if inteiro == "" {
		inteiro = "0"
	}
	if !somenteDigitos(inteiro) || !somenteDigitos(fracao) {
		return decimal{}, errDecimalInvalido
	}
	if temPonto && fracao == "" {
		return decimal{}, errDecimalInvalido
	}
	digitos := inteiro + fracao
	value, ok := new(big.Int).SetString(digitos, 10)
	if !ok {
		return decimal{}, errDecimalInvalido
	}
	if negativo && value.Sign() != 0 {
		value.Neg(value)
	}
	return decimal{value: value, scale: len(fracao)}, nil
}

func somenteDigitos(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (d decimal) String() string {
	if d.value == nil {
		return "0"
	}
	negativo := d.value.Sign() < 0
	abs := new(big.Int).Abs(d.value)
	digitos := abs.String()
	if d.scale == 0 {
		if negativo {
			return "-" + digitos
		}
		return digitos
	}
	if len(digitos) <= d.scale {
		digitos = strings.Repeat("0", d.scale-len(digitos)+1) + digitos
	}
	corte := len(digitos) - d.scale
	resultado := digitos[:corte] + "." + digitos[corte:]
	if negativo {
		resultado = "-" + resultado
	}
	return resultado
}

func (d decimal) scaleTo(scale int) decimal {
	if d.scale >= scale {
		return d
	}
	fator := pow10(scale - d.scale)
	value := new(big.Int).Mul(d.value, fator)
	return decimal{value: value, scale: scale}
}

func addDecimals(a, b decimal) decimal {
	scale := a.scale
	if b.scale > scale {
		scale = b.scale
	}
	left := a.scaleTo(scale)
	right := b.scaleTo(scale)
	return decimal{value: new(big.Int).Add(left.value, right.value), scale: scale}
}

func subtractDecimalsStrings(a, b string) (string, error) {
	left, err := parseDecimal(a)
	if err != nil {
		return "", err
	}
	right, err := parseDecimal(b)
	if err != nil {
		return "", err
	}
	scale := left.scale
	if right.scale > scale {
		scale = right.scale
	}
	l := left.scaleTo(scale)
	r := right.scaleTo(scale)
	return decimal{value: new(big.Int).Sub(l.value, r.value), scale: scale}.String(), nil
}

func sumDecimals(values ...string) (string, error) {
	if len(values) == 0 {
		return "0", nil
	}
	total, err := parseDecimal(values[0])
	if err != nil {
		return "", err
	}
	for _, value := range values[1:] {
		next, err := parseDecimal(value)
		if err != nil {
			return "", err
		}
		total = addDecimals(total, next)
	}
	return total.String(), nil
}

func subtractDecimals(a, b string) (string, error) {
	return subtractDecimalsStrings(a, b)
}

func pow10(n int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}

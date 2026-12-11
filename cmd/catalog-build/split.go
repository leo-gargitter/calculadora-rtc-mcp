// Localização de linha no caminho de erro.
//
// O caminho feliz executa cada arquivo inteiro num único Exec (sem parsing).
// Se um Exec falha, o erro do driver não diz em que statement/linha o SQLite
// parou. Só então — com o banco temporário já condenado — reaplicamos os
// scripts até o que falhou, statement a statement num banco em memória, para
// achar o statement culpado e a linha dele no arquivo. Esse divisor é só
// diagnóstico: nunca executa no caminho feliz.
//
// O divisor respeita strings ('...' e "..."), comentários -- e /* */ e o
// corpo BEGIN...END de CREATE TRIGGER (presente em V0016), onde ';' não
// termina o statement.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"unicode"
)

type statement struct {
	text      string // sem o ';' final
	startLine int    // linha (1-based) do primeiro caractere útil do statement
}

func splitStatements(content string) []statement {
	var out []statement
	var buf strings.Builder
	line := 1
	startLine := 0
	var word strings.Builder
	depth := 0 // BEGIN/CASE dentro de trigger: ';' só termina com depth == 0
	emTrigger := false

	flushWord := func() {
		if word.Len() == 0 {
			return
		}
		w := strings.ToUpper(word.String())
		word.Reset()
		if !emTrigger {
			return
		}
		switch w {
		case "BEGIN", "CASE":
			depth++
		case "END":
			if depth > 0 {
				depth--
			}
		}
	}

	r := []rune(content)
	i := 0
	for i < len(r) {
		c := r[i]
		if c == '\n' {
			line++
			flushWord()
			buf.WriteRune(c)
			i++
			continue
		}
		// comentários
		if c == '-' && i+1 < len(r) && r[i+1] == '-' {
			flushWord()
			for i < len(r) && r[i] != '\n' {
				i++
			}
			buf.WriteByte(' ')
			continue
		}
		if c == '/' && i+1 < len(r) && r[i+1] == '*' {
			flushWord()
			i += 2
			for i+1 < len(r) && !(r[i] == '*' && r[i+1] == '/') {
				if r[i] == '\n' {
					line++
				}
				i++
			}
			i += 2
			buf.WriteByte(' ')
			continue
		}
		// strings/identificadores citados: copia verbatim, sem contar ';'
		if c == '\'' || c == '"' || c == '`' {
			flushWord()
			if startLine == 0 {
				startLine = line
			}
			q := c
			buf.WriteRune(c)
			i++
			for i < len(r) {
				ch := r[i]
				if ch == '\n' {
					line++
				}
				buf.WriteRune(ch)
				i++
				if ch == q {
					if i < len(r) && r[i] == q { // escape '' / ""
						buf.WriteRune(r[i])
						i++
						continue
					}
					break
				}
			}
			continue
		}
		if c == '[' { // identificador [col]
			flushWord()
			if startLine == 0 {
				startLine = line
			}
			for i < len(r) && r[i] != ']' {
				if r[i] == '\n' {
					line++
				}
				buf.WriteRune(r[i])
				i++
			}
			if i < len(r) {
				buf.WriteRune(']')
				i++
			}
			continue
		}
		if unicode.IsLetter(c) || c == '_' {
			if startLine == 0 {
				startLine = line
			}
			word.WriteRune(c)
			buf.WriteRune(c)
			i++
			continue
		}
		flushWord()
		if !unicode.IsSpace(c) && startLine == 0 {
			startLine = line
		}
		if c == ';' {
			texto := buf.String()
			if !emTrigger && isCreateTrigger(texto) {
				// Recalcula a profundidade com o texto já acumulado: o
				// primeiro ';' dentro do corpo não termina o statement.
				emTrigger = true
				depth = countTriggerDepth(texto)
			}
			if !emTrigger || depth <= 0 {
				if strings.TrimSpace(texto) != "" {
					out = append(out, statement{text: strings.TrimSpace(texto), startLine: startLine})
				}
				buf.Reset()
				startLine = 0
				emTrigger = false
				depth = 0
				i++
				continue
			}
			// dentro do corpo da trigger: mantém acumulando
			buf.WriteRune(c)
			i++
			continue
		}
		buf.WriteRune(c)
		i++
	}
	flushWord()
	if strings.TrimSpace(buf.String()) != "" {
		out = append(out, statement{text: strings.TrimSpace(buf.String()), startLine: startLine})
	}
	return out
}

// isCreateTrigger diz se o início (sem comentários) é CREATE [TEMP] TRIGGER.
func isCreateTrigger(texto string) bool {
	up := strings.ToUpper(texto)
	up = strings.Join(strings.Fields(up), " ")
	return strings.HasPrefix(up, "CREATE TRIGGER ") ||
		strings.HasPrefix(up, "CREATE TEMP TRIGGER ") ||
		strings.HasPrefix(up, "CREATE TEMPORARY TRIGGER ")
}

// countTriggerDepth conta BEGIN/CASE (+1) e END (-1) fora de strings.
// Usado uma única vez por trigger, no seu primeiro ';'.
func countTriggerDepth(texto string) int {
	depth := 0
	var word strings.Builder
	flush := func() {
		switch strings.ToUpper(word.String()) {
		case "BEGIN", "CASE":
			depth++
		case "END":
			if depth > 0 {
				depth--
			}
		}
		word.Reset()
	}
	r := []rune(texto)
	for i := 0; i < len(r); i++ {
		c := r[i]
		if c == '\'' || c == '"' || c == '`' || c == '[' {
			flush()
			fim := ']'
			if c != '[' {
				fim = c
			}
			for i++; i < len(r) && r[i] != fim; i++ {
			}
			continue
		}
		if unicode.IsLetter(c) || c == '_' {
			word.WriteRune(c)
			continue
		}
		flush()
	}
	flush()
	return depth
}

// erroComLinha embrulha o erro de um arquivo com nome e linha. Reaplica os
// scripts [0..idx] statement a statement num banco em memória só para achar
// o culpado; se a reaplicação não reproduzir a falha, devolve o nome do
// arquivo com o erro original (sem linha inventada).
func erroComLinha(ctx context.Context, scripts []scriptFile, idx int, orig error) error {
	rel := scripts[idx].rel
	linha, trecho, ok := localizarFalha(ctx, scripts[:idx+1], idx)
	if !ok {
		return fmt.Errorf("%s: %w", rel, orig)
	}
	t := strings.Join(strings.Fields(trecho), " ")
	if len(t) > 120 {
		t = t[:120] + "…"
	}
	return fmt.Errorf("%s:%d: %w (statement: %s)", rel, linha, orig, t)
}

func localizarFalha(ctx context.Context, scripts []scriptFile, failIdx int) (int, string, bool) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return 0, "", false
	}
	defer db.Close()
	db.SetMaxOpenConns(1) // :memory: exige a mesma conexão
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, "", false
	}
	defer conn.Close()

	for i, s := range scripts {
		conteudo, err := os.ReadFile(s.path)
		if err != nil {
			return 0, "", false
		}
		// Mesma semântica do caminho feliz: V com defer_foreign_keys em
		// transação, o resto em autocommit.
		emTransacao := rodaEmTransacao(s, conteudo)
		if emTransacao {
			if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
				return 0, "", false
			}
		}
		stmts := splitStatements(string(conteudo))
		for _, st := range stmts {
			if _, err := conn.ExecContext(ctx, st.text); err != nil {
				if emTransacao {
					_, _ = conn.ExecContext(ctx, "ROLLBACK")
				}
				if i == failIdx {
					return st.startLine, st.text, true
				}
				return 0, "", false
			}
		}
		if emTransacao {
			if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
				_, _ = conn.ExecContext(ctx, "ROLLBACK")
				if i == failIdx && len(stmts) > 0 {
					// FK adiada viola no COMMIT: atribui ao último statement.
					ult := stmts[len(stmts)-1]
					return ult.startLine, ult.text, true
				}
				return 0, "", false
			}
		}
	}
	return 0, "", false
}

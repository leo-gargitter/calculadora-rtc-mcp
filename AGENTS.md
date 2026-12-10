# AGENTS.md — regras para quem escreve neste repositório

## O que é este projeto

Servidor MCP em Go sobre a **API oficial** da Calculadora de Tributos da Receita Federal (RTC, LC 214/2025). O motor de cálculo é Java/Spring e vive em `ReceitaFederal/calculadora-rtc-regime-regular`. **Nós não calculamos tributo** — nós expomos a API oficial a agentes, com procedência.

## Regras duras

1. **Nunca reimplemente regra tributária.** Alíquota, redução, CST, cClassTrib, base de cálculo e arredondamento vêm do upstream. Se o upstream não responde, a resposta é erro — não é estimativa.
2. **Não altere o resultado.** O objeto devolvido pela RFB é repassado como veio (strings de valor continuam strings). Sem `float64` no caminho.
3. **`stdout` é o protocolo.** Todo log vai para `stderr` via `slog`. Um `fmt.Print` quebra a sessão MCP.
4. **Procedência obrigatória** em toda resposta de cálculo: endpoint, hash do request, versão do motor, horário, duração.
5. **Erro não derruba o processo.** Upstream fora do ar vira resposta `isError` com código estável.
6. **Sem segredo no diff.** Nenhuma chave, token ou URL privada em código, teste ou fixture.


## Commits atômicos

Um commit = uma mudança lógica, que compila e passa nos testes sozinha. Nunca juntar
feature + teste + docs + refactor no mesmo commit.

- Prefixos: `feat(escopo):`, `fix(escopo):`, `test(escopo):`, `docs:`, `chore:`, `refactor(escopo):`.
- Corpo do commit diz **por que**, não repete o diff.
- O merge de `feature/*` em `dev` é **merge commit** (preserva os commits); nunca squash.
- `dev` → `main` também é merge commit. Squash só em correção de um único commit.
- Consequência esperada: `git log --oneline` conta a história do trabalho, e cada
  mudança pode ser revertida ou cherry-pickada isolada (`git revert <sha>`).

## Fluxo de branches (trunk-based com dev)

```
feature/<assunto> ──PR──▶ dev ──PR──▶ main
```

- `main` é **só release**: recebe exclusivamente merge de `dev`, quando o bloco de features está testado (lint + test + integração do que toca o motor).
- `dev` é a linha de integração: PRs de feature entram aqui, com CI verde.
- Push direto em `main`/`master` é bloqueado por hook local (`ALLOW_MAIN_PUSH=1` é a única exceção consciente) — e, onde o plano do GitHub permitir, por proteção de branch.
- Nome de branch: `feature/<slug-curto>`; correção urgente em produção: `hotfix/<slug>` a partir de `main`, PR para `main` **e** para `dev`.
- Merge em `main` só com o bloco inteiro testado: o que sobe é feature completa, não metade.

## Padrões

- Runner: **Taskfile** (`task`), não Makefile.
- Commits em português, prefixo convencional (`feat:`, `fix:`, `docs:`, `test:`), um marco por commit.
- Toda decisão estrutural (SDK, transporte, cache, procedência) ganha ADR em `docs/adr/`.
- Toda entrega começa por spec em `specs/`, com critério de aceite que é **comando + resultado esperado**.
- Teste de referência usa os exemplos oficiais de `docs/exemplos.md` do repo da RFB. Divergência ali é bug nosso ou mudança de contrato — investigue antes de "ajustar o teste".

## Antes de abrir PR

```sh
task lint && task test
```

E, com upstream no ar:

```sh
task test:integration
```
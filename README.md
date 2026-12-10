# calculadora-rtc-mcp

Servidor [MCP](https://modelcontextprotocol.io) em Go para a **Calculadora de Tributos da Receita Federal** — Reforma Tributária do Consumo (LC 214/2025): CBS, IBS e Imposto Seletivo.

O cálculo é feito pelo motor oficial publicado pela RFB ([`ReceitaFederal/calculadora-rtc-regime-regular`](https://github.com/ReceitaFederal/calculadora-rtc-regime-regular), MIT). Este projeto **não reimplementa regra tributária**: ele expõe a API oficial a agentes de IA, com procedência por resposta.

## Por que existe

- alíquota inventada por LLM é passivo fiscal — aqui o número vem do motor oficial;
- subir a calculadora oficial (Java 25 + banco Flyway) é a parte que trava todo mundo — `rtc-mcp doctor` diz exatamente o que falta;
- toda resposta leva `procedencia` (endpoint, hash do request, versão do motor, horário), então o resultado é auditável.

## Instalação

```sh
task build          # ./bin/rtc-mcp
```

## Uso

```jsonc
// Claude Code / Hermes / qualquer cliente MCP (stdio)
{
  "mcpServers": {
    "rtc": {
      "command": "/caminho/para/bin/rtc-mcp",
      "env": { "RTC_API_URL": "http://127.0.0.1:8080/api" }
    }
  }
}
```

HTTP: `./bin/rtc-mcp --http :8089`.

## Configuração

| Variável | Default | Descrição |
|---|---|---|
| `RTC_API_URL` | `http://127.0.0.1:8080/api` | base da API oficial |
| `RTC_TIMEOUT` | `30s` | timeout por chamada ao upstream |
| `RTC_CACHE_TTL` | `10m` | cache dos dados abertos (NCM, NBS, alíquotas) |

## Tools

| Tool | O que faz |
|---|---|
| `rtc_calcular` | cálculo do regime geral (tudo-ou-nada) |
| `rtc_calcular_observabilidade` | cálculo com erro por item |
| `rtc_explicar_erro` | descrição de código de erro (`REG-011`) |
| `rtc_base_calculo` | base de cálculo unificada (NF-e/NFC-e/NFS-e) |
| `rtc_xml_gerar` | XML a partir do resultado |
| `rtc_xml_validar` | validação de XML contra o XSD oficial |
| `rtc_referencia` | NCM, NBS, CST/cClassTrib, fundamentações e alíquotas |
| `rtc_doctor` | diagnóstico do upstream |

## Subir a calculadora oficial

Ver `docs/runbooks/upstream.md`. Resumo: Java 25, `mvnw flyway:migrate` para gerar o banco, `java -Dspring.profiles.active=offline -jar target/api-regime-geral.jar` a partir da raiz do repositório.

## Licença

MIT. O motor oficial é MIT, © Receita Federal do Brasil / SERPRO.

# Runbook — subir os motores oficiais

Os dois motores são Java 25 + Spring + Flyway/SQLite. O MCP é apenas cliente:
sem o motor no ar, a tool responde erro (`UPSTREAM_UNAVAILABLE`), nunca uma
estimativa.

## Regime regular (porta 8080, base `/api`)

```sh
export JAVA_HOME=~/.local/jdk25
./mvnw flyway:migrate -Dflyway.configFiles=./flyway/flyway-pro.conf
./mvnw package -DskipTests
java -Dspring.profiles.active=offline -jar target/api-regime-geral.jar
```

Verificação rápida:

```sh
curl -fsS http://127.0.0.1:8080/api/api-docs >/dev/null && echo ok
curl -fsS http://127.0.0.1:8080/api/calculadora/dados-abertos/versao
```

## Simples Nacional (porta 8082, base `/api`)

Antes do migrate, **copie a pasta `flyway/` do repositório do regime regular**
para a raiz do repositório do Simples. Sem ela o migrate falha e a aplicação
sobe e morre com `SQLITE_CANTOPEN`.

```sh
export JAVA_HOME=~/.local/jdk25
./mvnw flyway:migrate -Dflyway.configFiles=./flyway/flyway-pro.conf
./mvnw package -DskipTests
java -Dspring.profiles.active=offline -jar target/api-simples-nacional.jar
```

Verificação rápida:

```sh
curl -fsS http://127.0.0.1:8082/api/api-docs >/dev/null && echo ok
curl -fsS http://127.0.0.1:8082/api/versao
```

## MCP

```sh
RTC_API_URL=http://127.0.0.1:8080/api \
SIMPLES_API_URL=http://127.0.0.1:8082/api \
curl -fsS "${RTC_API_URL:-http://127.0.0.1:8080/api}/dados-abertos/versao"
```

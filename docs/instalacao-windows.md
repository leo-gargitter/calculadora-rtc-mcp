# Instalação no Windows

O `rtc-mcp` é distribuído como binário único (sem dependências). Cada release do GitHub publica, para a versão `vX.Y.Z`:

| Asset | Uso |
|---|---|
| `rtc-mcp_X.Y.Z_windows_amd64.zip` | Windows 64-bit (Intel/AMD) |
| `rtc-mcp_X.Y.Z_windows_arm64.zip` | Windows ARM64 |
| `rtc-mcp_X.Y.Z_linux_<arch>.tar.gz`, `rtc-mcp_X.Y.Z_darwin_<arch>.tar.gz` | Linux/macOS (ver `scripts/install.sh`) |
| `SHA256SUMS` | hashes no formato `<hash>  <arquivo>` (dois espaços) |

Dentro do zip do Windows, `rtc-mcp.exe` vem na raiz (junto de `LICENSE` e `README.md`). Windows 32-bit não é suportado — não há asset para ele.

## Requisitos

| Requisito | Detalhe |
|---|---|
| Windows 64-bit | Windows 10/11 em `amd64` (Intel/AMD) ou `arm64`; 32-bit aborta com erro claro |
| PowerShell 5.1+ | o Windows PowerShell que já vem no Windows, ou `pwsh` 7+; internet só para baixar o instalador e a release |
| Política de execução | se `.\install.ps1` for bloqueado, rode com bypass pontual (seção 1) |
| OpenCode (opcional) | só para usar o `rtc-mcp` como servidor MCP; a configuração é a seção 4 |
| Java 25 (opcional) | só para subir a calculadora oficial localmente (seção 5); sem ela, o binário instala normalmente, mas as tools de cálculo respondem erro |

Não precisa de administrador: tudo fica no perfil do usuário (`%LOCALAPPDATA%\rtc-mcp\bin` e PATH do escopo `User`).

## 1. Instalação automática (PowerShell)

No PowerShell, cole e execute:

```powershell
irm https://raw.githubusercontent.com/leo-gargitter/calculadora-rtc-mcp/main/scripts/install.ps1 | iex
```

O instalador (`scripts/install.ps1`):

1. detecta a arquitetura em `$env:PROCESSOR_ARCHITECTURE` (`AMD64` → `amd64`, `ARM64` → `arm64`; outro valor, incluindo 32-bit, aborta com erro claro);
2. resolve a versão (a última release via API do GitHub, se `-Version` for omitido; formato fora de `X.Y.Z` falha antes de baixar qualquer coisa);
3. baixa o zip e o `SHA256SUMS` com TLS 1.2, confere o SHA-256 do zip contra o `SHA256SUMS` e aborta se divergir ou se o asset não estiver listado;
4. extrai o zip em um diretório temporário, move `rtc-mcp.exe` para o diretório de instalação e limpa o temporário;
5. adiciona o diretório de instalação ao PATH do usuário (persistente, sem duplicar) — feche e reabra o terminal para valer nas sessões já abertas;
6. imprime o snippet JSON para configurar o servidor no OpenCode (seção 4), já com o caminho do executável escapado.

Parâmetros:

| Parâmetro | Default | Descrição |
|---|---|---|
| `-Version` | última release | versão a instalar, com ou sem `v` (ex.: `v0.2.0`); formato inválido falha com mensagem clara, sem download |
| `-InstallDir` | `$env:LOCALAPPDATA\rtc-mcp\bin` | onde `rtc-mcp.exe` será instalado |
| `-NoPath` | — | não adiciona o `-InstallDir` ao PATH do usuário (alias de compatibilidade: `-NoPathUpdate`) |
| `-Uninstall` | — | desinstala (seção 6): remove o exe, limpa o PATH do usuário e apaga o diretório se ficar vazio |

Com a forma `irm | iex` só os defaults são usados. Para passar parâmetros, baixe o script e execute o arquivo:

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/leo-gargitter/calculadora-rtc-mcp/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1 -Version v0.2.0
.\install.ps1 -Version v0.2.0 -InstallDir C:\tools\rtc-mcp\bin -NoPath
```

Se a política de execução bloquear o arquivo baixado, rode com bypass pontual: `powershell -ExecutionPolicy Bypass -File .\install.ps1 -Version v0.2.0`.

## 2. Download manual do zip

1. Na [página de releases](https://github.com/leo-gargitter/calculadora-rtc-mcp/releases), baixe o asset da sua arquitetura (`*_windows_amd64.zip` ou `*_windows_arm64.zip`) e o `SHA256SUMS` da mesma release.
2. Confira o hash antes de extrair (os dois hashes precisam ser iguais, ignorando caixa):

    ```powershell
    Get-FileHash .\rtc-mcp_0.2.0_windows_amd64.zip -Algorithm SHA256
    Get-Content .\SHA256SUMS | Select-String 'rtc-mcp_0.2.0_windows_amd64.zip'
    ```

3. Extraia e instale o executável:

    ```powershell
    Expand-Archive .\rtc-mcp_0.2.0_windows_amd64.zip -DestinationPath .\rtc-mcp-extraido
    New-Item -ItemType Directory -Force "$env:LOCALAPPDATA\rtc-mcp\bin" | Out-Null
    Move-Item .\rtc-mcp-extraido\rtc-mcp.exe "$env:LOCALAPPDATA\rtc-mcp\bin\rtc-mcp.exe"
    ```

4. Adicione o diretório ao PATH — ver a próxima seção.

Substitua `0.2.0` pela versão baixada nos comandos acima.

## 3. PATH

O instalador adiciona o diretório de instalação à variável de ambiente `Path` do **escopo do usuário** (`User`, persistente no perfil, sem precisar de administrador) — por default `%LOCALAPPDATA%\rtc-mcp\bin`. A entrada não é duplicada se já existir.

Para conferir onde ficou:

```powershell
[Environment]::GetEnvironmentVariable('Path', 'User')
(Get-Command rtc-mcp).Source
```

Terminais já abertos não enxergam a mudança: feche e reabra o PowerShell/Windows Terminal.

Para adicionar manualmente (equivalente ao instalador, sem duplicar):

```powershell
$dir = "$env:LOCALAPPDATA\rtc-mcp\bin"
$atual = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($atual -split ';') -notcontains $dir) {
    $novo = (@($atual -split ';' | Where-Object { $_ }) + $dir) -join ';'
    [Environment]::SetEnvironmentVariable('Path', $novo, 'User')
}
```

Pela interface gráfica: Configurações → Sistema → Sobre → Variáveis de ambiente → em “Variáveis de ambiente do usuário”, edite `Path` → Novo → `%LOCALAPPDATA%\rtc-mcp\bin`.

## 4. Configuração no OpenCode

Ao final da instalação, o `install.ps1` imprime este snippet já com o caminho real do executável. Cole-o no `opencode.json` do projeto (raiz do workspace) ou no config global do usuário — ajustando o caminho se você instalou num `-InstallDir` diferente:

```json
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "servers": {
      "rtc": {
        "type": "local",
        "command": ["C:\\Users\\voce\\AppData\\Local\\rtc-mcp\\bin\\rtc-mcp.exe"],
        "environment": {
          "RTC_API_URL": "http://127.0.0.1:8080/api",
          "SIMPLES_API_URL": "http://127.0.0.1:8082/api"
        }
      }
    }
  }
}
```

Esse é o formato atual do OpenCode (`mcp.servers.<nome>`, `type: "local"`, `command` como array); em versões anteriores, sem o agrupamento `servers`, o mesmo bloco vai direto em `mcp.rtc`.

O catálogo (`rtc_buscar`, `rtc_classificar_operacao`, `rtc_aliquotas`) vem **embutido no binário** — não é preciso configurar banco nenhum. `RTC_DB_PATH` existe só como override avançado opcional: defina-o no `environment` apenas para apontar ao `calculadora-pro.db` do motor oficial quando a base dele for mais nova que a embutida.

Salvar o arquivo já recarrega os servidores MCP do OpenCode. Confira com `/mcps` dentro do OpenCode ou `opencode mcp list` no terminal: o `rtc` deve aparecer como conectado. Sem o motor oficial no ar (seção 5), ele conecta, mas as tools de cálculo respondem erro — nunca uma estimativa.

## 5. Rodar a calculadora oficial no Windows

O `rtc-mcp` é só o cliente MCP: o cálculo é do motor Java oficial (`ReceitaFederal/calculadora-rtc-regime-regular`). Sem o motor no ar, as tools respondem erro — nunca uma estimativa. Pré-requisito: **Java 25**.

Regime regular (porta 8080, base `/api`), no PowerShell:

```powershell
$env:JAVA_HOME = 'C:\caminho\para\o\jdk-25'   # ajuste para onde o JDK 25 foi instalado
java -version                                  # precisa mostrar a versão 25
git clone https://github.com/ReceitaFederal/calculadora-rtc-regime-regular C:\calculadora-rtc-regime-regular
Set-Location C:\calculadora-rtc-regime-regular
.\mvnw.cmd flyway:migrate -Dflyway.configFiles=.\flyway\flyway-pro.conf
.\mvnw.cmd package -DskipTests
java -Dspring.profiles.active=offline -jar target\api-regime-geral.jar
```

O `flyway:migrate` gera o `calculadora\db\calculadora-pro.db` sob a raiz do clone. Você não precisa apontar nada para ele: o `rtc-mcp` usa o catálogo embutido no binário. Só defina `RTC_DB_PATH` (seção 4) se quiser forçar a base do motor no lugar da embutida.

Verificação, em outro terminal (no PowerShell use `curl.exe`; `curl` sozinho é alias do `Invoke-WebRequest`):

```powershell
curl.exe -fsS http://127.0.0.1:8080/api/api-docs | Out-Null
curl.exe -fsS http://127.0.0.1:8080/api/calculadora/dados-abertos/versao
```

Simples Nacional (porta 8082): o procedimento é o mesmo — **copie antes a pasta `flyway/` do repositório do regime regular** para a raiz do repositório do Simples (sem ela o migrate falha e a aplicação morre com `SQLITE_CANTOPEN`) — trocando o jar para `target\api-simples-nacional.jar`.

Detalhes e verificação rápida dos dois motores: `docs/runbooks/upstream.md`.

## 6. Desinstalação

Baixe o script (como na seção 1) e rode:

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/leo-gargitter/calculadora-rtc-mcp/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1 -Uninstall
```

O `-Uninstall` remove `rtc-mcp.exe` do diretório de instalação (o default `%LOCALAPPDATA%\rtc-mcp\bin`; se você instalou com `-InstallDir` customizado, passe o mesmo `-InstallDir` agora), tira esse diretório do PATH do usuário e apaga o diretório se ele ficar vazio. É idempotente: rodar de novo só reporta que não há nada para remover. Com `-NoPath`, o PATH do usuário não é alterado.

```powershell
.\install.ps1 -Uninstall -InstallDir C:\tools\rtc-mcp\bin   # instalação customizada
.\install.ps1 -Uninstall -NoPath                            # mantém a entrada no PATH
```

Feche e reabra os terminais já abertos para a remoção do PATH valer neles. O instalador **não** altera seu `opencode.json`: remova manualmente a entrada `mcp.servers.rtc` dele, se tiver configurado na seção 4.

Manual (equivalente): apague `%LOCALAPPDATA%\rtc-mcp\bin\rtc-mcp.exe` (e a pasta, se vazia) e edite a variável `Path` do escopo do usuário (Configurações → Sistema → Sobre → Variáveis de ambiente) removendo a linha `%LOCALAPPDATA%\rtc-mcp\bin`.

## Testes do instalador

Os testes do `install.ps1` (Pester 5, sem rede — `Invoke-WebRequest` é simulado com mock) cobrem detecção de arquitetura, nome/URL do asset, verificação de checksum, PATH sem duplicar e remoção na desinstalação, formato de `-Version` e o snippet do OpenCode:

```powershell
Install-Module Pester -MinimumVersion 5.0.0 -Scope CurrentUser
Invoke-Pester -Path .\scripts\install.Tests.ps1 -Output Detailed
```

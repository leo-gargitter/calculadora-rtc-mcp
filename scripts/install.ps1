<#
.SYNOPSIS
    Instalador do rtc-mcp para Windows (PowerShell).

.DESCRIPTION
    Baixa o zip da release do GitHub (rtc-mcp_<versao>_windows_<arch>.zip),
    confere o SHA-256 contra o SHA256SUMS publicado, extrai rtc-mcp.exe para
    o diretório de instalação e adiciona esse diretório ao PATH do usuário
    (variável persistente, escopo User), sem duplicar entradas. Ao final,
    imprime o snippet JSON para configurar o servidor no OpenCode.

    Arquitetura detectada via $env:PROCESSOR_ARCHITECTURE (AMD64 ou ARM64).
    Windows 32-bit não é suportado: as releases só publicam binários 64-bit.

.PARAMETER Version
    Versão da release a instalar, com ou sem o prefixo "v" (ex.: v0.2.0 ou
    0.2.0). Vazio (ou "latest") instala a última release publicada, via API
    do GitHub. Formato inválido (fora de X.Y.Z[-sufixo]) falha na hora, com
    mensagem clara, antes de qualquer download.

.PARAMETER InstallDir
    Diretório onde rtc-mcp.exe será instalado.
    Default: $env:LOCALAPPDATA\rtc-mcp\bin

.PARAMETER NoPath
    Não adiciona o InstallDir ao PATH do usuário. Alias de compatibilidade:
    -NoPathUpdate. Na desinstalação, -NoPath mantém a entrada no PATH.

.PARAMETER Uninstall
    Desinstala: remove rtc-mcp.exe do InstallDir (default: o mesmo da
    instalação), tira o InstallDir do PATH do usuário (salvo com -NoPath)
    e apaga o diretório se ele ficar vazio. Não mexe no opencode.json —
    remova manualmente o servidor "rtc" dele, se tiver configurado.

.EXAMPLE
    Instalação rápida (última release, defaults) — cole no PowerShell:

        irm https://raw.githubusercontent.com/leo-gargitter/calculadora-rtc-mcp/main/scripts/install.ps1 | iex

.EXAMPLE
    Versão específica e/ou outro diretório (baixando o script antes):

        Invoke-WebRequest https://raw.githubusercontent.com/leo-gargitter/calculadora-rtc-mcp/main/scripts/install.ps1 -OutFile .\install.ps1
        .\install.ps1 -Version v0.2.0 -InstallDir C:\tools\rtc-mcp\bin -NoPath

.EXAMPLE
    Desinstalar (usa o -InstallDir default; passe o mesmo -InstallDir se a
    instalação foi customizada):

        .\install.ps1 -Uninstall

.NOTES
    Testes (Pester 5, sem rede): scripts/install.Tests.ps1
    As funções puras (Get-WindowsArch, Get-AssetName, Get-AssetUrl,
    Get-ExpectedHash, Test-Hash, Add-PathEntry, Get-PathWithoutEntry,
    Get-OpenCodeConfigSnippet) não acessam a rede e são exercitadas pelos
    testes; dot-source (`. .\install.ps1`) carrega as funções sem executar
    a instalação.
#>
[CmdletBinding()]
param(
    [string]$Version = '',
    [string]$InstallDir = '',
    [Alias('NoPathUpdate')]
    [switch]$NoPath,
    [switch]$Uninstall
)

$ErrorActionPreference = 'Stop'

# Diretório padrão resolvido em tempo de execução: avaliar
# Join-Path $env:LOCALAPPDATA no param() quebra quando a variável não existe
# (dot-source em Linux/macOS, por exemplo).
function Get-DefaultInstallDir {
    if ($env:LOCALAPPDATA) { return (Join-Path $env:LOCALAPPDATA 'rtc-mcp\bin') }
    if ($HOME) { return (Join-Path $HOME '.local/bin') }
    throw 'Nao foi possivel determinar o diretorio de instalacao; use -InstallDir.'
}

function Get-WindowsArch {
    <#
    .SYNOPSIS
        Mapeia $env:PROCESSOR_ARCHITECTURE para o arch usado nos assets da
        release: "amd64" para AMD64, "arm64" para ARM64. Qualquer outro
        valor (inclui x86/32-bit e vazio) é erro claro.
    #>
    [CmdletBinding()]
    param(
        [string]$ProcessorArchitecture = $env:PROCESSOR_ARCHITECTURE
    )

    if ([string]::IsNullOrWhiteSpace($ProcessorArchitecture)) {
        throw "Arquitetura nao detectada: variavel PROCESSOR_ARCHITECTURE vazia. Suportado: AMD64 e ARM64 (Windows 64-bit); Windows 32-bit nao e suportado."
    }

    switch ($ProcessorArchitecture.Trim().ToUpperInvariant()) {
        'AMD64' { return 'amd64' }
        'ARM64' { return 'arm64' }
        default {
            throw "Arquitetura nao suportada: '$ProcessorArchitecture'. Suportado: AMD64 e ARM64 (Windows 64-bit); Windows 32-bit nao e suportado."
        }
    }
}

function Get-NormalizedVersion {
    <#
    .SYNOPSIS
        Normaliza a versão removendo espaços e um prefixo "v"/"V" inicial:
        "v0.2.0" -> "0.2.0". Versão vazia ou fora do formato X.Y.Z[-sufixo]
        é erro claro.
    #>
    [CmdletBinding()]
    param(
        [AllowEmptyString()]
        [string]$Version = ''
    )

    $normalized = ($Version.Trim() -replace '^[vV]', '')
    if ([string]::IsNullOrWhiteSpace($normalized) -or $normalized -notmatch '^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$') {
        throw "Versao invalida: '$Version'. Informe uma versao como v0.2.0 (ou omita para a ultima release)."
    }
    return $normalized
}

function Get-AssetName {
    <#
    .SYNOPSIS
        Nome do asset Windows da release. O .goreleaser.yaml usa
        {{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }} com formato
        zip no Windows, ex.: rtc-mcp_0.2.0_windows_amd64.zip
    #>
    [CmdletBinding()]
    param(
        [AllowEmptyString()]
        [string]$Version = '',

        [AllowEmptyString()]
        [string]$Arch = ''
    )

    $versionWithoutV = Get-NormalizedVersion -Version $Version
    $archNormalized = $Arch.Trim().ToLowerInvariant()
    if ($archNormalized -notin @('amd64', 'arm64')) {
        throw "Arquitetura invalida: '$Arch'. Suportado: amd64, arm64."
    }
    return "rtc-mcp_${versionWithoutV}_windows_${archNormalized}.zip"
}

function Get-ReleaseBaseUrl {
    <#
    .SYNOPSIS
        URL base de download da release:
        https://github.com/leo-gargitter/calculadora-rtc-mcp/releases/download/v<versao>
    #>
    [CmdletBinding()]
    param(
        [AllowEmptyString()]
        [string]$Version = ''
    )

    $tag = "v$(Get-NormalizedVersion -Version $Version)"
    return "https://github.com/leo-gargitter/calculadora-rtc-mcp/releases/download/$tag"
}

function Get-AssetUrl {
    <#
    .SYNOPSIS
        URL completa do zip Windows da release (base + nome do asset).
    #>
    [CmdletBinding()]
    param(
        [AllowEmptyString()]
        [string]$Version = '',

        [AllowEmptyString()]
        [string]$Arch = ''
    )

    $base = Get-ReleaseBaseUrl -Version $Version
    $asset = Get-AssetName -Version $Version -Arch $Arch
    return "$base/$asset"
}

function Get-ExpectedHash {
    <#
    .SYNOPSIS
        Extrai do conteúdo do SHA256SUMS (linhas "<hash>  <arquivo>") o
        hash SHA-256 esperado para $AssetName, em minúsculas. Se o arquivo
        não estiver listado, lança erro (o instalador aborta).

    .PARAMETER SumsContent
        Conteúdo textual do SHA256SUMS (não um caminho): mantém a função
        pura e testável sem rede e sem arquivos.
    #>
    [CmdletBinding()]
    param(
        [Parameter(Mandatory = $true)]
        [string]$AssetName,

        [Parameter(Mandatory = $true)]
        [AllowEmptyString()]
        [string]$SumsContent
    )

    foreach ($line in ($SumsContent -split "`r?`n")) {
        $trimmed = $line.Trim()
        if (-not $trimmed) { continue }
        $parts = $trimmed -split '\s+'
        if ($parts.Count -lt 2) { continue }
        $fileName = ($parts[1] -replace '^\*', '')
        if ($fileName -eq $AssetName) {
            return $parts[0].ToLowerInvariant()
        }
    }
    throw "Asset '$AssetName' nao encontrado em SHA256SUMS. Download abortado."
}

function Test-Hash {
    <#
    .SYNOPSIS
        Confere o SHA-256 de um arquivo local contra o hash esperado.
        Retorna $true se conferem (comparação sem caixa) e $false se
        divergem; a decisão de abortar é do chamador. Não usa rede.
    #>
    [CmdletBinding()]
    param(
        [Parameter(Mandatory = $true)]
        [string]$Path,

        [Parameter(Mandatory = $true)]
        [string]$ExpectedHash
    )

    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) {
        throw "Arquivo nao encontrado para verificacao de checksum: $Path"
    }
    $actual = (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash.ToLowerInvariant()
    return ($actual -eq $ExpectedHash.Trim().ToLowerInvariant())
}

function Add-PathEntry {
    <#
    .SYNOPSIS
        Devolve a string de PATH com $Entry acrescentada ao final, sem
        duplicar: entradas existentes são comparadas sem caixa e ignorando
        uma barra final; entradas vazias são descartadas. Função pura
        (string -> string), sem tocar no ambiente.
    #>
    [CmdletBinding()]
    param(
        [AllowEmptyString()]
        [string]$CurrentPath = '',

        [Parameter(Mandatory = $true)]
        [string]$Entry
    )

    $entry = $Entry.Trim()
    $entryKey = $entry.TrimEnd([char]'\')
    $entries = @()
    if (-not [string]::IsNullOrWhiteSpace($CurrentPath)) {
        $entries = @($CurrentPath -split ';' | ForEach-Object { $_.Trim() } | Where-Object { $_ })
    }

    $alreadyPresent = $false
    foreach ($existing in $entries) {
        if ($existing.TrimEnd([char]'\') -eq $entryKey) {
            $alreadyPresent = $true
            break
        }
    }
    if (-not $alreadyPresent) {
        $entries += $entry
    }
    return ($entries -join ';')
}

function Get-PathWithoutEntry {
    <#
    .SYNOPSIS
        Devolve a string de PATH sem as entradas iguais a $Entry (mesma
        comparação de Add-PathEntry: sem caixa, ignorando uma barra final;
        entradas vazias são descartadas). Função pura (string -> string),
        sem tocar no ambiente.
    #>
    [CmdletBinding()]
    param(
        [AllowEmptyString()]
        [string]$CurrentPath = '',

        [Parameter(Mandatory = $true)]
        [string]$Entry
    )

    $entryKey = $Entry.Trim().TrimEnd([char]'\')
    $entries = @()
    if (-not [string]::IsNullOrWhiteSpace($CurrentPath)) {
        $entries = @($CurrentPath -split ';' | ForEach-Object { $_.Trim() } | Where-Object { $_ })
    }

    $kept = @()
    foreach ($existing in $entries) {
        if ($existing.TrimEnd([char]'\') -ne $entryKey) {
            $kept += $existing
        }
    }
    return ($kept -join ';')
}

function Invoke-DownloadFile {
    <#
    .SYNOPSIS
        Baixa um arquivo via Invoke-WebRequest (TLS 1.2 já habilitado pelo
        chamador). Falha de rede vira erro claro com a URL. Separada como
        função para os testes simularem Invoke-WebRequest com mock.
    #>
    [CmdletBinding()]
    param(
        [Parameter(Mandatory = $true)]
        [string]$Uri,

        [Parameter(Mandatory = $true)]
        [string]$OutFile
    )

    try {
        Invoke-WebRequest -Uri $Uri -OutFile $OutFile -UseBasicParsing
    } catch {
        throw "Falha ao baixar ${Uri}: $($_.Exception.Message)"
    }
}

function Get-LatestVersion {
    <#
    .SYNOPSIS
        Descobre a tag da última release pública na API do GitHub.
    #>
    [CmdletBinding()]
    param(
        [string]$Repo = 'leo-gargitter/calculadora-rtc-mcp'
    )

    try {
        $release = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest" -Headers @{ 'User-Agent' = 'rtc-mcp-installer' }
    } catch {
        throw "Nao foi possivel descobrir a ultima release de ${Repo}: $($_.Exception.Message)"
    }
    if (-not $release.tag_name) {
        throw "Nao foi possivel descobrir a ultima release de ${Repo}: resposta sem tag_name."
    }
    return [string]$release.tag_name
}

function Resolve-Version {
    <#
    .SYNOPSIS
        Normaliza -Version para a tag com "v". Vazio ou "latest" consulta a
        última release; "0.2.0" vira "v0.2.0".
    #>
    [CmdletBinding()]
    param(
        [string]$Version = ''
    )

    if ([string]::IsNullOrWhiteSpace($Version) -or $Version.Trim() -eq 'latest') {
        return Get-LatestVersion
    }
    return "v$(Get-NormalizedVersion -Version $Version)"
}

function Add-InstallDirToUserPath {
    <#
    .SYNOPSIS
        Adiciona $InstallDir ao PATH do usuário (escopo 'User', persistente,
        via [Environment]::SetEnvironmentVariable) usando Add-PathEntry,
        sem duplicar; também atualiza o PATH da sessão atual. O usuário
        precisa reabrir terminais já abertos para enxergar a mudança.
    #>
    [CmdletBinding()]
    param(
        [Parameter(Mandatory = $true)]
        [string]$InstallDir
    )

    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $newUserPath = Add-PathEntry -CurrentPath $userPath -Entry $InstallDir
    if ($newUserPath -ne $userPath) {
        [Environment]::SetEnvironmentVariable('Path', $newUserPath, 'User')
        $env:Path = Add-PathEntry -CurrentPath $env:Path -Entry $InstallDir
        Write-Host "$InstallDir adicionado ao PATH do usuario (persistente). Feche e reabra o terminal para aplicar nas sessoes ja abertas."
    } else {
        Write-Host "$InstallDir ja esta no PATH do usuario; nada a alterar."
    }
}

function Remove-InstallDirFromUserPath {
    <#
    .SYNOPSIS
        Tira $InstallDir do PATH do usuário (escopo 'User') usando
        Get-PathWithoutEntry; também atualiza o PATH da sessão atual. Sem erro
        se a entrada não estiver lá (idempotente).
    #>
    [CmdletBinding(SupportsShouldProcess = $true)]
    param(
        [Parameter(Mandatory = $true)]
        [string]$InstallDir
    )

    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $newUserPath = Get-PathWithoutEntry -CurrentPath $userPath -Entry $InstallDir
    if (-not [string]::IsNullOrWhiteSpace($userPath) -and $newUserPath -ne $userPath -and $PSCmdlet.ShouldProcess($InstallDir, 'Remover do PATH do usuario')) {
        [Environment]::SetEnvironmentVariable('Path', $newUserPath, 'User')
        $env:Path = Get-PathWithoutEntry -CurrentPath $env:Path -Entry $InstallDir
        Write-Host "$InstallDir removido do PATH do usuario. Feche e reabra o terminal para aplicar nas sessoes ja abertas."
    } elseif (-not [string]::IsNullOrWhiteSpace($userPath) -and $newUserPath -ne $userPath) {
        Write-Host "O que faria: remover $InstallDir do PATH do usuario (-WhatIf)."
    } else {
        Write-Host "$InstallDir nao esta no PATH do usuario; nada a alterar."
    }
}

function Get-OpenCodeConfigSnippet {
    <#
    .SYNOPSIS
        Snippet JSON (schema atual do OpenCode, mcp.servers) para o
        servidor local "rtc", com o caminho absoluto do executável já
        escapado para JSON (contrabarras dobradas). Não inclui
        RTC_DB_PATH: o catálogo vem embutido no binário; ele é só um
        override avançado opcional. Função pura, sem rede/sem disco.
    #>
    [CmdletBinding()]
    param(
        [Parameter(Mandatory = $true)]
        [string]$ExePath
    )

    $escaped = $ExePath.Replace('\', '\\').Replace('"', '\"')
    return @"
{
  "`$schema": "https://opencode.ai/config.json",
  "mcp": {
    "servers": {
      "rtc": {
        "type": "local",
        "command": ["$escaped"],
        "environment": {
          "RTC_API_URL": "http://127.0.0.1:8080/api",
          "SIMPLES_API_URL": "http://127.0.0.1:8082/api"
        }
      }
    }
  }
}
"@
}

function Install-RtcMcp {
    <#
    .SYNOPSIS
        Fluxo completo: resolve a versão, baixa o zip e o SHA256SUMS em
        TLS 1.2, verifica o hash (abortando se divergir ou se o asset não
        estiver listado), extrai em diretório temporário, move rtc-mcp.exe
        para $InstallDir, limpa o temporário e atualiza o PATH do usuário.
    #>
    [CmdletBinding()]
    param(
        [string]$Version = '',
        [string]$InstallDir = (Join-Path $env:LOCALAPPDATA 'rtc-mcp\bin'),
        [Alias('NoPathUpdate')]
        [switch]$NoPath
    )

    # TLS 1.2 (necessário no Windows PowerShell 5.1, que ainda pode negociar
    # TLS mais antigo por default). O -bor preserva protocolos já ativos.
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $arch = Get-WindowsArch -ProcessorArchitecture $env:PROCESSOR_ARCHITECTURE
    $tag = Resolve-Version -Version $Version
    $assetName = Get-AssetName -Version $tag -Arch $arch
    $assetUrl = Get-AssetUrl -Version $tag -Arch $arch
    $sumsUrl = "$(Get-ReleaseBaseUrl -Version $tag)/SHA256SUMS"

    Write-Host "Baixando rtc-mcp $tag (windows/$arch)..."
    Write-Host "  $assetUrl"

    $tmpRoot = Join-Path ([System.IO.Path]::GetTempPath()) ("rtc-mcp-" + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmpRoot | Out-Null
    try {
        $zipPath = Join-Path $tmpRoot $assetName
        $sumsPath = Join-Path $tmpRoot 'SHA256SUMS'
        Invoke-DownloadFile -Uri $assetUrl -OutFile $zipPath
        Invoke-DownloadFile -Uri $sumsUrl -OutFile $sumsPath

        $sumsContent = Get-Content -LiteralPath $sumsPath -Raw
        $expectedHash = Get-ExpectedHash -AssetName $assetName -SumsContent $sumsContent
        if (-not (Test-Hash -Path $zipPath -ExpectedHash $expectedHash)) {
            $actualHash = (Get-FileHash -LiteralPath $zipPath -Algorithm SHA256).Hash.ToLowerInvariant()
            throw "Checksum SHA256 invalido para $assetName. Esperado: $expectedHash. Obtido: $actualHash. Download abortado."
        }
        Write-Host "Checksum SHA256 conferido: $expectedHash"

        $extractDir = Join-Path $tmpRoot 'extraido'
        Expand-Archive -LiteralPath $zipPath -DestinationPath $extractDir
        $exe = Get-ChildItem -LiteralPath $extractDir -Recurse -Filter 'rtc-mcp.exe' | Select-Object -First 1
        if (-not $exe) {
            throw "rtc-mcp.exe nao encontrado dentro de $assetName. Download abortado."
        }

        New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
        $destExe = Join-Path $InstallDir 'rtc-mcp.exe'
        Move-Item -LiteralPath $exe.FullName -Destination $destExe -Force
        Write-Host "Instalado: $destExe"

        if ($NoPath) {
            Write-Host "-NoPath informado: $InstallDir nao foi adicionado ao PATH do usuario."
        } else {
            Add-InstallDirToUserPath -InstallDir $InstallDir
        }

        Write-Host ''
        Write-Host 'Para configurar no OpenCode (arquivo opencode.json do projeto ou global), adicione o servidor rtc:'
        Write-Host (Get-OpenCodeConfigSnippet -ExePath $destExe)
    } finally {
        if (Test-Path -LiteralPath $tmpRoot) {
            Remove-Item -LiteralPath $tmpRoot -Recurse -Force -ErrorAction SilentlyContinue
        }
    }
}

function Remove-RtcMcpInstallation {
    <#
    .SYNOPSIS
        Desinstalação: remove rtc-mcp.exe de $InstallDir, tira $InstallDir
        do PATH do usuário (salvo com -NoPath) e apaga o diretório se ele
        ficar vazio. Idempotente: sem exe, reporta que não há nada para
        remover. Não altera o opencode.json do usuário.
    #>
    [CmdletBinding(SupportsShouldProcess = $true)]
    param(
        [Parameter(Mandatory = $true)]
        [string]$InstallDir,

        [Alias('NoPathUpdate')]
        [switch]$NoPath
    )

    $exePath = Join-Path $InstallDir 'rtc-mcp.exe'
    $removedSomething = $false
    if (Test-Path -LiteralPath $exePath -PathType Leaf) {
        if ($PSCmdlet.ShouldProcess($exePath, 'Remover rtc-mcp.exe')) {
            Remove-Item -LiteralPath $exePath -Force
        }
        Write-Host "Removido: $exePath"
        $removedSomething = $true
    }

    if ($NoPath) {
        Write-Host "-NoPath informado: o PATH do usuario nao foi alterado."
    } else {
        Remove-InstallDirFromUserPath -InstallDir $InstallDir
    }

    if (Test-Path -LiteralPath $InstallDir -PathType Container) {
        $restante = @(Get-ChildItem -LiteralPath $InstallDir -Force -ErrorAction SilentlyContinue)
        if ($restante.Count -eq 0) {
            if ($PSCmdlet.ShouldProcess($InstallDir, 'Remover diretorio de instalacao vazio')) {
                Remove-Item -LiteralPath $InstallDir -Force
            }
            Write-Host "Diretorio de instalacao vazio removido: $InstallDir"
            $removedSomething = $true
        }
    }

    if (-not $removedSomething) {
        Write-Host "Nada para remover em ${InstallDir}: rtc-mcp.exe nao encontrado."
    }
    Write-Host 'Se voce configurou o OpenCode, remova tambem a entrada "rtc" (mcp.servers.rtc) do seu opencode.json.'
}

# Só executa a instalação quando o script é chamado de verdade
# (.\install.ps1, powershell -File ou irm | iex). No dot-source
# (`. .\install.ps1`, usado pelos testes Pester), $MyInvocation.InvocationName
# é '.' e apenas as funções são carregadas.
if ($MyInvocation.InvocationName -ne '.') {
    if ($env:OS -ne 'Windows_NT') {
        throw 'Este instalador e para Windows. Em Linux ou macOS use scripts/install.sh.'
    }
    if ([string]::IsNullOrWhiteSpace($InstallDir)) { $InstallDir = Get-DefaultInstallDir }
    try {
        if ($Uninstall) {
            Remove-RtcMcpInstallation -InstallDir $InstallDir -NoPath:$NoPath
        } else {
            Install-RtcMcp -Version $Version -InstallDir $InstallDir -NoPath:$NoPath
        }
    } catch {
        Write-Host "erro: $($_.Exception.Message)" -ForegroundColor Red
        exit 1
    }
}

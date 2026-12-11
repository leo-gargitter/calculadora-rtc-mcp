<#
.SYNOPSIS
    Testes Pester 5 do instalador Windows (scripts/install.ps1).

.DESCRIPTION
    Cobrem as funções puras do instalador SEM rede: detecção de
    arquitetura, montagem do nome do asset e da URL de download,
    verificação de checksum (extração do hash esperado do SHA256SUMS e
    conferência do SHA-256 de um arquivo local), PATH sem duplicar (e
    remoção na desinstalação), validação do formato de -Version e o
    snippet JSON do OpenCode.

    O download é exercitado com Invoke-WebRequest (e a descoberta da
    última release com Invoke-RestMethod) simulados via Mock do Pester —
    nenhum teste acessa a rede.

.EXAMPLE
    Na raiz do repositório, com Pester 5 instalado:

        Invoke-Pester -Path .\scripts\install.Tests.ps1 -Output Detailed

    Instalar o Pester 5 (uma vez, PowerShell 5.1+ ou 7+):

        Install-Module Pester -MinimumVersion 5.0.0 -Scope CurrentUser
#>

BeforeAll {
    # Dot-source carrega só as funções: a guarda em install.ps1
    # ($MyInvocation.InvocationName -ne '.') impede a instalação.
    . (Join-Path $PSScriptRoot 'install.ps1')

    # SHA-256 conhecido do conteúdo "abc" (sem newline), vetor padrão.
    $script:HashDeAbc = 'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad'
}

Describe 'Get-WindowsArch' {
    It 'mapeia AMD64 para amd64' {
        Get-WindowsArch -ProcessorArchitecture 'AMD64' | Should -Be 'amd64'
    }

    It 'mapeia ARM64 para arm64' {
        Get-WindowsArch -ProcessorArchitecture 'ARM64' | Should -Be 'arm64'
    }

    It 'aceita a arquitetura em caixa baixa' {
        Get-WindowsArch -ProcessorArchitecture 'arm64' | Should -Be 'arm64'
        Get-WindowsArch -ProcessorArchitecture 'amd64' | Should -Be 'amd64'
    }

    It 'falha em 32-bit (x86) com mensagem clara' {
        { Get-WindowsArch -ProcessorArchitecture 'x86' } | Should -Throw '*32-bit*'
    }

    It 'falha em arquitetura desconhecida citando o valor recebido' {
        { Get-WindowsArch -ProcessorArchitecture 'MIPS' } | Should -Throw '*MIPS*'
    }

    It 'falha quando PROCESSOR_ARCHITECTURE esta vazia' {
        { Get-WindowsArch -ProcessorArchitecture '' } | Should -Throw '*32-bit*'
    }
}

Describe 'Get-AssetName' {
    It 'monta o nome do asset com versao com prefixo v' {
        Get-AssetName -Version 'v0.2.0' -Arch 'amd64' | Should -Be 'rtc-mcp_0.2.0_windows_amd64.zip'
    }

    It 'monta o nome do asset sem o prefixo v, para arm64' {
        Get-AssetName -Version '0.2.0' -Arch 'arm64' | Should -Be 'rtc-mcp_0.2.0_windows_arm64.zip'
    }

    It 'rejeita arquitetura fora de amd64/arm64' {
        { Get-AssetName -Version 'v0.2.0' -Arch 'x86' } | Should -Throw '*Arquitetura*'
    }

    It 'rejeita versao vazia' {
        { Get-AssetName -Version '' -Arch 'amd64' } | Should -Throw '*Versao invalida*'
    }
}

Describe 'Get-AssetUrl' {
    It 'monta a URL completa do zip na release' {
        Get-AssetUrl -Version 'v1.2.3' -Arch 'arm64' |
            Should -Be 'https://github.com/leo-gargitter/calculadora-rtc-mcp/releases/download/v1.2.3/rtc-mcp_1.2.3_windows_arm64.zip'
    }

    It 'aceita versao sem o prefixo v' {
        Get-AssetUrl -Version '1.2.3' -Arch 'amd64' |
            Should -Be 'https://github.com/leo-gargitter/calculadora-rtc-mcp/releases/download/v1.2.3/rtc-mcp_1.2.3_windows_amd64.zip'
    }
}

Describe 'Get-ExpectedHash' {
    BeforeAll {
        $script:Sums = @"
$($script:HashDeAbc)  rtc-mcp_0.2.0_windows_amd64.zip
$('b' * 64)  rtc-mcp_0.2.0_windows_arm64.zip
$('c' * 64)  rtc-mcp_0.2.0_linux_amd64.tar.gz
"@
    }

    It 'extrai o hash do asset pedido, ignorando os demais' {
        Get-ExpectedHash -AssetName 'rtc-mcp_0.2.0_windows_amd64.zip' -SumsContent $script:Sums |
            Should -Be $script:HashDeAbc
        Get-ExpectedHash -AssetName 'rtc-mcp_0.2.0_windows_arm64.zip' -SumsContent $script:Sums |
            Should -Be ('b' * 64)
    }

    It 'normaliza o hash para minusculas' {
        $sumsMaiusculo = "$($script:HashDeAbc.ToUpperInvariant())  rtc-mcp_0.2.0_windows_amd64.zip"
        Get-ExpectedHash -AssetName 'rtc-mcp_0.2.0_windows_amd64.zip' -SumsContent $sumsMaiusculo |
            Should -Be $script:HashDeAbc
    }

    It 'tolera CRLF e linhas em branco no SHA256SUMS' {
        $sumsCrlf = "`r`n$($script:HashDeAbc)  rtc-mcp_0.2.0_windows_amd64.zip`r`n`r`n"
        Get-ExpectedHash -AssetName 'rtc-mcp_0.2.0_windows_amd64.zip' -SumsContent $sumsCrlf |
            Should -Be $script:HashDeAbc
    }

    It 'falha quando o asset nao esta listado no SHA256SUMS' {
        { Get-ExpectedHash -AssetName 'rtc-mcp_9.9.9_windows_amd64.zip' -SumsContent $script:Sums } |
            Should -Throw '*SHA256SUMS*'
    }
}

Describe 'Test-Hash' {
    BeforeAll {
        $script:Arquivo = Join-Path $TestDrive 'arquivo-teste.bin'
        Set-Content -LiteralPath $script:Arquivo -Value 'abc' -NoNewline
    }

    It 'aceita o hash correto' {
        Test-Hash -Path $script:Arquivo -ExpectedHash $script:HashDeAbc | Should -BeTrue
    }

    It 'rejeita hash divergente' {
        Test-Hash -Path $script:Arquivo -ExpectedHash ('0' * 64) | Should -BeFalse
    }

    It 'compara sem caixa (hash esperado em maiusculas)' {
        Test-Hash -Path $script:Arquivo -ExpectedHash $script:HashDeAbc.ToUpperInvariant() | Should -BeTrue
    }

    It 'fluxo completo: hash do SHA256SUMS confere com o arquivo' {
        $sums = "$($script:HashDeAbc)  asset.zip"
        $esperado = Get-ExpectedHash -AssetName 'asset.zip' -SumsContent $sums
        Test-Hash -Path $script:Arquivo -ExpectedHash $esperado | Should -BeTrue
    }

    It 'fluxo completo: arquivo adulterado nao confere com o SHA256SUMS' {
        $adulterado = Join-Path $TestDrive 'adulterado.bin'
        Set-Content -LiteralPath $adulterado -Value 'abd' -NoNewline
        $sums = "$($script:HashDeAbc)  asset.zip"
        $esperado = Get-ExpectedHash -AssetName 'asset.zip' -SumsContent $sums
        Test-Hash -Path $adulterado -ExpectedHash $esperado | Should -BeFalse
    }
}

Describe 'Add-PathEntry' {
    It 'acrescenta a entrada ausente ao final' {
        Add-PathEntry -CurrentPath 'C:\Windows;C:\Tools' -Entry 'C:\Users\eu\AppData\Local\rtc-mcp\bin' |
            Should -Be 'C:\Windows;C:\Tools;C:\Users\eu\AppData\Local\rtc-mcp\bin'
    }

    It 'nao duplica quando a entrada ja esta presente' {
        $atual = 'C:\Windows;C:\Users\eu\AppData\Local\rtc-mcp\bin'
        Add-PathEntry -CurrentPath $atual -Entry 'C:\Users\eu\AppData\Local\rtc-mcp\bin' |
            Should -Be $atual
    }

    It 'nao duplica ignorando caixa e barra final' {
        $atual = 'c:\users\eu\appdata\local\rtc-mcp\bin\'
        $resultado = Add-PathEntry -CurrentPath $atual -Entry 'C:\Users\eu\AppData\Local\rtc-mcp\bin'
        ($resultado -split ';').Count | Should -Be 1
        $resultado | Should -Be $atual
    }

    It 'PATH vazio vira apenas a entrada' {
        Add-PathEntry -CurrentPath '' -Entry 'C:\tools\rtc-mcp\bin' |
            Should -Be 'C:\tools\rtc-mcp\bin'
    }

    It 'descarta entradas vazias do PATH atual' {
        Add-PathEntry -CurrentPath 'C:\A;;C:\B;' -Entry 'C:\tools\rtc-mcp\bin' |
            Should -Be 'C:\A;C:\B;C:\tools\rtc-mcp\bin'
    }
}

Describe 'Invoke-DownloadFile' {
    It 'baixa via Invoke-WebRequest repassando Uri e OutFile (mock, sem rede)' {
        Mock Invoke-WebRequest {
            Set-Content -LiteralPath $OutFile -Value 'fake-zip' -NoNewline
        }

        $destino = Join-Path $TestDrive 'asset.zip'
        Invoke-DownloadFile -Uri 'https://github.com/leo-gargitter/calculadora-rtc-mcp/releases/download/v0.2.0/rtc-mcp_0.2.0_windows_amd64.zip' -OutFile $destino

        Should -Invoke Invoke-WebRequest -Times 1 -Exactly -ParameterFilter {
            $Uri -like '*rtc-mcp_0.2.0_windows_amd64.zip' -and $OutFile -like '*asset.zip*'
        }
        Get-Content -LiteralPath $destino -Raw | Should -Be 'fake-zip'
    }

    It 'transforma falha do download em erro com a URL' {
        Mock Invoke-WebRequest { throw 'falha de rede simulada' }
        $destino = Join-Path $TestDrive 'asset.zip'
        { Invoke-DownloadFile -Uri 'https://exemplo.invalid/rtc-mcp_0.2.0_windows_amd64.zip' -OutFile $destino } |
            Should -Throw '*exemplo.invalid*'
    }
}

Describe 'Resolve-Version' {
    It 'normaliza versao sem prefixo para a tag com v (sem rede)' {
        Resolve-Version -Version '1.2.3' | Should -Be 'v1.2.3'
        Resolve-Version -Version 'v1.2.3' | Should -Be 'v1.2.3'
    }

    It 'busca a ultima release quando a versao e omitida (mock, sem rede)' {
        Mock Invoke-RestMethod { [pscustomobject]@{ tag_name = 'v9.9.9' } }
        Resolve-Version -Version '' | Should -Be 'v9.9.9'
        Resolve-Version -Version 'latest' | Should -Be 'v9.9.9'
    }
}

Describe 'Get-NormalizedVersion (formato de -Version)' {
    It 'remove o prefixo v e aceita sufixo de pre-release/build' {
        Get-NormalizedVersion -Version ' v1.2.3 ' | Should -Be '1.2.3'
        Get-NormalizedVersion -Version '1.2.3-rc1' | Should -Be '1.2.3-rc1'
    }

    It 'rejeita texto livre antes de qualquer download, com mensagem clara' {
        { Get-NormalizedVersion -Version 'versao-invalida' } | Should -Throw '*Versao invalida*'
        { Resolve-Version -Version 'banana' } | Should -Throw '*Versao invalida*'
    }

    It 'rejeita formato incompleto (sem os tres componentes)' {
        { Get-NormalizedVersion -Version 'v1.2' } | Should -Throw '*Versao invalida*'
        { Get-NormalizedVersion -Version '1.2.x' } | Should -Throw '*Versao invalida*'
    }
}

Describe 'Get-PathWithoutEntry' {
    It 'remove a entrada presente, mantendo as demais' {
        Get-PathWithoutEntry -CurrentPath 'C:\Windows;C:\Users\eu\AppData\Local\rtc-mcp\bin;C:\Tools' -Entry 'C:\Users\eu\AppData\Local\rtc-mcp\bin' |
            Should -Be 'C:\Windows;C:\Tools'
    }

    It 'remove ignorando caixa e barra final' {
        Get-PathWithoutEntry -CurrentPath 'C:\Windows;c:\users\eu\appdata\local\rtc-mcp\bin\' -Entry 'C:\Users\eu\AppData\Local\rtc-mcp\bin' |
            Should -Be 'C:\Windows'
    }

    It 'remove todas as ocorrencias e nao altera PATH sem a entrada' {
        Get-PathWithoutEntry -CurrentPath 'C:\A;C:\B;C:\A' -Entry 'C:\A' | Should -Be 'C:\B'
        Get-PathWithoutEntry -CurrentPath 'C:\Windows;C:\Tools' -Entry 'C:\tools\rtc-mcp\bin' |
            Should -Be 'C:\Windows;C:\Tools'
    }

    It 'PATH vazio continua vazio' {
        Get-PathWithoutEntry -CurrentPath '' -Entry 'C:\tools\rtc-mcp\bin' | Should -Be ''
    }
}

Describe 'Get-OpenCodeConfigSnippet' {
    BeforeAll {
        $script:Exe = 'C:\Users\eu\AppData\Local\rtc-mcp\bin\rtc-mcp.exe'
        $script:Snippet = Get-OpenCodeConfigSnippet -ExePath $script:Exe
    }

    It 'gera JSON valido com o servidor local rtc e o caminho escapado' {
        $config = $script:Snippet | ConvertFrom-Json
        $config.mcp.servers.rtc.type | Should -Be 'local'
        $config.mcp.servers.rtc.command[0] | Should -Be $script:Exe
        $config.mcp.servers.rtc.environment.RTC_API_URL | Should -Be 'http://127.0.0.1:8080/api'
    }

    It 'nao inclui RTC_DB_PATH (catalogo embutido; override opcional)' {
        $script:Snippet | Should -Not -Match 'RTC_DB_PATH'
    }
}

Describe 'Remove-RtcMcpInstallation' {
    It 'remove o exe e o diretorio vazio; segunda chamada nao falha' {
        $dir = Join-Path (Join-Path $TestDrive 'rtc-mcp') 'bin'
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        Set-Content -LiteralPath (Join-Path $dir 'rtc-mcp.exe') -Value 'fake' -NoNewline

        Remove-RtcMcpInstallation -InstallDir $dir -NoPath

        Test-Path -LiteralPath (Join-Path $dir 'rtc-mcp.exe') | Should -BeFalse
        Test-Path -LiteralPath $dir | Should -BeFalse
        { Remove-RtcMcpInstallation -InstallDir $dir -NoPath } | Should -Not -Throw
    }

    It 'mantem o diretorio quando ha outros arquivos' {
        $dir = Join-Path $TestDrive 'customizado'
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        Set-Content -LiteralPath (Join-Path $dir 'rtc-mcp.exe') -Value 'fake' -NoNewline
        Set-Content -LiteralPath (Join-Path $dir 'outro.txt') -Value 'x' -NoNewline

        Remove-RtcMcpInstallation -InstallDir $dir -NoPath

        Test-Path -LiteralPath (Join-Path $dir 'rtc-mcp.exe') | Should -BeFalse
        Test-Path -LiteralPath (Join-Path $dir 'outro.txt') | Should -BeTrue
    }
}

# Configuração do PSScriptAnalyzer para scripts/install.ps1 (job
# windows-script de .github/workflows/release.yml).
#
# PSAvoidUsingWriteHost é excluída de propósito: o instalador é interativo
# (irm ... | iex) e Write-Host é a saída destinada ao usuário — não vai
# para o pipeline nem quebra protocolo algum. Todo o resto das regras
# (Warning e Error) continua valendo e falha o job.
@{
    ExcludeRules = @('PSAvoidUsingWriteHost')
}

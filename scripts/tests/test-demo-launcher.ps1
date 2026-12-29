$ErrorActionPreference = "Stop"
$files = @("start-lapsesense.ps1", "stop-lapsesense.ps1")
foreach ($file in $files) {
    $path = Join-Path $PSScriptRoot "..\..\$file"
    $tokens = $null
    $parseErrors = $null
    [System.Management.Automation.Language.Parser]::ParseFile((Resolve-Path $path), [ref]$tokens, [ref]$parseErrors) | Out-Null
    if ($parseErrors.Count -gt 0) {
        $details = $parseErrors | ForEach-Object { $_.Message }
        throw "$file has PowerShell parse errors: $($details -join '; ')"
    }
    Write-Host "$file parsed successfully."
}

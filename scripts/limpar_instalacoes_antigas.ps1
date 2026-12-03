# Remove TODAS as instalações antigas do Agente CRMF deste computador
# (MSIs 0.1.x, edições LAB, serviços, pastas, atalhos e registro).
# NÃO toca no ERP, no MariaDB (E:\crmf\db) nem no repositório.
#
# Uso: abra o PowerShell como administrador e rode
#   powershell -ExecutionPolicy Bypass -File D:\Dev\casa\crmf\scripts\limpar_instalacoes_antigas.ps1

$ErrorActionPreference = 'Continue'
$admin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
if (-not $admin) { Write-Host 'Rode este script como administrador.' -ForegroundColor Red; exit 1 }

$uninstallRoots = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall', 'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall'
$products = foreach ($r in $uninstallRoots) {
  Get-ChildItem $r -ErrorAction SilentlyContinue | ForEach-Object { Get-ItemProperty $_.PSPath } |
    Where-Object { $_.DisplayName -like '*CRMF*' -and $_.PSChildName -match '^\{[0-9A-Fa-f-]{36}\}$' }
}
$services = Get-Service -ErrorAction SilentlyContinue | Where-Object { $_.Name -like 'CRMF*' }
$folders = @()
foreach ($base in @($env:ProgramData, $env:ProgramFiles, ${env:ProgramFiles(x86)}, (Join-Path $env:ProgramData 'Microsoft\Windows\Start Menu\Programs'))) {
  if ($base -and (Test-Path $base)) { $folders += Get-ChildItem -LiteralPath $base -Directory -Filter 'CRMF*' -Force -ErrorAction SilentlyContinue }
}
$regKeys = 'HKLM:\SOFTWARE\CRMF', 'HKLM:\SOFTWARE\WOW6432Node\CRMF' | Where-Object { Test-Path $_ }

Write-Host "`nSerá removido:" -ForegroundColor Yellow
$products | ForEach-Object { Write-Host "  Programa: $($_.DisplayName) $($_.DisplayVersion)" }
$services | ForEach-Object { Write-Host "  Serviço:  $($_.Name) ($($_.Status))" }
$folders  | ForEach-Object { Write-Host "  Pasta:    $($_.FullName)" }
$regKeys  | ForEach-Object { Write-Host "  Registro: $_" }
$repoLeft = 'installer-lab-019-test-v1', 'installer-managed-init-v1' | Where-Object { Test-Path -LiteralPath (Join-Path (Join-Path (Split-Path -Parent $PSScriptRoot) '.tools') $_) }
$repoLeft | ForEach-Object { Write-Host "  Teste antigo: .tools\$_" }
if (-not ($products -or $services -or $folders -or $regKeys -or $repoLeft)) { Write-Host '  nada encontrado.'; exit 0 }
Write-Host "`nIsso apaga também a identidade dos agentes antigos (não dá para desfazer)."
if ((Read-Host 'Digite SIM para continuar') -ne 'SIM') { Write-Host 'Cancelado.'; exit 1 }

foreach ($p in $products) {
  Write-Host "Desinstalando $($p.DisplayName)..."
  $proc = Start-Process msiexec.exe -ArgumentList '/x', $p.PSChildName, '/qn', '/norestart' -Wait -PassThru
  if ($proc.ExitCode -notin 0, 1605, 3010) { Write-Host "  msiexec terminou com código $($proc.ExitCode); sigo com a remoção manual." -ForegroundColor Yellow }
}

foreach ($s in (Get-Service -ErrorAction SilentlyContinue | Where-Object { $_.Name -like 'CRMF*' })) {
  Write-Host "Removendo serviço $($s.Name)..."
  Stop-Service -Name $s.Name -Force -ErrorAction SilentlyContinue
  sc.exe delete $s.Name | Out-Null
}

$roots = $folders | ForEach-Object { $_.FullName }
Get-CimInstance Win32_Process | Where-Object { $_.ExecutablePath } | ForEach-Object {
  foreach ($r in $roots) { if ($_.ExecutablePath.StartsWith($r + '\', 'OrdinalIgnoreCase')) { Write-Host "Encerrando processo $($_.Name) ($($_.ProcessId))"; Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue } }
}

foreach ($f in $roots) {
  if (-not (Test-Path -LiteralPath $f)) { continue }
  Write-Host "Apagando $f..."
  Remove-Item -LiteralPath $f -Recurse -Force -ErrorAction SilentlyContinue
  if (Test-Path -LiteralPath $f) {
    icacls.exe $f /setowner '*S-1-5-32-544' /t /c /q | Out-Null
    icacls.exe $f /grant '*S-1-5-32-544:(OI)(CI)F' /t /c /q | Out-Null
    Remove-Item -LiteralPath $f -Recurse -Force -ErrorAction SilentlyContinue
  }
  if (Test-Path -LiteralPath $f) { Write-Host "  Não consegui apagar $f (arquivo em uso?). Reinicie o computador e rode de novo." -ForegroundColor Yellow }
}

# Restos de testes antigos do instalador no repositório, com permissões de administrador.
$repoTools = Join-Path (Split-Path -Parent $PSScriptRoot) '.tools'
foreach ($name in 'installer-lab-019-test-v1', 'installer-managed-init-v1') {
  $f = Join-Path $repoTools $name
  if (-not (Test-Path -LiteralPath $f)) { continue }
  Write-Host "Apagando $f..."
  icacls.exe $f /setowner '*S-1-5-32-544' /t /c /q | Out-Null
  icacls.exe $f /grant '*S-1-5-32-544:(OI)(CI)F' /t /c /q | Out-Null
  Remove-Item -LiteralPath $f -Recurse -Force -ErrorAction SilentlyContinue
}

foreach ($k in $regKeys) { Remove-Item -Path $k -Recurse -Force -ErrorAction SilentlyContinue }

Write-Host "`nLimpeza concluída." -ForegroundColor Green
Write-Host 'Se algum agente antigo chegou a ser pareado, revogue esse dispositivo no QG (Lojas > dispositivos).'

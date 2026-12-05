#Requires -Version 5.1
<# Compare only the authorized lab copy (branch 4) with the Dash test session. #>
param(
    [Parameter(Mandatory)][uri]$DashBase,
    [Parameter(Mandatory)][guid]$Loja,
    [Parameter(Mandatory)][ValidatePattern('^[A-Za-z][A-Za-z0-9_]{0,31}$')][string]$UsuarioERP,
    [Parameter(Mandatory)][string]$MariaDbExe,
    [ValidateRange(1,65535)][int]$PortaERP = 3306
)
$ErrorActionPreference = 'Stop'
if (-not $DashBase.IsAbsoluteUri -or $DashBase.Scheme -ne 'https' -or $DashBase.UserInfo -or
    $DashBase.AbsolutePath -ne '/' -or $DashBase.Query -or $DashBase.Fragment -or $Loja -eq [guid]::Empty) {
    throw 'Informe somente a origem HTTPS do Dash e o UUID da loja de teste.'
}
if ($UsuarioERP -in @('root', 'mysql', 'mariadb', 'admin')) { throw 'Use a conta de leitura do laboratorio.' }
$exe = Get-Item -LiteralPath $MariaDbExe
if ($exe.PSIsContainer -or $exe.Name -notin @('mariadb.exe','mysql.exe','mariadb','mysql')) { throw 'Informe o executavel do cliente MariaDB.' }

function PlainText([securestring]$secret) {
    $ptr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secret)
    try { [Runtime.InteropServices.Marshal]::PtrToStringBSTR($ptr) }
    finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ptr) }
}

function Read-Erp([securestring]$password) {
    # Local lab only. One bounded SELECT in a read-only transaction. No secret in argv,
    # parent environment, temporary file or diagnostic output.
    $info = New-Object Diagnostics.ProcessStartInfo
    $info.FileName = $exe.FullName
    $info.Arguments = "--no-defaults --protocol=tcp --host=127.0.0.1 --port=$PortaERP --user=$UsuarioERP --database=gerente --connect-timeout=5 --batch --skip-column-names"
    $info.UseShellExecute = $false
    $info.RedirectStandardInput = $true
    $info.RedirectStandardOutput = $true
    $info.RedirectStandardError = $true
    $info.EnvironmentVariables['MYSQL_PWD'] = PlainText $password
    $proc = New-Object Diagnostics.Process
    $proc.StartInfo = $info
    try {
        if (-not $proc.Start()) { throw 'Cliente MariaDB nao iniciou.' }
        $out = $proc.StandardOutput.ReadToEndAsync()
        $err = $proc.StandardError.ReadToEndAsync()
        $proc.StandardInput.WriteLine(@'
START TRANSACTION READ ONLY;
SET STATEMENT max_statement_time=30 FOR
SELECT DATE(data_hora), SUM(valor_tot), COUNT(DISTINCT numlanc), COUNT(*) - COUNT(valor_tot)
FROM movment
WHERE filial_id=4 AND oper IN (2,3) AND BINARY E_S='S' AND BINARY apagado='N' AND BINARY cancelado='N'
  AND ((data_hora >= '2026-09-01' AND data_hora < '2026-10-01')
    OR (data_hora >= '2026-11-01' AND data_hora < '2026-12-01'))
GROUP BY DATE(data_hora) ORDER BY DATE(data_hora);
ROLLBACK;
'@)
        $proc.StandardInput.Close()
        if (-not $proc.WaitForExit(40000)) { $proc.Kill(); throw 'Tempo limite da consulta MariaDB.' }
        if ($proc.ExitCode -ne 0 -or $err.GetAwaiter().GetResult()) { throw 'Consulta MariaDB falhou; verifique conta, porta e schema do laboratorio.' }
        return $out.GetAwaiter().GetResult()
    } finally {
        $info.EnvironmentVariables.Remove('MYSQL_PWD')
        $proc.Dispose()
    }
}

function Decimal-Exact($value) {
    if ($null -eq $value -or [string]$value -notmatch '^-?\d{1,24}(\.\d{1,4})?$') { throw 'Total fora do formato esperado.' }
    [decimal]::Parse([string]$value, [Globalization.CultureInfo]::InvariantCulture)
}

$erpPassword = Read-Host 'Senha da conta de leitura no MariaDB do laboratorio' -AsSecureString
try { $erpRows = Read-Erp $erpPassword } finally { $erpPassword.Dispose() }
$erp = @{}
foreach ($line in ($erpRows -split '\r?\n')) {
    if (-not $line) { continue }
    $date, $net, $coupons, $invalid = $line -split "`t"
    if ($date -notmatch '^2026-(09|11)-\d{2}$' -or $invalid -ne '0') { throw 'Linha elegivel com dado invalido no ERP.' }
    $erp[$date] = @{ Net = Decimal-Exact $net; Coupons = Decimal-Exact $coupons }
}

$sessionToken = Read-Host 'Valor do cookie __Host-crmf_tenant da sessao de teste' -AsSecureString
$failed = $false
try {
    $token = PlainText $sessionToken
    if ($token -notmatch '^[A-Za-z0-9_-]{43}$') { throw 'Cookie de sessao inesperado.' }
    $session = New-Object Microsoft.PowerShell.Commands.WebRequestSession
    $session.Cookies.Add($DashBase, [Net.Cookie]::new('__Host-crmf_tenant', $token, '/'))
    $token = $null
    foreach ($month in @('09', '11')) {
        $from = "2026-$month-01"
        $to = "2026-$month-30"
        $uri = [uri]::new($DashBase, "/v1/dash/report?from=$from&to=$to&store=$Loja")
        try { $report = Invoke-RestMethod -Uri $uri -Method Get -WebSession $session -MaximumRedirection 0 -TimeoutSec 20 }
        catch { throw 'GET do Dash falhou. Verifique origem, sessao de teste e permissao da loja.' }
        if ($report.metric_basis -ne 'store' -or $report.from -ne $from -or $report.to -ne $to -or
            @($report.stores).Count -ne 1 -or $report.stores[0].id -ne "$Loja") { throw 'Resposta do Dash nao corresponde a loja e periodo pedidos.' }
        $daily = @{}
        foreach ($day in $report.stores[0].days) {
            if ($day.date -lt $from -or $day.date -gt $to -or $daily.ContainsKey($day.date)) { throw 'Serie diaria inesperada.' }
            $daily[$day.date] = $day
        }
        $complete = 0
        for ($i = 1; $i -le 30; $i++) {
            $date = '2026-{0}-{1:00}' -f $month, $i
            $day = $daily[$date]
            $source = $erp[$date]
            $deltaNet = $null; $deltaCoupons = $null
            $centralNet = $null; $centralCoupons = $null
            if ($null -ne $day.net) { $centralNet = Decimal-Exact $day.net }
            if ($null -ne $day.coupons) { $centralCoupons = Decimal-Exact $day.coupons }
            if ($null -ne $centralNet) { $deltaNet = $centralNet - [decimal]($source.Net) }
            if ($null -ne $centralCoupons) { $deltaCoupons = $centralCoupons - [decimal]($source.Coupons) }
            $status = $day.coverage
            if (-not $status) { $status = 'fora-do-recorte' }
            if ($status -eq 'complete') {
                $complete++
                # Cold coverage can exist without an aggregate on an empty day.
                $matches = ($null -eq $source -and $null -eq $centralNet -and $null -eq $centralCoupons) -or
                    ($null -ne $centralNet -and $null -ne $centralCoupons -and $deltaNet -eq 0 -and $deltaCoupons -eq 0)
                if (-not $matches) { $failed = $true }
            }
            [pscustomobject]@{ Dia=$date; Cobertura=$status; CentralLiquido=$centralNet; ErpLiquido=$source.Net;
                DiferencaLiquido=$deltaNet; CentralCupons=$centralCoupons; ErpCupons=$source.Coupons; DiferencaCupons=$deltaCoupons }
        }
        if (-not $complete) { Write-Warning "2026-$month sem dia complete; comparacao inconclusiva."; $failed = $true }
    }
} finally {
    $token = $null; $session = $null; $sessionToken.Dispose()
}
if ($failed) { throw 'Conferencia falhou: divergencia em dia completo ou mes sem cobertura completa.' }

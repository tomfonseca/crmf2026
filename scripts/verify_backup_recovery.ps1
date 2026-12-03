# Human-only decryption proof of a SYNTHETIC probe. No production restore.
# Private identity and masked passphrase are handled only by the official age CLI.
[CmdletBinding()]
param()
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$root = Split-Path -Parent $PSScriptRoot
$age = Join-Path $root '.tools\bin\age.exe'
$receiptPath = Join-Path $root '.tools\pilot\backup-recovery-probe.json'
$verificationPath = Join-Path $root '.tools\pilot\backup-recovery-verified.json'
$privateDirectory = Join-Path $env:USERPROFILE '.crmf-backup-recovery'
$identity = Join-Path $privateDirectory 'backup_ed25519'
if (-not (Test-Path -LiteralPath $age -PathType Leaf) -or -not (Test-Path -LiteralPath $identity -PathType Leaf)) {
    throw 'Missing prepared tool or ORIGINAL recovery identity. Do not regenerate the key.'
}
$receipt = [IO.File]::ReadAllText($receiptPath) | ConvertFrom-Json
$id = [guid]::Empty
if ($receipt.version -ne 1 -or $receipt.kind -cne 'recovery-probe' -or -not [guid]::TryParse($receipt.id, [ref]$id) -or $id -eq [guid]::Empty -or $receipt.id -cne $id.ToString()) {
    throw 'This helper accepts only the prepared synthetic recovery probe.'
}
$artifact = Join-Path $root ('.tools\pilot\recovery-probe\' + $id.ToString() + '.age')
if ((Get-FileHash -LiteralPath $artifact -Algorithm SHA256).Hash.ToLowerInvariant() -cne $receipt.sha256 -or (Get-Item -LiteralPath $artifact).Length -ne $receipt.bytes) {
    throw 'Encrypted probe integrity mismatch. Nothing decrypted.'
}
Write-Host 'CRMF - testar a chave de recuperacao com arquivo SINTETICO'
Write-Host 'Digite a frase escolhida somente no prompt local do age. Nao envie a frase nem a chave ao agente.'
Write-Host 'Isto nao restaura producao e nao modifica sua chave SSH, conta ou passkey.'

# Plaintext is synthetic and transient, inside the already-private recovery folder.
$temporary = Join-Path $privateDirectory ('probe-' + [guid]::NewGuid().ToString())
$null = [IO.Directory]::CreateDirectory($temporary)
$plain = Join-Path $temporary 'probe.txt'
try {
    & $age --decrypt --identity $identity --output $plain $artifact
    if ($LASTEXITCODE -ne 0) { throw 'Decryption failed. Original identity/artifact preserved. No verification recorded.' }
    $expectedBytes = [Text.Encoding]::UTF8.GetBytes("CRMF recovery probe v1`nSynthetic only; no production data or secrets.`n")
    $sha = [Security.Cryptography.SHA256]::Create()
    try { $expected = ([BitConverter]::ToString($sha.ComputeHash($expectedBytes))).Replace('-', '').ToLowerInvariant() } finally { $sha.Dispose() }
    if ((Get-FileHash -LiteralPath $plain -Algorithm SHA256).Hash.ToLowerInvariant() -cne $expected) { throw 'Synthetic plaintext mismatch. No verification recorded.' }
    $proof = [ordered]@{
        version = 1
        id = $id.ToString()
        ciphertext_sha256 = $receipt.sha256
        recipient = $receipt.recipient
        verified_at = [DateTime]::UtcNow.ToString('o')
        result = 'synthetic_probe_decrypted_and_matched'
    }
    [IO.File]::WriteAllText($verificationPath, ($proof | ConvertTo-Json), [Text.UTF8Encoding]::new($false))
    Write-Host 'Chave real de recuperacao conferida. Somente o resultado publico do teste foi registrado.'
    Write-Host 'Avise ao agente: teste de recuperacao concluido.'
} finally {
    # Only files freshly created by this invocation, never the private identity.
    if (Test-Path -LiteralPath $plain) { Remove-Item -LiteralPath $plain -Force }
    if (Test-Path -LiteralPath $temporary) { Remove-Item -LiteralPath $temporary }
}

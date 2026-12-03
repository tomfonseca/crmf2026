# Interactive operator-only preparation. Never run with redirected input/output.
# Creates a NEW encrypted recovery identity, not an SSH login credential.
# No passphrase parameter, environment variable, transcript or remote operation.
[CmdletBinding()]
param()

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

function Read-HeaderString {
    param([byte[]] $Data, [int] $Offset)
    if ($Offset -lt 0 -or $Offset + 4 -gt $Data.Length) { throw 'Invalid recovery key header.' }
    $length = ([int]$Data[$Offset] -shl 24) -bor ([int]$Data[$Offset + 1] -shl 16) -bor ([int]$Data[$Offset + 2] -shl 8) -bor [int]$Data[$Offset + 3]
    $start = $Offset + 4
    if ($length -lt 1 -or $length -gt 256 -or $start + $length -gt $Data.Length) { throw 'Invalid recovery key header.' }
    return [pscustomobject]@{ Value = [Text.Encoding]::ASCII.GetString($Data, $start, $length); Next = $start + $length }
}

$directory = Join-Path $env:USERPROFILE '.crmf-backup-recovery'
$identity = Join-Path $directory 'backup_ed25519'
$repository = Split-Path -Parent $PSScriptRoot
$recipient = Join-Path $repository '.tools\pilot\backup-recipient.pub'
$keygen = Join-Path ${env:ProgramFiles} 'Git\usr\bin\ssh-keygen.exe'
if (-not (Test-Path -LiteralPath $keygen -PathType Leaf)) {
    $keygen = (Get-Command ssh-keygen.exe -ErrorAction Stop).Source
}
if (Test-Path -LiteralPath $directory) {
    throw 'Recovery directory already exists. Nothing changed. Inspect/recover existing material; do not regenerate it.'
}
if (Test-Path -LiteralPath $recipient) {
    throw 'A backup recipient is already configured. Nothing changed; explicit rotation is a separate procedure.'
}

Write-Host 'CRMF - preparar chave dedicada de recuperacao dos backups'
Write-Host 'Os backups continuarao na VPS. Somente esta chave privada ficara neste PC.'
Write-Host 'Ela NAO altera sua chave SSH da VPS, administrador, senha ou passkey.'
Write-Host 'Escolha uma frase secreta forte e NAO vazia. Digite somente no prompt local.'
Write-Host 'Guarde a frase em local seguro: perde-la pode tornar os backups irrecuperaveis.'
$confirmation = Read-Host 'Criar a nova identidade protegida neste PC? Digite CRIAR'
if ($confirmation -cne 'CRIAR') { throw 'Canceled without creating recovery material.' }

# Protect the NEW empty directory before generating any sensitive material.
$null = [IO.Directory]::CreateDirectory($directory)
$sid = [Security.Principal.WindowsIdentity]::GetCurrent().User
$acl = [Security.AccessControl.DirectorySecurity]::new()
$acl.SetOwner($sid)
$acl.SetAccessRuleProtection($true, $false)
$rule = [Security.AccessControl.FileSystemAccessRule]::new(
    $sid,
    [Security.AccessControl.FileSystemRights]::FullControl,
    [Security.AccessControl.InheritanceFlags]'ContainerInherit,ObjectInherit',
    [Security.AccessControl.PropagationFlags]::None,
    [Security.AccessControl.AccessControlType]::Allow
)
$null = $acl.AddAccessRule($rule)
Set-Acl -LiteralPath $directory -AclObject $acl

# ssh-keygen owns masked terminal entry and confirmation. Deliberately NO -N/-P
# arguments: a passphrase must never appear in argv, environment or script logs.
& $keygen -q -t ed25519 -a 100 -f $identity -C crmf-backup-recovery
if ($LASTEXITCODE -ne 0) { throw 'Key generation did not complete. Any files are preserved; inspect before proceeding.' }

# Inspect only public OpenSSH envelope metadata to reject an unencrypted key.
# This does not decrypt or print private material.
$raw = $null
try {
    $file = Get-Item -LiteralPath $identity
    if ($file.Length -gt 262144) { throw 'Unexpected recovery identity size.' }
    $lines = [IO.File]::ReadAllLines($identity)
    $encoded = ($lines | Where-Object { -not $_.StartsWith('-----') }) -join ''
    $raw = [Convert]::FromBase64String($encoded)
    if ($raw.Length -lt 32 -or [Text.Encoding]::ASCII.GetString($raw, 0, 15) -cne "openssh-key-v1`0") { throw 'Unsupported recovery key format.' }
    $cipher = Read-HeaderString -Data $raw -Offset 15
    $kdf = Read-HeaderString -Data $raw -Offset $cipher.Next
    if ($cipher.Value -ceq 'none' -or $kdf.Value -cne 'bcrypt') {
        throw 'The identity is NOT passphrase-protected. It was NOT activated. Files are preserved for operator inspection.'
    }
} finally {
    if ($null -ne $raw) { [Array]::Clear($raw, 0, $raw.Length) }
    $encoded = $null
    $lines = $null
}

$public = [IO.File]::ReadAllText($identity + '.pub').Trim()
if ($public -notmatch '^ssh-ed25519 [A-Za-z0-9+/]+={0,2}( .*)?$') { throw 'Invalid public recipient. Nothing activated.' }
$null = [IO.Directory]::CreateDirectory((Split-Path -Parent $recipient))
[IO.File]::WriteAllText($recipient, $public + "`n", [Text.UTF8Encoding]::new($false))
Write-Host ''
Write-Host 'Identidade privada protegida mantida somente no PC. Nao envie esse arquivo.'
Write-Host 'Somente o destinatario PUBLICO foi preparado para o agente configurar a criptografia.'
Write-Host 'Nenhuma chave foi enviada a VPS e nenhum backup foi gerado ou restaurado ainda.'
Write-Host 'Avise ao agente: chave de backup criada.'

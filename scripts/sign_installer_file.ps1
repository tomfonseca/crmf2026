param([Parameter(Mandatory=$true)][string]$Path)
$ErrorActionPreference='Stop'
Set-StrictMode -Version Latest
# Release-build seam, NEVER an installer/customer command. Exact public DER pin
# comes only from reviewed source. No certificate selector/password/private key
# is accepted through argv, environment, receipt, adjacent profile or output.
try {
 $root=[IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
 $source=[IO.File]::ReadAllText((Join-Path $root 'internal\setuppublisher\admit.go'))
 $matches=[regex]::Matches($source,'(?m)^const publisherCertificateSHA256 = "([0-9a-f]{64})"$')
 if($matches.Count -ne 1 -or $matches[0].Groups[1].Value -eq ('0'*64)){throw 'pin unavailable'}
 $pin=$matches[0].Groups[1].Value
 $selected=@();$sha=[Security.Cryptography.SHA256]::Create()
 try { foreach($cert in @(Get-ChildItem 'Cert:\CurrentUser\My')) {
  $digest=[BitConverter]::ToString($sha.ComputeHash($cert.RawData)).Replace('-','').ToLowerInvariant()
  if($digest -ceq $pin){$selected+=,$cert}
 }} finally {$sha.Dispose()}
 if($selected.Count -ne 1 -or -not $selected[0].HasPrivateKey){throw 'unique authorized local signing provider unavailable'}
 $file=[IO.Path]::GetFullPath($Path)
 if(-not [IO.File]::Exists($file) -or @('.exe','.msi') -cnotcontains [IO.Path]::GetExtension($file)){throw 'closed signing target required'}
 # The authorized Windows provider owns any hardware/PIN consent UI. This script
 # does not generate/import/export certificates, grant key access or retry.
 # Windows PowerShell5.1 requires http:// for TimestampServer (Microsoft cmdlet
 # contract). This sends ONLY the public signature digest, never key/credential.
 # TSA countersignature must verify; no HTTP central/device traffic is allowed.
 $signature=Set-AuthenticodeSignature -LiteralPath $file -Certificate $selected[0] -HashAlgorithm SHA256 -IncludeChain NotRoot -TimestampServer 'http://timestamp.digicert.com'
 if($signature.Status -ne [System.Management.Automation.SignatureStatus]::Valid -or $null -eq $signature.TimeStamperCertificate){throw 'signature/timestamp not confirmed'}
 # This API result is NOT final publisher proof. Build MUST subsequently invoke
 # cmd/setup-qualify, which uses the WinTrust verified-primary-provider state.
 [Console]::Out.WriteLine('source-pinned-sign-attempt/v1; independent_qualification_required=true')
 exit 0
} catch {
 [Console]::Error.WriteLine('Assinatura nao confirmada; preserve os arquivos. Nenhuma alternativa de certificado, senha ou confianca foi usada.')
 exit 1
}

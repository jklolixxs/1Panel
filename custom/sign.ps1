# Offline release signing on Windows. The private key is protected by the current user's DPAPI.
param([switch]$Initialize, [string]$Manifest)
$ErrorActionPreference = 'Stop'
$homeDir = Join-Path $env:LOCALAPPDATA 'jklolixxs-1Panel'
$protectedPath = Join-Path $homeDir 'release-key.dpapi'
$publicPath = Join-Path $PSScriptRoot 'release.pub'
$rsa = [System.Security.Cryptography.RSA]::Create()
try {
    if ($Initialize) {
        if ((Test-Path -LiteralPath $protectedPath) -or (Test-Path -LiteralPath $publicPath)) { throw 'Release key already exists' }
        New-Item -Path $homeDir -ItemType Directory -Force | Out-Null
        $rsa.KeySize = 3072
        $private = $rsa.ExportPkcs8PrivateKey()
        $wrapped = [Security.Cryptography.ProtectedData]::Protect($private,$null,'CurrentUser')
        [IO.File]::WriteAllBytes($protectedPath,$wrapped)
        [IO.File]::WriteAllText($publicPath, $rsa.ExportSubjectPublicKeyInfoPem().Replace("`r","")+"`n", [Text.UTF8Encoding]::new($false))
        return
    }
    if (!$Manifest) { throw 'Supply -Manifest path to SHA256SUMS' }
    $file = (Resolve-Path -LiteralPath $Manifest).Path
    if ((Split-Path -Leaf $file) -ne 'SHA256SUMS') {throw 'Expected SHA256SUMS'}
    $private = [Security.Cryptography.ProtectedData]::Unprotect([IO.File]::ReadAllBytes($protectedPath),$null,'CurrentUser')
    $consumed = 0
    $rsa.ImportPkcs8PrivateKey($private,[ref]$consumed)
    if ($rsa.ExportSubjectPublicKeyInfoPem().Trim() -ne [IO.File]::ReadAllText($publicPath).Trim()) { throw 'Unexpected release key' }
    $signature = $rsa.SignData([IO.File]::ReadAllBytes($file),[Security.Cryptography.HashAlgorithmName]::SHA256,[Security.Cryptography.RSASignaturePadding]::Pkcs1)
    [IO.File]::WriteAllBytes("$file.sig",$signature)
} finally {
    if ($private) { [Array]::Clear($private,0,$private.Length) }
    $rsa.Dispose()
}

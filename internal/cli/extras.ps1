# Szmelc Core shell extras (Windows PowerShell 5.1 and PowerShell 7). Existing names are kept.
if (($env:Path -split ';') -notcontains '@BIN@') { $env:Path = '@BIN@' + ';' + $env:Path }
function __szmelc_free([string]$Name) { -not (Get-Command $Name -ErrorAction SilentlyContinue) }
if (__szmelc_free ll) { function global:ll { Get-ChildItem @args } }
if (__szmelc_free la) { function global:la { Get-ChildItem -Force @args } }
if (__szmelc_free '..') { function global:.. { Set-Location .. } }
if (__szmelc_free '...') { function global:... { Set-Location ..\.. } }
if (__szmelc_free path) { function global:path { $env:Path -split ';' | Where-Object { $_ } } }
# mkcd DIR: make a directory and enter it
if (__szmelc_free mkcd) {
  function global:mkcd([Parameter(Mandatory)][string]$Path) {
    New-Item -ItemType Directory -Force -Path $Path | Out-Null
    Set-Location -LiteralPath $Path
  }
}
# bak FILE: copy it to FILE.bak-DATE
if (__szmelc_free bak) {
  function global:bak([Parameter(Mandatory)][string]$Path) {
    $p = $Path.TrimEnd('\', '/')
    Copy-Item -Recurse -LiteralPath $p -Destination ($p + '.bak-' + (Get-Date -Format 'yyyyMMdd-HHmmss'))
  }
}
# unpack FILE: extract any common archive
if (__szmelc_free unpack) {
  function global:unpack([Parameter(Mandatory)][string]$Path) {
    switch -Regex ($Path) {
      '\.(zip|jar)$' { Expand-Archive -LiteralPath $Path -DestinationPath .; break }
      '\.(tar|tgz|tbz2|txz)$|\.tar\.' { tar -xf $Path; break }
      '\.7z$' { 7z x $Path; break }
      default { Write-Error "unpack: unknown archive: $Path" }
    }
  }
}
Remove-Item Function:__szmelc_free

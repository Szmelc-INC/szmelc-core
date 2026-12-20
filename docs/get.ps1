# Szmelc Core for Windows, without installing anything:
#   irm https://szmelc-inc.github.io/szmelc-core/get.ps1 | iex
# Downloads one program to %TEMP%, checks it and adds the alias "szmelc" to this session.
& {
  $ErrorActionPreference = 'Stop'
  $url = 'https://github.com/Szmelc-INC/szmelc-core/releases/latest/download'
  $arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
  $file = "szmelc_windows_$arch.exe"
  $dir = Join-Path $env:TEMP 'szmelc'
  New-Item -ItemType Directory -Force $dir | Out-Null
  $exe = Join-Path $dir 'szmelc.exe'
  Invoke-WebRequest -UseBasicParsing "$url/$file" -OutFile "$exe.new"
  Invoke-WebRequest -UseBasicParsing "$url/SHA256SUMS" -OutFile (Join-Path $dir 'SHA256SUMS')
  $line = Get-Content (Join-Path $dir 'SHA256SUMS') | Where-Object { $_ -match "\s\*?$([regex]::Escape($file))$" }
  if (-not $line -or ($line -split '\s+')[0] -ne (Get-FileHash "$exe.new" -Algorithm SHA256).Hash) {
    Remove-Item "$exe.new"
    throw 'szmelc: wrong checksum, the download was deleted'
  }
  Move-Item -Force "$exe.new" $exe
  $env:SZMELC_SESSION = '1'
  Set-Alias szmelc $exe -Scope Global
  Write-Host "$(& $exe --version) is ready in this session. Try: szmelc   Keep it: szmelc install --user"
}

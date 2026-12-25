# Szmelc Core for Windows, without installing anything:
#   irm https://szmelc-inc.github.io/szmelc-core/get.ps1 | iex
# Downloads one program to %TEMP%, checks it and adds the command "szmelc" to this session.
& {
  # Settings from the user's profile must not change what this does: -WhatIf
  # or -Confirm defaults would skip or stop every step. They are reset only
  # in this block, the session keeps its own.
  $PSDefaultParameterValues = @{}
  $WhatIfPreference = $false
  $ConfirmPreference = 'None'
  $ErrorActionPreference = 'Stop'
  $ProgressPreference = 'SilentlyContinue' # the progress bar slows downloads a lot in PowerShell 5.1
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
  # A running .exe (szmelc open in another window) can be renamed, not replaced.
  Get-ChildItem $dir -Filter 'szmelc.exe.*.old' | Remove-Item -Force -ErrorAction SilentlyContinue
  if (Test-Path $exe) { Move-Item -Force $exe "$exe.$PID.old" }
  Move-Item -Force "$exe.new" $exe
  # "szmelc" is a function, not an alias: the temporary copy gets SZMELC_SESSION
  # only while it runs, and after "szmelc install --user" this session switches
  # to the installed copy and finds the apps it builds, without a new window.
  Remove-Item Alias:szmelc -Force -ErrorAction SilentlyContinue # from an older version of this script
  $run = {
    $bin = Join-Path $env:LOCALAPPDATA 'szmelc-core\bin'
    $installed = Join-Path $bin 'szmelc.exe'
    if (Test-Path $installed) {
      & $installed @args
    } else {
      $env:SZMELC_SESSION = '1'
      try { & $exe @args } finally { Remove-Item Env:SZMELC_SESSION -ErrorAction SilentlyContinue }
    }
    # Commands of apps Core installed live there too, also while szmelc itself is temporary.
    if ((Test-Path $bin) -and (($env:Path -split ';') -notcontains $bin)) { $env:Path = "$env:Path;$bin" }
  }.GetNewClosure()
  Set-Item Function:global:szmelc $run
  Write-Host "$(& $exe --version) is ready in this session. Try: szmelc   Keep it: szmelc install --user"
}

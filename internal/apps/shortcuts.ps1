# Creates Windows shortcuts (.lnk) for szmelc launcher. The list comes as JSON
# in the file named by $env:SZMELC_SHORTCUTS: {"links": [{path, target, args,
# dir, icon, desc}]}. Values are only ever data here, never code, so no name or
# path can break the quoting.
$ErrorActionPreference = 'Stop'
$data = Get-Content -Raw -Encoding UTF8 -LiteralPath $env:SZMELC_SHORTCUTS | ConvertFrom-Json
$shell = New-Object -ComObject WScript.Shell
foreach ($l in $data.links) {
  $dir = Split-Path -Parent $l.path
  if (-not (Test-Path -LiteralPath $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }
  $s = $shell.CreateShortcut($l.path)
  $s.TargetPath = $l.target
  $s.Arguments = $l.args
  $s.WorkingDirectory = $l.dir
  $s.IconLocation = $l.icon
  $s.Description = $l.desc
  $s.Save()
}

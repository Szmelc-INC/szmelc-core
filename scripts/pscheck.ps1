# pscheck: parse PowerShell files without running them; any syntax error fails.
$bad = $false
foreach ($f in $args) {
  $errs = $null
  [void][Management.Automation.Language.Parser]::ParseFile((Resolve-Path $f).Path, [ref]$null, [ref]$errs)
  foreach ($e in $errs) { Write-Host "${f}:$($e.Extent.StartLineNumber): $($e.Message)"; $bad = $true }
}
if ($bad) { exit 1 }

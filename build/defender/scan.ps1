# Asks Microsoft Defender about every file in a folder, the two ways it reaches a person: the scan
# on demand, and the file landing on the disk as a browser's download.
#
#   scan.ps1 -Folder FILES -Report report.md
param([string]$Folder, [string]$Report)
$ErrorActionPreference = 'Stop'

# The runner turns Defender off for speed. A person's PC has all of this on.
foreach ($path in @((Get-MpPreference).ExclusionPath)) { if ($path) { Remove-MpPreference -ExclusionPath $path } }
Set-MpPreference -DisableRealtimeMonitoring $false -DisableIOAVProtection $false -DisableBlockAtFirstSeen $false `
  -MAPSReporting Advanced -SubmitSamplesConsent SendAllSamples -PUAProtection Enabled -ErrorAction Continue
$mp = (Get-ChildItem "$env:ProgramData\Microsoft\Windows Defender\Platform\*\MpCmdRun.exe" -ErrorAction SilentlyContinue |
  Sort-Object FullName | Select-Object -Last 1).FullName
if (-not $mp) { $mp = "$env:ProgramFiles\Windows Defender\MpCmdRun.exe" }
& $mp -SignatureUpdate | Out-Host
# Most machine-learning verdicts come from the cloud, so a scan without it proves little.
Get-ItemProperty 'HKLM:\SOFTWARE\Policies\Microsoft\Windows Defender\*', 'HKLM:\SOFTWARE\Policies\Microsoft\Windows Defender' -ErrorAction SilentlyContinue | Out-Host
Get-MpPreference | Format-List MAPSReporting, SubmitSamplesConsent, CloudBlockLevel, CloudExtendedTimeout, DisableBlockAtFirstSeen | Out-Host
$cloud = 'no'
foreach ($try in 1..6) {
  $text = & $mp -ValidateMapsConnection | Out-String
  $text | Out-Host
  if ($LASTEXITCODE -eq 0) { $cloud = 'yes'; break }
  Start-Sleep -Seconds 20
}
$status = Get-MpComputerStatus
$status | Format-List AMRunningMode, AMProductVersion, AntivirusSignatureVersion, AntivirusEnabled, RealTimeProtectionEnabled, IoavProtectionEnabled | Out-Host

# EICAR is the test file every antivirus detects. Split, or this script would be the detected one.
$eicar = 'X5O!P%@AP[4\PZX54(P^)7CC)7}$' + 'EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*'
$landed = New-Item -ItemType Directory -Force "$env:USERPROFILE\Downloads\landed"

function Get-Names([datetime]$since, [string]$like) {
  $found = Get-MpThreatDetection -ErrorAction SilentlyContinue | Where-Object {
    $_.InitialDetectionTime -ge $since -and ($_.Resources -join ' ') -like "*$like*" }
  ($found | ForEach-Object { (Get-MpThreat -ThreatID $_.ThreatID -ErrorAction SilentlyContinue).ThreatName } | Select-Object -Unique) -join ', '
}

function Test-File([string]$name, [scriptblock]$write) {
  $since = (Get-Date).AddSeconds(-2)
  $target = Join-Path $landed $name
  $download = 'kept'
  try {
    & $write $target
    Set-Content -Path $target -Stream Zone.Identifier -Value "[ZoneTransfer]`r`nZoneId=3"
    [IO.File]::OpenRead($target).Close()
    Start-Sleep -Seconds 20
    [IO.File]::OpenRead($target).Close()
  } catch { $download = 'REMOVED'; "${name}: $_" | Out-Host }
  $names = Get-Names $since $name

  $scan = 'gone'
  if (Test-Path $target) {
    $text = & $mp -Scan -ScanType 3 -File $target -DisableRemediation | Out-String
    $scan = if ($LASTEXITCODE -eq 0) { 'clean' } elseif ($text -match 'Threat\s+:\s*(\S+)') { $Matches[1] } else { "exit $LASTEXITCODE" }
  }
  Get-Item $target -ErrorAction SilentlyContinue | Select-Object Name, Length | Out-Host
  "| $name | $download | $names | $scan |"
}

$lines = @("Defender $($status.AMProductVersion), signatures $($status.AntivirusSignatureVersion), real time $($status.RealTimeProtectionEnabled), cloud $cloud", '',
  '| File | As a download | Named | On demand |', '| --- | --- | --- | --- |')
$lines += Test-File 'eicar.com' { param($to) [IO.File]::WriteAllText($to, $eicar) }
# Microsoft's own test of the cloud: only its answer blocks this file.
$lines += Test-File 'cloud-test.exe' { param($to) Invoke-WebRequest 'https://aka.ms/ioavtest1' -OutFile $to }
foreach ($file in Get-ChildItem $Folder -File | Sort-Object Name) {
  $lines += Test-File $file.Name { param($to) Copy-Item $file.FullName $to }
}
$lines | Out-Host
$lines | Set-Content -Encoding utf8 $Report

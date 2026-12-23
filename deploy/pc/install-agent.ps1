# Install or update sunshine-agent on this Windows PC. Run from an elevated (administrator) PowerShell.
#   .\install-agent.ps1 -Exe <path to sunshine-agent.exe> -Token <agent token> -RelayIP <Raspberry Pi LAN address>
# Safe to run again: on an update, -Token and -RelayIP default to the ones already set.
param(
    [Parameter(Mandatory = $true)][string]$Exe,
    [string]$Token,
    [string]$RelayIP,
    [int]$Port = 8766
)
$ErrorActionPreference = 'Stop'

$principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw '관리자 권한 PowerShell 에서 실행해 주세요.'
}

$binDir  = Join-Path $env:ProgramFiles 'Sunshine'
$dataDir = Join-Path $env:ProgramData 'Sunshine'
$cfgPath = Join-Path $dataDir 'agent.json'
$logPath = Join-Path $dataDir 'agent.log'
$task    = 'Sunshine Agent'

New-Item -ItemType Directory -Force $binDir, $dataDir | Out-Null

if (Test-Path $cfgPath) {
    $old = Get-Content $cfgPath -Raw | ConvertFrom-Json
    if (-not $Token) { $Token = $old.token }
    if (-not $RelayIP) { $RelayIP = $old.allow | Where-Object { $_ -ne '127.0.0.1' } | Select-Object -First 1 }
}
if (-not $Token -or $Token.Length -lt 32) { throw '-Token 이 필요해요 (32자 이상).' }
if (-not $RelayIP) { throw '-RelayIP 가 필요해요 (라즈베리파이의 집 안 주소).' }

# Config readable only by SYSTEM and Administrators (it holds the token).
$cfg = [ordered]@{ listen = ":$Port"; token = $Token; allow = @($RelayIP, '127.0.0.1') }
icacls $dataDir /inheritance:r /grant:r 'SYSTEM:(OI)(CI)F' 'Administrators:(OI)(CI)F' | Out-Null
if ($LASTEXITCODE -ne 0) { throw "$dataDir 권한을 바꾸지 못했어요." }
[IO.File]::WriteAllText($cfgPath, ($cfg | ConvertTo-Json), (New-Object Text.UTF8Encoding($false)))

# Stop the running copy before replacing the exe.
if (Get-ScheduledTask -TaskName $task -ErrorAction SilentlyContinue) {
    Stop-ScheduledTask -TaskName $task -ErrorAction SilentlyContinue
    Get-Process sunshine-agent -ErrorAction SilentlyContinue | Stop-Process -Force
    Start-Sleep -Milliseconds 500
}
Copy-Item $Exe (Join-Path $binDir 'sunshine-agent.exe') -Force

# Start at boot as SYSTEM, before anyone logs in; restart if it dies.
$exePath = Join-Path $binDir 'sunshine-agent.exe'
$action  = New-ScheduledTaskAction -Execute $exePath -Argument "-config `"$cfgPath`" -log `"$logPath`""
$trigger = New-ScheduledTaskTrigger -AtStartup
$settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries `
    -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1) `
    -StartWhenAvailable -MultipleInstances IgnoreNew
$userP = New-ScheduledTaskPrincipal -UserId 'SYSTEM' -LogonType ServiceAccount -RunLevel Highest
Register-ScheduledTask -TaskName $task -Action $action -Trigger $trigger -Settings $settings -Principal $userP -Force | Out-Null

# Firewall: only the relay may connect.
Get-NetFirewallRule -DisplayName 'Sunshine Agent' -ErrorAction SilentlyContinue | Remove-NetFirewallRule
New-NetFirewallRule -DisplayName 'Sunshine Agent' -Direction Inbound -Action Allow -Protocol TCP `
    -LocalPort $Port -RemoteAddress $RelayIP -Program $exePath -Profile Any | Out-Null

Start-ScheduledTask -TaskName $task
Start-Sleep -Seconds 1
$p = Get-Process sunshine-agent -ErrorAction SilentlyContinue
if ($p) { Write-Host "Sunshine 에이전트 설치 완료 (PID $($p.Id), 포트 $Port, 허용 $RelayIP)" }
else { Write-Host "실행이 안 됐어요. $logPath 를 확인해 주세요." }

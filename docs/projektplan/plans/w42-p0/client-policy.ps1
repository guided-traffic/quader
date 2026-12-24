# The client policies of section A.1 of w42-plan.md, as W-42 P0 set them
$wu='HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate'; $au="$wu\AU"; $do='HKLM:\SOFTWARE\Policies\Microsoft\Windows\DeliveryOptimization'
Stop-Service wuauserv,UsoSvc -Force -ErrorAction SilentlyContinue
foreach($k in $wu,$au,$do){ if(!(Test-Path $k)){ New-Item $k -Force | Out-Null } }
Set-ItemProperty $wu WUServer 'http://updates.w42.test:8530'
Set-ItemProperty $wu WUStatusServer 'http://updates.w42.test:8530'
New-ItemProperty $wu DoNotConnectToWindowsUpdateInternetLocations -Value 1 -PropertyType DWord -Force | Out-Null
New-ItemProperty $au UseWUServer -Value 1 -PropertyType DWord -Force | Out-Null
New-ItemProperty $do DODownloadMode -Value 99 -PropertyType DWord -Force | Out-Null
Start-Service wuauserv
"policy set at $(Get-Date -Format o)"
reg query 'HKLM\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate' /s
reg query 'HKLM\SOFTWARE\Policies\Microsoft\Windows\DeliveryOptimization' /s
$v=Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'; "build $($v.CurrentBuild).$($v.UBR)"
w32tm /query /status 2>&1 | select -first 4

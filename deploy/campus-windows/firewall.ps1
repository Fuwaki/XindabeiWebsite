$ErrorActionPreference='Stop'
$program=Join-Path $PSScriptRoot 'caddy.exe'
if((Get-FileHash -Algorithm SHA256 -LiteralPath $program).Hash -ne 'REPLACE_WITH_VERIFIED_CADDY_SHA256'){throw 'Unexpected Caddy binary'}
if((Get-NetConnectionProfile -InterfaceAlias WLAN).Name -ne 'CampusExample'){throw 'Campus WLAN required'}
$address=(Get-NetIPAddress -InterfaceAlias WLAN -AddressFamily IPv4 -AddressState Preferred).IPAddress
if($address -ne '10.20.1.8'){throw 'Review address'}
New-NetFirewallRule -Name 'Xinda12CampusTLS' -DisplayName 'Xinda 12 campus HTTPS' -Program $program -Profile Private -InterfaceAlias WLAN -Direction Inbound -Action Allow -Protocol TCP -LocalAddress $address -LocalPort 443 -RemoteAddress '10.20.0.0/16' -EdgeTraversalPolicy Block

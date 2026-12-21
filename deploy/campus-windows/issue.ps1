$ErrorActionPreference='Stop'
$vault=Join-Path $env:LOCALAPPDATA 'SmartcarCampus'
$dns=Get-Content -LiteralPath "$vault\duckdns.dpapi"
$sub=$dns[0]
if($sub -notmatch '^race-example(-[a-z0-9]{1,12})?$'){throw 'Unexpected hostname'}
if((Get-NetConnectionProfile -InterfaceAlias WLAN).Name -ne 'CampusExample'){throw 'Campus WLAN required'}
$ip=(Get-NetIPAddress -InterfaceAlias WLAN -AddressFamily IPv4 -AddressState Preferred).IPAddress
if(@($ip).Count -ne 1 -or $ip -notlike '10.20.*'){throw 'Review new campus subnet'}
$domain="$sub.duckdns.org"
$env:DUCKDNS_TOKEN=[Net.NetworkCredential]::new('',(ConvertTo-SecureString $dns[1])).Password
try{
 try{$result=Invoke-RestMethod -Uri "https://www.duckdns.org/update?domains=$sub&token=$env:DUCKDNS_TOKEN&ip=$ip" -MaximumRedirection 0 -TimeoutSec 20}
 catch{throw 'DuckDNS update connection failed'}
 if($result.Trim() -ne 'OK'){throw 'Domain not registered to this account or token rejected'}
 Write-Output "Duck DNS updated: $domain -> $ip"
 if(!(Test-Path "$vault\acme\certificates\$domain.crt")){
   & "$PSScriptRoot\lego.exe" run --accept-tos --path "$vault\acme" --dns duckdns --domains $domain --dns.propagation.wait 90s 2>&1 | ForEach-Object {([string]$_).Replace($env:DUCKDNS_TOKEN,'[hidden]') -replace 'token=[^& ]+','token=hidden'}
   if($LASTEXITCODE){throw 'Certificate issuance failed'}
 }
}finally{Remove-Item Env:DUCKDNS_TOKEN -ErrorAction SilentlyContinue}

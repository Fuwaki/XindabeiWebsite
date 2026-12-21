$ErrorActionPreference='Stop'
$vault=Join-Path $env:LOCALAPPDATA 'SmartcarCampus'
$sub=Get-Content "$vault\duckdns.dpapi" -First 1
if($sub -notmatch '^race-example(-[a-z0-9]{1,12})?$'){throw 'Unexpected domain'}
$domain="$sub.duckdns.org"
$ip=(Get-NetIPAddress -InterfaceAlias WLAN -AddressFamily IPv4 -AddressState Preferred).IPAddress
if($ip -ne '10.20.1.8' -or (Get-NetConnectionProfile -InterfaceAlias WLAN).Name -ne 'CampusExample'){throw 'Check WLAN address'}
$crt="$vault\acme\certificates\$domain"
if(!(Test-Path "$crt.crt") -or !(Test-Path "$crt.key")){throw 'Missing certificate'}
$cert=$crt.Replace('\','/')
$conf=@"
{
    admin off
    auto_https off
    servers {
        protocols h1 h2
        max_header_size 32KB
        timeouts {
            read_header 6s
            idle 60s
        }
    }
}
https://$domain {
    bind $ip
    tls "$cert.crt" "$cert.key"
    log {
        output file "campus-access.json" {
            roll_size 8MiB
            roll_keep 6
            roll_keep_for 168h
        }
        format filter {
            wrap json
            fields {
                request>headers delete
                request>uri delete
                request>tls delete
                resp_headers delete
            }
        }
    }
    @campus remote_ip 10.20.0.0/16
    handle @campus {
        reverse_proxy 127.0.0.1:18091
    }
    respond 403
}
"@
$exe=Join-Path $PSScriptRoot 'caddy.exe'
[IO.File]::WriteAllText("$vault\Caddyfile",$conf,[Text.UTF8Encoding]::new($false))
Push-Location $vault
try{
 & $exe validate --config Caddyfile
 if($LASTEXITCODE){throw 'Invalid HTTPS configuration'}
 $p=Start-Process -FilePath $exe -ArgumentList 'run --config Caddyfile' -WorkingDirectory $vault -WindowStyle Hidden -PassThru -RedirectStandardError "$vault\https.log"
 Start-Sleep -Seconds 2
 if($p.HasExited){throw 'HTTPS service did not start'}
 Set-Content -LiteralPath "$vault\gateway.pid" -Value $p.Id -Encoding ascii
}finally{Pop-Location}

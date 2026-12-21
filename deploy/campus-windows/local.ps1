param([ValidateSet('start','stop','backup','open','login','pause')][string]$Action='open')
$ErrorActionPreference='Stop'
$vault=Join-Path $env:LOCALAPPDATA 'SmartcarCampus'
$project=(Resolve-Path "$PSScriptRoot\..\..").Path
$work=Join-Path $project '.local\campus'
$exe=Join-Path $work 'smartcar.exe'
$pg=Join-Path $vault 'pg\bin\pg_ctl.exe'
$db=Join-Path $vault 'data'
$pidfile=Join-Path $vault 'app.pid'
$env:SMARTCAR_CONFIG=Join-Path $vault 'campus.env'
$origin=((Get-Content -LiteralPath $env:SMARTCAR_CONFIG |Where-Object {$_ -match '^ORIGIN='}) -replace '^ORIGIN=','')
$useGateway=$origin -match '^https://race-example(-[a-z0-9]{1,12})?\.duckdns\.org$'
function Get-CampusGateway {
 if(Test-Path "$vault\gateway.pid"){
  $g=Get-Process -Id ([int](Get-Content "$vault\gateway.pid" -Raw)) -ErrorAction SilentlyContinue
  if($g -and $g.Path -eq "$work\caddy.exe"){return $g}
 }
}
$env:PATH="$project\.local\ffmpeg;$env:PATH"
foreach($k in 'DATABASE_URL','APP_SECRET','ORIGIN','LISTEN','VIDEO_DIR','VIDEO_QUOTA_MIB','FORUM_ENABLED','STATE_DIRECTORY','S3_ENDPOINT','S3_STYLE','S3_REGION','S3_BUCKET','S3_ACCESS_KEY','S3_SECRET_KEY'){
 [Environment]::SetEnvironmentVariable($k,$null,'Process')
}
function Get-RaceWorker {
 if(Test-Path -LiteralPath $pidfile){
  $proc=Get-Process -Id ([int](Get-Content -LiteralPath $pidfile -Raw)) -ErrorAction SilentlyContinue
  if($proc -and $proc.Path -eq $exe){return $proc}
 }
}
function Test-CampusDB {
 & $pg -D $db status *> $null
 return ($LASTEXITCODE -eq 0)
}
function Start-CampusSite {
 if(!(Test-CampusDB)){
  & $pg -D $db -l "$vault\postgres.log" -w start
  if($LASTEXITCODE){throw '数据库启动失败'}
 }
 if(!(Get-RaceWorker)){
  $client=[Net.Sockets.TcpClient]::new()
  try{$client.Connect('127.0.0.1',18091)}catch [Net.Sockets.SocketException]{}
  $busy=$client.Connected;$client.Dispose()
  if($busy){throw '18091 端口已被其他程序使用'}
  $worker=Start-Process -FilePath $exe -WorkingDirectory $work -WindowStyle Hidden -PassThru -RedirectStandardError "$vault\web.log" -RedirectStandardOutput "$vault\output.log"
  Set-Content -LiteralPath $pidfile -Value $worker.Id -Encoding ascii
 }
 for($i=0;$i -lt 20;$i++){
  Start-Sleep -Milliseconds 350
  if(!(Get-RaceWorker)){throw "网站启动失败，请检查 $vault\web.log"}
  & $exe probe 2>$null
  if(!$LASTEXITCODE){
   if($useGateway -and !(Get-CampusGateway)){& "$work\gateway.ps1"}
   return
  }
 }
 throw '网站未就绪'
}
function Stop-CampusSite {
 $gateway=Get-CampusGateway
 if($gateway){Stop-Process -InputObject $gateway -ErrorAction Stop;$gateway.WaitForExit(5000)|Out-Null}
 $worker=Get-RaceWorker
 if($worker){Stop-Process -InputObject $worker -ErrorAction Stop;$worker.WaitForExit(5000)|Out-Null}
 if(Test-CampusDB){
  & $pg -D $db -w stop -m fast
  if($LASTEXITCODE){throw '数据库未完全退出'}
 }
}
switch($Action){
 'pause'{
  $gateway=Get-CampusGateway
  if($gateway){Stop-Process -InputObject $gateway -ErrorAction Stop;[void]$gateway.WaitForExit(5000)}
  if(Get-NetTCPConnection -LocalAddress 10.20.1.8 -LocalPort 443 -State Listen -ErrorAction SilentlyContinue){throw '443 端口仍有监听，请检查'}
  Write-Output '校园网入口已暂停。网站进程和数据库保留。双击 1 或重启站点（包括停站备份后恢复）会重新开放。'
 }
 'login'{Start-Process -FilePath notepad.exe -ArgumentList ('"'+$vault+'\首次登录.txt"')}
 'stop'{Stop-CampusSite;Write-Output '已停止本机站'}
 'backup'{
  $resume=[bool](Get-RaceWorker)
  $dst=Join-Path $work ('backup\'+(Get-Date -Format 'yyyyMMdd-HHmmss'))
  Stop-CampusSite
  try{
   New-Item -ItemType Directory -Path $dst -ErrorAction Stop|Out-Null
   Copy-Item -LiteralPath $db,"$work\videos",$env:SMARTCAR_CONFIG,"$vault\dbadmin" -Destination $dst -Recurse
   Write-Output "离线备份含私密资料和密钥，请勿转发。目录 $dst"
  }finally{if($resume){Start-CampusSite}}
 }
 default{
  Start-CampusSite
  Write-Output "$origin/races"
  if($Action -eq 'open'){
   if($useGateway){
    $edge="${env:ProgramFiles(x86)}\Microsoft\Edge\Application\msedge.exe"
    $domain=([uri]$origin).Host
    $address=(Get-NetIPAddress -InterfaceAlias WLAN -AddressFamily IPv4 -AddressState Preferred).IPAddress
    if($address -ne '10.20.1.8' -or (Get-NetConnectionProfile -InterfaceAlias WLAN).Name -ne 'CampusExample'){throw '请检查 CampusExample 网络和本机地址'}
    Start-Process -FilePath $edge -ArgumentList ('--user-data-dir="'+$vault+'\RaceEdge" --no-first-run --no-proxy-server --host-resolver-rules="MAP '+$domain+' '+$address+'" --app="'+$origin+'/races"')
   }else{Start-Process "$origin/races"}
  }
 }
}

[CmdletBinding()]
param()
$ErrorActionPreference = 'Stop'
$key = Join-Path $env:USERPROFILE '.ssh\smartcar-example'
$hostsFile = "$key.known_hosts"
$openSSH = Join-Path $env:SystemRoot 'System32\OpenSSH'
$ledger = Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'SmartcarShanghai\guests.tsv'
$idPattern = '\A[0-9a-f]{12}\z'
$namePattern = '\A[\p{L}0-9][\p{L}0-9 ._·-]{0,39}\z'

# 不经 shell 启动本机 OpenSSH。只读取标准输出，错误信息不回显。
function Invoke-OwnerTool([string]$exe, [string]$arguments, [string]$line) {
    $p = New-Object System.Diagnostics.Process
    $p.StartInfo.FileName = Join-Path $openSSH $exe
    $p.StartInfo.Arguments = $arguments
    $p.StartInfo.UseShellExecute = $false
    $p.StartInfo.CreateNoWindow = $true
    $p.StartInfo.RedirectStandardInput = $true
    $p.StartInfo.RedirectStandardOutput = $true
    $p.StartInfo.RedirectStandardError = $true
    try {
        $null = $p.Start()
        $result = $p.StandardOutput.ReadToEndAsync()
        $null = $p.StandardError.ReadToEndAsync()
        if ($line) {
            $bytes = [Text.Encoding]::ASCII.GetBytes($line + "`n")
            $p.StandardInput.BaseStream.Write($bytes, 0, $bytes.Length)
        }
        $p.StandardInput.Close()
        if (!$p.WaitForExit(35000)) { $p.Kill(); throw '超时' }
        if ($p.ExitCode -ne 0) { throw '失败' }
        return $result.Result
    } catch {
        if ($exe -eq 'ssh-keygen.exe') { throw '无法校验管理员身份，请检查本机密钥及 Windows OpenSSH。' }
        throw '服务器操作未确认，请检查网络和管理员密钥，再用菜单 2 查看实际授权。'
    } finally { $p.Dispose() }
}

function Get-GuestId([byte[]]$bytes) {
    $sha = [Security.Cryptography.SHA256]::Create()
    try { return [BitConverter]::ToString($sha.ComputeHash($bytes), 0, 6).Replace('-', '').ToLowerInvariant() }
    finally { $sha.Dispose() }
}

function Get-OwnerId {
    $pub = Invoke-OwnerTool 'ssh-keygen.exe' ('-y -P "" -f "' + $key + '"')
    if ($pub -cnotmatch '\A\S+ ([A-Za-z0-9+/=]+)(?:[ \t][^\r\n]*)?(?:\r?\n)?\z') { throw '无法校验管理员公钥。' }
    return Get-GuestId ([Convert]::FromBase64String($Matches[1]))
}

function Read-GuestRequest([string]$file, [string]$ownerId) {
    $info = Get-Item -LiteralPath $file
    if ($info.Extension -ne '.txt' -or $info.Length -notin 80,81,82) { throw '仅接受学生工具生成的原始申请 txt。' }
    $text = [Text.Encoding]::ASCII.GetString([IO.File]::ReadAllBytes($info.FullName))
    if ($text -cnotmatch '\A(ssh-ed25519 ([A-Za-z0-9+/]{68}))(?:\r?\n)?\z') { throw '申请需为一行无注释的 Ed25519 公钥。' }
    $line = $Matches[1]
    $raw = [Convert]::FromBase64String($Matches[2])
    # SSH 二进制格式为 11 字节算法名和 32 字节公钥，各带 4 字节大端长度。
    if ($raw.Length -ne 51 -or [BitConverter]::ToString($raw, 0, 19) -cne '00-00-00-0B-73-73-68-2D-65-64-32-35-35-31-39-00-00-00-20') {
        throw '公钥格式错误。'
    }
    $id = Get-GuestId $raw
    if ($id -ceq $ownerId) { throw '拒绝使用管理员公钥申请参赛授权。' }
    return [pscustomobject]@{ Id = $id; Line = $line }
}

function Invoke-GuestCommand([string]$action, [string]$value) {
    if (!(Test-Path -LiteralPath $key -PathType Leaf) -or !(Test-Path -LiteralPath $hostsFile -PathType Leaf)) {
        throw '请在已配置管理密钥及服务器指纹的原电脑、原 Windows 账户下打开。'
    }
    $line = ''
    if ($action -ceq 'approve' -and $value -cmatch '\Assh-ed25519 [A-Za-z0-9+/]{68}\z') {
        $line = $value
        $command = 'approve'
    } elseif ($action -ceq 'revoke' -and $value -cmatch $idPattern) {
        $command = 'revoke ' + $value
    } elseif ($action -ceq 'list' -and !$value) {
        $command = 'list'
    } else { throw '无效的操作或授权编号。' }

    $options = '-T -F none -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=yes ' +
        '-o IdentityAgent=none -o ConnectTimeout=10 -o GlobalKnownHostsFile=none ' +
        '-i "' + $key + '" -o "UserKnownHostsFile=\"' + $hostsFile.Replace('\','/') + '\"" '
    $reply = Invoke-OwnerTool 'ssh.exe' ($options + 'ubuntu@192.0.2.10 sudo -n /usr/local/sbin/smartcar-guests ' + $command) $line
    if ($command -eq 'list' -and $reply) {
        if ($reply -cnotmatch '\A[0-9a-f]{12}(?:\r?\n[0-9a-f]{12})*(?:\r?\n)?\z') { throw '服务器返回的授权列表格式异常。' }
        return ($reply.TrimEnd() -split '\r?\n')
    }
}

# 仅记录已确认的操作。台账只留在此 Windows 账户，按编号取最近一次记录。
function Get-LocalGuests {
    $entries = @{}
    if (Test-Path -LiteralPath $ledger -PathType Leaf) {
        foreach ($row in [IO.File]::ReadAllLines($ledger)) {
            $date, $id, $state, $name = $row -split "`t", 4
            if ($id -cmatch $idPattern -and $date -cmatch '\A[0-9-]{10} [0-9:]{5}\z' -and
                $state -in '批准','撤销' -and (!$name -or $name -cmatch $namePattern)) {
                $entries[$id] = [pscustomobject]@{ Name = $name; State = $state; Date = $date }
            }
        }
    }
    return $entries
}

function Add-LocalGuest([string]$id, [string]$state, [string]$name) {
    Write-Host "服务器已确认$state $id  $name" -ForegroundColor Green
    try {
        $null = [IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($ledger))
        $date = Get-Date -Format 'yyyy-MM-dd HH:mm'
        [IO.File]::AppendAllText($ledger, "$date`t$id`t$state`t$name`r`n", [Text.Encoding]::UTF8)
    } catch { Write-Warning '本机台账写入失败，请记下上方编号。服务器操作已成功。' }
}

function Select-GuestFiles {
    Add-Type -AssemblyName System.Windows.Forms
    $dialog = New-Object System.Windows.Forms.OpenFileDialog
    try {
        $dialog.Title = '选择学生发来的申请 txt，可按住 Ctrl 多选'
        $dialog.Filter = '申请文件 (*.txt)|*.txt'
        $dialog.Multiselect = $true
        if ($dialog.ShowDialog() -ne 'OK') { return }
        return $dialog.FileNames
    } finally { $dialog.Dispose() }
}

function Approve-GuestFiles {
    $files = @(Select-GuestFiles)
    if (!$files.Count) { return }
    $ownerId = Get-OwnerId
    $seen = @{}
    foreach ($file in $files) {
        Write-Host ("`n申请文件  " + [IO.Path]::GetFileName($file))
        try {
            $request = Read-GuestRequest $file $ownerId
            $id = $request.Id
            if ($seen[$id]) { Write-Host "已跳过本批次重复编号 $id"; continue }
            $seen[$id] = $true
            $old = (Get-LocalGuests)[$id].Name
            Write-Host "请与本人核对编号  $id  $old"
            $name = (Read-Host '本机备注，可填昵称或队号，回车保留原值').Trim()
            if (!$name) { $name = $old }
            if ($name -and $name -cnotmatch $namePattern) { throw '备注应以文字或数字开头，限 40 字，可含空格、点、下划线和短横线。' }
            if ((Read-Host "确认批准 $id  $name ？输入 Y 确认，回车跳过") -cnotmatch '\A[Yy]\z') { continue }
            Invoke-GuestCommand 'approve' $request.Line
            Add-LocalGuest $id '批准' $name
        } catch { Write-Host $_.Exception.Message -ForegroundColor Red }
    }
}

function Revoke-Guest {
    $id = Read-Host '输入要撤销的 12 位小写编号，回车取消'
    if (!$id) { return }
    if ($id -cnotmatch $idPattern) { throw '编号必须是 12 位小写十六进制字符。' }
    $name = (Get-LocalGuests)[$id].Name
    if ((Read-Host "确认撤销 $id  $name ？输入 Y 确认，回车取消") -cnotmatch '\A[Yy]\z') { return }
    Invoke-GuestCommand 'revoke' $id
    Add-LocalGuest $id '撤销' $name
}

function Show-Guests([switch]$Local) {
    $entries = Get-LocalGuests
    if ($Local) {
        Write-Host "本机最后操作，当前授权以服务器为准  $ledger"
        $ids = @($entries.Keys | Sort-Object)
    } else {
        $ids = @(Invoke-GuestCommand 'list')
        Write-Host "服务器当前授权共 $($ids.Count) 人"
    }
    foreach ($id in $ids) {
        $entry = $entries[$id]
        if ($Local) { Write-Host "$id  $($entry.Date)  $($entry.State)  $($entry.Name)" }
        else { Write-Host "$id  $($entry.Name)" }
    }
}

while ($true) {
    Write-Host "`n1 批准申请（可多选）  2 查看服务器授权  3 撤销一人  4 本机台账  0 退出"
    try {
        switch (Read-Host '请选择') {
            '1' { Approve-GuestFiles }
            '2' { Show-Guests }
            '3' { Revoke-Guest }
            '4' { Show-Guests -Local }
            '0' { return }
            default { Write-Host '请输入 0 至 4。' }
        }
    } catch { Write-Host $_.Exception.Message -ForegroundColor Red }
}

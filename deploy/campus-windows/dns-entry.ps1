Add-Type -AssemblyName System.Windows.Forms
$form=New-Object Windows.Forms.Form
$form.Text='信达杯 · 校园网域名授权'
$form.Width=520
$form.Height=300
$form.StartPosition='CenterScreen'
$label=New-Object Windows.Forms.Label
$label.SetBounds(18,12,470,85)
$label.Text="在 Duck DNS 登录并添加下方子域名，已有同名记录请先确认归属。`n把账号的 token 粘贴到密码框，切勿发到聊天。`n密钥仅在本机使用 Windows 用户加密保存。域名会公开解析到校园内网 IP，用于申请公开可信的 HTTPS 证书。"
$form.Controls.Add($label)
$name=New-Object Windows.Forms.TextBox
$name.SetBounds(18,101,255,28)
$name.Text='race-example'
$form.Controls.Add($name)
$suffix=New-Object Windows.Forms.Label
$suffix.SetBounds(275,103,150,25)
$suffix.Text='.duckdns.org'
$form.Controls.Add($suffix)
$token=New-Object Windows.Forms.TextBox
$token.UseSystemPasswordChar=$true
$token.SetBounds(18,137,440,28)
$form.Controls.Add($token)
$terms=New-Object Windows.Forms.LinkLabel
$terms.SetBounds(18,171,430,24)
$terms.Text="查看 Let's Encrypt 证书订户协议"
$terms.add_LinkClicked({Start-Process 'https://letsencrypt.org/repository/'})
$form.Controls.Add($terms)
$save=New-Object Windows.Forms.Button
$save.SetBounds(18,199,440,34)
$save.Text='同意证书订户协议并保存授权'
$save.add_Click({
 $sub=$name.Text.Trim().ToLowerInvariant()
 $val=$token.Text.Trim()
 if($val -notmatch '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' -or $sub -notmatch '^race-example(-[a-z0-9]{1,12})?$'){
 [void][Windows.Forms.MessageBox]::Show('请核对子域名和 token。如有重名，可在默认名称后加 - 和数字。');return}
 $dir=Join-Path $env:LOCALAPPDATA 'SmartcarCampus'
 $sealed=ConvertFrom-SecureString (ConvertTo-SecureString $val -AsPlainText -Force)
 [IO.File]::WriteAllLines((Join-Path $dir 'duckdns.dpapi'),[string[]]@($sub,$sealed))
 $token.Clear()
 $form.Close()
})
$form.Controls.Add($save)
[void]$form.ShowDialog()
$form.Dispose()

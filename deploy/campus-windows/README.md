# Windows 校园网单机参考

开发环境直接按项目根目录 DEVELOPMENT.md 操作即可。以下文件用于理解原机运维，不能直接覆盖现有主机。样例中的 IP、子网、Wi-Fi 名称、域名和 Caddy 校验值均需重新配置。请先在独立电脑验证。

- local.ps1 管理启动、停止、暂停校内入口与停站备份。配套脚本使用项目根目录下 .local/campus 存放 smartcar.exe、caddy.exe、lego.exe 和 gateway.ps1，.local/ffmpeg 存放视频工具。其余维护脚本按需复制。PostgreSQL 工具、独立数据目录和 campus.env 分别在用户 LocalAppData 下 SmartcarCampus 的 pg/bin、data 和根目录。原机回环端口为网站 18091 和数据库 55861。
- bootstrap.go.txt 为专用空库初始化参考，依赖预先创建的 campus_owner 和受保护的 dbadmin 文件。status.go.txt 为只读汇总示例。二者独立使用，勿放进主包一起编译。
- dns-entry.ps1 通过当前 Windows 用户加密保存授权，issue.ps1 用 Duck DNS 和 lego 申请证书。仅在已授权、自有域名并同意证书协议后使用。没有自动续期。gateway.ps1 配置 Caddy 2，firewall.ps1 需要管理员授权，只对指定来源开放 TCP 443。确保 ORIGIN 与实际 HTTPS 域名一致。
- campus.py 用于学校域名的另一套独立配置，二维码依赖 qrcode、Pillow 和 zxing-cpp。不要混用两套 Caddyfile。先验证域名、证书与手机实测，再分发二维码。
- 本地停站备份含敏感配置且与主机同盘。应另做离线备份，单独保存证书、域名配置并演练恢复。暂停后再次启动可能恢复校内入口。

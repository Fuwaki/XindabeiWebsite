# 受邀设备访问

本目录对应上海试用机的私有竞赛站 1.2.0。管理员仍用原始 SSH 连接。使用者需要自己的 Windows 账户、受邀设备的公钥授权以及站内账号。网站留在云机回环接口，未提供公共 Web 入口。开放对象由主办方核实。学校审批、报名个人信息告知、视频展示授权和保存期限需分别落实。

## 使用

学生包只有 Windows x64 程序和说明。学生在解压后的目录双击生成一行公钥申请，管理员核对 12 位标识后，用 owner 目录的「管理参赛授权.cmd」逐台批准。再次双击会打开 http://127.0.0.1:8090/ 。关闭入口或撤销授权会断开连接。管理员和参赛程序不能同时占用同一台电脑的 8090。设备授权不证明本人身份，不限制接入网络来自某所学校，也不会代替站内注册、报名、停用及权限管理。

Windows 程序以 DPAPI 保护当前用户的专用密钥，保存在 LocalAppData 下。申请文本中没有姓名和私钥。程序固定验证云机 SSH 主机公钥。更换主机、系统镜像、站点版本或赛事时必须复核客户端中的地址、公钥、版本与本地目录标识，重新发布。不要打包本机申请、缓存、管理脚本或任何密钥目录。

## 运行边界

* server/guests.py 仅由服务器所有者运行。受理单行 Ed25519 公钥，通过原始 SSH 公钥的 SHA-256 前 12 位十六进制生成编号。每个编号使用单独的无交互系统账号。拒绝管理员公钥、重复编号对应不同公钥及设备地址冲突。
* 系统授权文件由 root 管理，单把公钥限制到一个回环目的地址的 18090 端口。OpenSSH 对参赛组禁用命令会话、SFTP、远程端口转发、Unix 套接字转发及交互登录。管理账户保持原策略。云安全组和主机防火墙不需要新增入站端口。
* 网关用低权限服务读取 /etc/smartcar-guests/active 下的编号，只转发参赛需要的 HTTP 接口，重建客户端地址用于限制频率。服务端撤销时移除对应公钥和设备标识并结束该访客会话。账本保留已分配地址，防止复用。每天的站点数据库备份不含这套设备授权。迁移时宜按名单重新授权。
* 安装时从 smartcar-month.timer 复制到期时间，生成独立的 smartcar-guests-expire.timer。在本次配置下均为北京时间 2027 年 1 月 19 日零点。之后单独调整网站停站时间，不会自动延长访客授权。到期后请按主办方约定清理数据。
* 视频提交需要在新建或编辑比赛时启用「无裁判模式」。若开启排行榜，有对应权限的登录用户可查看实名、成绩和当前视频。浏览器优先使用 WebCodecs，不支持时需要支持多线程 WASM，并能直接访问 `cdn.jsdelivr.net` 下载 FFmpeg 在本机处理，否则请更换浏览器。原片最大 500 MiB，合规视频直接上传，其他视频先压缩，两种方式上传文件均不超过 50 MiB，现设时长上限 300 秒。每次正式发布前请用实际受邀电脑在使用网络中试传。

## 构建与校验

在项目根目录使用 Windows PowerShell 执行以下命令。开发目录只保存源文件。运行前核对实例和密钥绑定，不得覆盖已有网站安装。

```powershell
go test -count=1 ./deploy/participants/...
go vet ./deploy/participants/...
$env:CGO_ENABLED='0'
$env:GOOS='windows'
$env:GOARCH='amd64'
go build -trimpath -buildvcs=false -ldflags '-s -w' -o dist/智能车竞赛入口.exe ./deploy/participants/client
$env:GOOS='linux'
go build -trimpath -buildvcs=false -ldflags '-s -w' -o dist/smartcar-guest-gateway ./deploy/participants/gateway
Remove-Item Env:GOOS,Env:GOARCH,Env:CGO_ENABLED
```

客户端的 -request 参数只导出申请。-check 参数在已有身份下仅验证连接和 /readyz，-check -hold 额外保持本机入口。测试不得使用或分发管理员私钥。服务器安装脚本面向已完成 month 私有模式的专用主机，运行前先核实恢复通道。在独立目录准备 server 下三个文件、Linux 网关、同名 service 和仅含一行无注释管理员公钥的 owner.pub。校验文件后才可由管理员执行安装。已安装的机器不要重复执行 install.sh。

本次验证用隔离数据库和独立网络命名空间跑通报名、断点续传、视频转码、成绩提交及回放。实际 Windows 客户端在同一电脑上模拟两把独立密钥，验证了未授权拒绝、授权访问、单独撤销、已有会话中止及恢复管理员连接。没有在真实同学的电脑和校园出口上测试。

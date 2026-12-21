# 校赛网站单机部署与到期停站

这个安装器面向**新分配给本次比赛的独立虚拟机**。默认从首次安装时起运行一个月，按北京时间在下月同日同一时刻停站，月底超出下月天数时取下月最后一天。可指定更早的停站日期。到期后停止竞赛服务，配有专用 Caddy 的模式同时停止 Caddy。保留数据库、密钥、视频和备份。**脚本不会申请、退订或释放服务器，不会关闭云服务商的续费。** 虚拟机回收后，本机数据也可能丢失。

## 本次使用私有模式

在新的 Ubuntu 24.04 x86_64 服务器上，使用仅管理员可读的空目录，解压外层安装包，保留内层压缩包原样。不要上传开发机的 `.local`。云安全组只允许管理者从获准来源接入 SSH，勿开放 80、443、5432、8090 或 2019。核对压缩包来源及校验值后执行一次。

```bash
tar -xzf smartcar-month-1.2.0.tar.gz
sha256sum -c SHA256SUMS && sudo bash install.sh --private
```

确定回收时间后，可在安装时将最后一行改为 `sha256sum -c SHA256SUMS && sudo bash install.sh --until 2027-01-18 --private`。示例于北京时间 2027 年 1 月 18 日零点停站，实际日期须早于服务器回收并留出备份时间。

私有模式不安装 Caddy，无需域名和网站证书。安装器仅将竞赛程序绑定到服务器的 `127.0.0.1:8090`，并核对新建 PostgreSQL 的监听地址。管理员在自己的电脑上把下列命令中的 SSH 目标替换为实际登录名和服务器地址，核对服务器指纹后保持连接。

```bash
ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:8090:127.0.0.1:8090 ubuntu@服务器地址
```

浏览器访问 [http://127.0.0.1:8090/](http://127.0.0.1:8090/)。为匹配表单来源校验，请使用完整地址，不要替换为 localhost 或其他端口。跨主机流量由 SSH 加密。请在可信的个人电脑上操作，避免与另一个使用同一回环地址的开发站点共用浏览器资料。按 Ctrl+C 关闭隧道后，本机入口即断开，服务器仍运行。

在另一个私有 SSH 会话执行 `sudo cat /etc/smartcar/admin-once`，用 `admin` 在 24 小时内登录并改密，然后移除临时密码文件。用 `sudo /usr/local/bin/smartcar probe`、`sudo ss -Hltn '( sport = :8090 or sport = :5432 )'` 及下文的备份命令核查状态。此模式仅供拥有运维权限的人员验收，尚未面向学生开放。

## 校内专用入口

- 选 x86_64、systemd、可用 sudo 的 Ubuntu 24.04 LTS，或 Debian 12/13、Ubuntu 26.04 LTS。需要发行版软件源提供 Caddy、PostgreSQL、FFmpeg 和 curl。Ubuntu 的 Caddy 来自 [Universe](https://packages.ubuntu.com/caddy)。安装脚本会拒绝接管已有数据库、网站或竞赛系统。
- 本次按**仅限校园网**申请。由校方给出虚拟机固定地址、校内域名解析、核准访问的来源网段及 HTTPS 证书方案。网段应覆盖实际使用的教学区、宿舍区等网络。在校方网关限制入站来源，只放行校内核准来源到 TCP 443，不做公网转发。运维通道仅对授权管理员开放。请勿向学生网段开放 5432、8090 或 2019。
- 校内模式用 Python 3 和 OpenSSL 做预检。校方管理员在服务器上准备仅 root 可读的 `/root/smartcar-tls/fullchain.pem` 和对应的 `privkey.pem`。使用学校认可、服务器和学生终端信任、覆盖实际域名的证书，校方确认有效期覆盖使用期。勿将私钥和管理员密码放入聊天、表单、Git 或交接压缩包。安装器给 Caddy 配置专用证书副本，不自动续签。
- 校内模式绑定指定校内 IP 和 127.0.0.1，使用 [Caddy 的直接连接来源](https://caddyserver.com/docs/caddyfile/matchers#remote-ip) 限制访问，无公网证书申请。此配置要求直连，由校园网统一网关终止 HTTPS 时应由网管在网关实施来源限制并协调后端转发，不能把网关地址加入白名单后就视作完成校内隔离。

## 校内模式首次安装

在新机上准备私有空目录。将收到的 `smartcar-month-版本号.tar.gz` 放入其中并解压外层，保留内层 `smartcar-linux-x64.tar.gz` 原样。不要上传开发机的 `.local`。切换到该目录，核对文件来源、校验和及批准的停站日期。以下是演示参数，依次替换为学校实际批准的域名、虚拟机网卡 IP 和一个或多个校内来源 CIDR。缺省参数或预检失败时不会降级为公网模式。

```bash
sha256sum -c SHA256SUMS && sudo bash install.sh --campus car.example.edu.cn 10.10.1.8 10.20.0.0/16 10.30.0.0/16
```

如果获批时先做内部验收、之后才正式开站，可用下面这条命令指定批准的停站日。示例将于北京时间 2027 年 1 月 18 日零点停站。应结合实际回收时间预留备份和下载时间。

```bash
sha256sum -c SHA256SUMS && sudo bash install.sh --until 2027-01-18 --campus car.example.edu.cn 10.10.1.8 10.20.0.0/16
```

安装器检查端口和发布包，调用发行版包管理器及原发布包安装程序，创建本机数据库和专用角色，随机生成密码与应用密钥，在开放网站前初始化管理员。初次使用请在私有终端执行下列命令。

```bash
sudo cat /etc/smartcar/admin-once
sudo /usr/local/bin/smartcar probe
sudo systemctl list-timers --all smartcar-month.timer
```

在 24 小时内通过 HTTPS 登录 `admin`，补全资料并改密后执行 `sudo rm /etc/smartcar/admin-once`。妥善单独保存 `/etc/smartcar/config.env`。论坛默认关闭，邮件需在后台配置后测试。正式收集信息前，由学院确认信息用途、成绩和视频可见范围、联系渠道及留存期限，在报名入口展示相应说明。

### 比赛视频

本次私有验收使用 2 核、2 GB 内存、50 GB 磁盘、3 Mbps 带宽的主机。安装后以 `/var/lib` 的可用容量扣除 6 GiB，再取一半作为视频配额，最多 40 GiB。视频目录使用 systemd 的 `/var/lib/smartcar/videos`。2 GB 机型将竞赛服务与单线程转码进程共用的内存软硬限制调到 448 MiB 和 640 MiB，约 4 GB 及以上机型对应 768 MiB 和 1 GiB。3 Mbps 出口下应避免多人同时播放，真实负载仍需压测。

此包将新库成片平均码率上限设为 1.5 Mbps，时长上限保留 300 秒。先在「管理 → 视频设置」核对画质，确认计时器读数清晰。建赛时勾选「无裁判模式」，填写提交时段和每队每赛道的次数。队伍、赛道和最终比赛名称未预填。

例如 100 队各参加一个赛道，每队 3 次，每段 300 秒，按码率上限估算成片合计约 16.9 GB。每份在途原片还要预留至多 500 MiB 和 200 MiB 转码空间，20 份约需 13.7 GiB。报名人数、重复参赛或同时上传量增加时，请核算实际剩余量后调整 `VIDEO_QUOTA_MIB` 并重启服务。转码串行处理，建议分批提交并留足截止前的处理时间。

### 开放前验收

1. 让两位测试人员分别从教学区和宿舍区校园网访问首页及 `https://实际域名/readyz`，确认 HTTPS 无警告、就绪接口返回 204。关闭 Wi-Fi、切到校外移动网络后应无法访问或返回 403。
2. 用模拟资料演练报名、上传、断点续传、转码、提交、榜单更新和播放，确认访客不能浏览成绩视频。检查网页获得的来源是否被网关统一转换。当前同一来源 IP 每小时最多成功注册 40 次，共享出口需要提前安排分批注册或按学校批准的策略调整。
3. 证书检查超时后查看 `sudo journalctl -u caddy -u smartcar -n 100 --no-pager` 并检查域名和网络。不要重复运行安装器。后续升级用内层发布包的 `sudo sh install.sh update`，保留校内 Caddy 配置及停站计划。

安装器另支持显式 `--public` 模式，仅供另行批准的独立公网部署使用。本次校内申请不使用该模式。

## 备份与延期

安装时先生成一次数据库备份。开放期内每天北京时间 02:30 由 `smartcar-daily.timer` 在线执行数据库备份，在 `/var/backups/smartcar/daily/` 按星期几轮换七个槽位。命令成功且归档目录可读后才替换同一星期几的旧备份。每日备份不含视频和应用密钥，不能单独恢复全部业务。在低峰期、关键比赛节点及回收前另做完整备份，及时按学校要求转存到受保护的异机位置。

```bash
sudo systemctl list-timers --all smartcar-daily.timer smartcar-month.timer
sudo journalctl -u smartcar-daily.service -n 20 --no-pager
sudo df -h /var/lib /var/backups
```

手动完整备份命令如下。

```bash
sudo /usr/local/sbin/smartcar-month backup
```

备份命令会短暂停止正在运行的竞赛服务，导出数据库和本机数据目录，随后在期限内恢复原本运行的服务。在低峰期执行，避开上传和转码。备份保存在 `/var/backups/smartcar/` 的时间戳子目录。只使用命令成功且含 `SHA256SUMS` 的完整目录。每次均为全量备份，请检查剩余磁盘。回收前将备份安全下载至授权设备，另行保管配置密钥。若改用对象存储或自定义视频目录，还要单独备份对应文件。

批准延期后，先确认虚拟机和相关资源的使用期限，再设置新停站日期。若已经停站，需重新启动服务。

```bash
sudo /usr/local/sbin/smartcar-month until 2027-02-01
sudo systemctl start smartcar
sudo systemctl list-timers --all smartcar-month.timer
```

计时器保存 UTC 时间戳，`list-timers` 按主机时区显示。到期后即使重启主机也会跳过网站启动。提前长期停用执行 `sudo systemctl disable --now smartcar`，恢复使用 `sudo systemctl enable --now smartcar`。只有配有专用 Caddy 的模式，才应在对应启停命令末尾加上 `caddy`。

## 在全新环境演练恢复

1. 在独立、限制访问的新机装好同版本程序及相同或更高主版本的 PostgreSQL。使用上面的安装器建立新角色和配置，不接受真实用户注册。将受信任备份的三个文件放在仅 root 可读的 `/root/smartcar-restore` 中，旧配置另存。
2. 以下命令仅适用于这个新环境。以 root 进入，逐条核查。保留新机空库，使用原库名恢复。视频目录如有实际文件先停止操作并核实来源。

```bash
sudo -i
set -e
cd /root/smartcar-restore
sha256sum -c SHA256SUMS
systemctl disable --now smartcar
test -z "$(find /var/lib/smartcar/. -type f -print -quit)"
runuser -u postgres -- psql -X -v ON_ERROR_STOP=1 -d postgres <<'SQL'
ALTER DATABASE smartcar RENAME TO smartcar_fresh;
CREATE DATABASE smartcar ENCODING 'UTF8' TEMPLATE template0;
REVOKE ALL ON DATABASE smartcar FROM PUBLIC;
GRANT CONNECT ON DATABASE smartcar TO smartcar;
SQL
runuser -u postgres -- pg_restore --single-transaction -d smartcar < database.dump
tar --no-same-owner -xf state.tar -C /var/lib/smartcar
chown -Rh --reference=/var/lib/smartcar/. /var/lib/smartcar/.
exit
```

3. 使用 `sudoedit /etc/smartcar/config.env`，将原配置中的 `APP_SECRET` 恢复到新配置，保留新机的数据库密码与实际域名。按需恢复视频配额等配置。新机临时管理员凭据在恢复后不适用，请移除。检查停站日期，再执行下列命令。确认原管理员可登录，核对报名名单、成绩、图片及视频后再放行。

```bash
sudo /usr/local/bin/smartcar check
sudo systemctl enable --now smartcar
sudo /usr/local/bin/smartcar probe
```

对于校内或公网模式，恢复前同时停用专用 Caddy，恢复验收通过后再执行 `sudo systemctl enable --now caddy`。私有模式不执行 Caddy 命令。

## 维护者重新打包

从项目根目录执行 `sh build.sh` 并验证当前版本后，运行 `bash deploy/month/package.sh`。外层压缩包只包含安装与管理脚本、校内配置生成器、本说明、原版 Linux 发布包和校验清单。校方申请材料需单独交给负责人。

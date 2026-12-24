# 信息学院智能车竞赛系统 · 开发交接

## 取得工作副本

使用交接 ZIP 时，在解压后的 `START-HERE.md` 所在目录运行下面的命令。如果已经从其他 Git 仓库检出项目，直接进入下一节。

```sh
git clone -b main main.bundle work
cd work
git remote remove origin
git log -1 --oneline
```

`main.bundle` 包含打包时 main 分支的历史。克隆生成的 origin 指向本地文件，移除后可自行关联团队仓库。旁边的 `source` 是同一提交的源码快照。选一个目录开发即可。

## 本地启动

准备 Go 1.27.4（见 go.mod）、PostgreSQL 及 Git。视频处理还需要 PATH 中可用的 FFmpeg、ffprobe 和 libx264 编码器。日常开发无需 Caddy、Node 或对象存储账号。

在专用开发库 `smartcar` 中按 [README 的建库步骤](README.md#linux-首次部署)准备角色和同名空模式。下面的命令在项目根目录执行。有网络时 Go 会按 go.mod 和 go.sum 获取依赖。离线时先按交接包的 START-HERE.md 复制 vendor 目录。

### Linux / macOS

```sh
mkdir -p .local
cp -n deploy/config.env.example .local/config.env
chmod 600 .local/config.env
export SMARTCAR_CONFIG="$PWD/.local/config.env"
go build -o .local/smartcar .
.local/smartcar keygen
```

### Windows PowerShell

```powershell
New-Item -ItemType Directory -Force .local | Out-Null
if (-not (Test-Path .local/config.env)) { Copy-Item deploy/config.env.example .local/config.env }
$env:SMARTCAR_CONFIG = (Resolve-Path .local/config.env).Path
go build -o .local/smartcar.exe .
.local/smartcar.exe keygen
```

编辑 `.local/config.env`，把生成的密钥填入 APP_SECRET，数据库连接中的 CHANGE_ME 替换成已做 URL 编码的开发库密码。设置 `ORIGIN=http://127.0.0.1:8090`，保留 `LISTEN=127.0.0.1:8090`。使用 UTF-8，每行一个 KEY=value，不加引号。进程已有的同名环境变量优先。每次新开终端需重新设置 SMARTCAR_CONFIG。

执行下面的命令。PowerShell 中把 `.local/smartcar` 换成 `.local/smartcar.exe`。仅首次初始化空库时执行 admin init，使用终端给出的临时密码登录。

```sh
.local/smartcar check
.local/smartcar admin init
.local/smartcar
```

打开 [本地首页](http://127.0.0.1:8090/)，用 admin 登录并完成首次改密。可在另一个已配置环境变量的终端运行 `.local/smartcar probe`。前端模板、静态资源和迁移脚本都嵌入程序，修改后重新构建并启动。

修改参赛端 `ui/src` 时，先运行 `npm ci --prefix ui`，再运行 `npm run typecheck --prefix ui` 和 `npm run build --prefix ui`，将 `internal/web/static/` 下的 `scene.js` 和 `scene.css` 随源码一起提交。开发时可用 `npm run dev --prefix ui` 监听修改，提交前仍要运行一次正式构建。仅使用已提交的前端产物时不需要 Node。访问 `/races?classic=1` 可对照经典界面。

## 常改的代码

| 需求 | 入口和约束 |
| --- | --- |
| 路由、授权、表单 | main.go 注册模块。internal/web 负责会话、权限和响应。写操作校验权限，使用 web.Fail 返回错误，保留原表单。 |
| 首页、公告、资料 | internal/race/catalog.go、internal/forum、internal/web/templates/races.html。FORUM_ENABLED 默认关闭，接口和管理项同时受限。 |
| 报名、队员、退队 | internal/race/race_signup.go。按实名与学号匹配账号，同一用户每赛道一队。邮件通过 internal/outbox 入队。 |
| 提交与榜单 | internal/race/submissions.go、race_events.go 和 internal/web/static/race.js。信达杯按加减秒后的最快有效成绩上榜，普通赛按最新有效成绩上榜，变更须同步推送。 |
| 视频 | internal/video 处理上传、转码、存储与播放。后台 /admin/video 配置限制和存储。切换后既有成片仍从原位置读取。 |
| 数据库 | internal/schema/migrations。保留已发布 SQL 的编号、文件名和内容。新迁移按序追加，版本和校验和在启动时检查。 |

## 验收与发布

1. 运行 `go vet ./...` 和 `go test -count=1 ./...`。设置 TEST_DATABASE_URL 指向**独立测试库**，账号要能创建模式。未设置时涉及数据库的测试会跳过。每次测试创建独立随机模式并清理。
2. 浏览器回归还需要 Node、playwright-core 和匹配的浏览器。设置 TEST_BROWSER=msedge 后运行 `go test -run TestBrowserForms -count=1 .`。安装视频工具后会覆盖视频提交、跨页实时更新和分段读取。另设 `TEST_FFMPEG_WASM=1` 可在禁用 WebCodecs 后从 jsDelivr 实际加载 FFmpeg，验证多线程压缩、上传和成片；`TEST_WASM_VIDEO` 可指定本地测试视频。反向代理要保留 `Cross-Origin-Opener-Policy: same-origin` 和 `Cross-Origin-Embedder-Policy: require-corp`，以便使用共享内存。
3. 人工验收时创建一场开启无裁判模式和实时排行榜的比赛，确保提交时间覆盖当前时间。报名后上传短视频，连续提交两个不同成绩，普通赛确认第二次成绩覆盖首次。信达杯确认较慢成绩不会覆盖较快成绩，作废最快成绩后回退到下一条有效记录。另用无榜单查看权限的非队员账号确认无法观看。
4. 标准发布包面向 Linux x64。Windows 校园网单机运维参考 deploy/campus-windows/。更新 VERSION 后在 Linux 运行 `sh build.sh`。部署、升级、回退、SSE 压测和备份详见 [README.md](README.md)。如需重新交接，工作区提交到 main 后运行 `python3 tools/handoff.py`（Python 3.10+）。

### main 正式站和 dev 开发站

`.github/workflows/smartcar.yml` 对 PR 只做检查。推送 `main` 或 `dev` 时分别构建同一提交的 Linux 包并上传 Artifact；对应开关开启后才会部署。要预览某个 PR，将它合入 `dev`；验收后把目标改动合入 `main`，不必合并整个 `dev`。Actions 中也可对这两个分支手动运行，旧提交不能覆盖新版本。

**服务器只初始化一次**（以下从受信任的 main 检出目录执行）。适用于 README 的 Linux x64 标准安装，正式服务必须已运行，数据库为本机 `127.0.0.1:5432` 的 `smartcar`、同名用户及模式。SSH 使用专用账号，不复用管理员密钥。

1. 确认 PostgreSQL 回环 TCP 使用 SCRAM，不使用 `trust`。DBA 先显式授权所有需要连接正式库的角色，包括 `GRANT CONNECT ON DATABASE smartcar TO smartcar;`，再执行 `REVOKE CONNECT ON DATABASE smartcar FROM PUBLIC;`。在 `pg_hba.conf` 通用规则前依次允许 `host smartcar_dev smartcar_dev 127.0.0.1/32 scram-sha-256`、拒绝 `host all smartcar_dev all reject` 和 `local all smartcar_dev reject`，重载 PostgreSQL。
2. `sudo bash deploy/dual/init-dev.sh https://dev.example.com` 从正式安装复制初始程序，创建独立的 `smartcar_dev` 数据库、角色、密钥、视频目录及 3 组 15 队模拟成绩。临时管理员凭据见 `/etc/smartcar-dev/admin-once`，24 小时内改密后删除。后续 dev 推送保留数据，不运行初始化脚本。
3. 两个 DNS 记录指向同一台主机。将 `deploy/dual/Caddyfile` 的站点合入 Caddy 2.8+ 配置，替换为两个配置文件中的 ORIGIN 域名，保留原访问限制。用 `caddy hash-password` 生成开发站入口密码哈希，放入 Caddy 服务的 `SMARTCAR_DEV_HASH` 环境变量（也可直接替换配置中的 `{$SMARTCAR_DEV_HASH}`）。管理接口应使用仅 Caddy 用户可访问的 Unix socket，避免开发站进程访问本机管理端口。在相同环境下验证配置并重载，分别检查正式站及通过 developer 认证的开发站 `/readyz` 返回 204。8090、8091、5432 不对外开放。
4. 在安全设备的仓库外生成四对独立 Ed25519 密钥（如 `ssh-keygen -t ed25519 -N '' -f main-ssh`），命名 `main-ssh`、`main-sign`、`dev-ssh`、`dev-sign`。只将四个 `.pub` 文件放到服务器的专用目录，执行 `sudo bash deploy/dual/install-keys.sh 公钥目录`。该命令创建只允许固定命令的 `ship-main`、`ship-dev` 账号。部署工具更新须由管理员审查后安装，dev 发布只能替换受限服务的二进制。
5. GitHub Environments `production` 仅授权分支 `main`，`development` 仅授权分支 `dev`。各自设置 Variables `DEPLOY_HOST`、`DEPLOY_PORT`（默认 22）、`DEPLOY_USER`（对应 ship 账号），Secrets `DEPLOY_KNOWN_HOSTS`（独立核验的主机公钥记录）、`DEPLOY_SSH_KEY`（对应 ssh 私钥）、`RELEASE_SIGNING_KEY`（对应 sign 私钥）。仅允许可信成员写入这两个分支，尤其 main 的签名包会以 root 执行安装。先启用仓库 Actions 变量 `DEPLOY_DEV=true`，验收通过再设置 `DEPLOY_MAIN=true`。关闭开关不影响 CI。仅在 Runner 有获准 SSH 通路时启用，不为此放宽防火墙。

正式升级前停止站点写入并将数据库备份至 `/var/backups/smartcar/pre-deploy/`（保留 10 份，含版本及校验清单）。`/etc/smartcar/deploy-freeze` 存在时拒绝升级。失败时保留备份，安装器尝试恢复原程序，不自动覆盖数据库。需恢复数据时遵循 README 的备份要求，在独立库验证 `pg_restore --single-transaction` 后人工切换。配置和视频须另行备份。开发站日志用 `journalctl -u smartcar-dev` 查看。

本地可用非 root 用户运行 `sh build.sh "test-$(git rev-parse HEAD)" && bash testdata/upgrade.sh`，需本机 PostgreSQL 服务端及客户端工具。脚本使用临时集群和隔离安装路径，不访问已安装的服务。

### 维护模式

先在服务器执行 `sudo bash deploy/dual/install-maintenance.sh`。`deploy/dual/Caddyfile` 已包含维护规则；已有站点只需在正式域名块内、所有代理处理器之前加入 `import /etc/caddy/smartcar-maintenance.caddy main`，开发站同理，将 `main` 改为 `dev`。验证配置并重载一次 Caddy。文件开关不需要再次重载。

`sudo smartcar-maintenance on` 开启正式站维护，`status` 查看，`off` 解除。开发站在命令末尾加 `dev`。维护期间新请求返回 503，浏览器每 30 秒重试；回环地址上的 `smartcar probe` 不经过 Caddy。已建立的连接不会被开关强制中断。

正式自动升级使用独立的部署标记，成功或旧版本恢复就绪时清除，不影响手动维护。若恢复失败，修复并核实 `sudo smartcar probe` 及业务数据后，确认没有正在部署的任务，再执行 `sudo smartcar-maintenance end main`。已安装部署入口的服务器还需更新受信任的 `/usr/local/lib/smartcar/upgrade.sh`。

### 运维边界

- 当前采用单实例，SSE 广播和注册验证码在进程内。1000 连接测试在本机完成，公网限速、并发转码和实际机器的内存峰值需在目标环境验收。
- 3 Mbps 出口下多人播放建议使用 S3 兼容私有桶。现有自动化使用模拟服务，实际部署需用目标服务验证读写、签名播放和删除。邮件服务也需用自己的 SMTP 账号测试。
- 交接包不含业务库、本地视频、真实配置或管理员密码。接管已有环境时应单独移交数据库、APP_SECRET、视频目录及对象存储访问配置，避免把这些文件提交到 Git。

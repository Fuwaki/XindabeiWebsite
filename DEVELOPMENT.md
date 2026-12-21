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

## 常改的代码

| 需求 | 入口和约束 |
| --- | --- |
| 路由、授权、表单 | main.go 注册模块。internal/web 负责会话、权限和响应。写操作校验权限，使用 web.Fail 返回错误，保留原表单。 |
| 首页、公告、资料 | internal/race/catalog.go、internal/forum、internal/web/templates/races.html。FORUM_ENABLED 默认关闭，接口和管理项同时受限。 |
| 报名、队员、退队 | internal/race/race_signup.go。按实名与 QQ 匹配账号，同一用户每赛道一队。邮件通过 internal/outbox 入队。 |
| 提交与榜单 | internal/race/submissions.go、race_events.go 和 internal/web/static/race.js。信达杯按加减秒后的最快有效成绩上榜，普通赛按最新有效成绩上榜，变更须同步推送。 |
| 视频 | internal/video 处理上传、转码、存储与播放。后台 /admin/video 配置限制和存储。切换后既有成片仍从原位置读取。 |
| 数据库 | internal/schema/migrations。保留已发布 SQL 的编号、文件名和内容。新迁移按序追加，版本和校验和在启动时检查。 |

## 验收与发布

1. 运行 `go vet ./...` 和 `go test -count=1 ./...`。设置 TEST_DATABASE_URL 指向**独立测试库**，账号要能创建模式。未设置时涉及数据库的测试会跳过。每次测试创建独立随机模式并清理。
2. 浏览器回归还需要 Node、playwright-core 和匹配的浏览器。设置 TEST_BROWSER=msedge 后运行 `go test -run TestBrowserForms -count=1 .`。安装视频工具后会覆盖视频提交、跨页实时更新和分段读取。
3. 人工验收时创建一场开启无裁判模式和实时排行榜的比赛，确保提交时间覆盖当前时间。报名后上传短视频，连续提交两个不同成绩，普通赛确认第二次成绩覆盖首次。信达杯确认较慢成绩不会覆盖较快成绩，作废最快成绩后回退到下一条有效记录。另用无榜单查看权限的非队员账号确认无法观看。
4. 标准发布包面向 Linux x64。Windows 校园网单机运维参考 deploy/campus-windows/。更新 VERSION 后在 Linux 运行 `sh build.sh`。部署、升级、回退、SSE 压测和备份详见 [README.md](README.md)。如需重新交接，工作区提交到 main 后运行 `python3 tools/handoff.py`（Python 3.10+）。

### 运维边界

- 当前采用单实例，SSE 广播和注册验证码在进程内。1000 连接测试在本机完成，公网限速、并发转码和实际机器的内存峰值需在目标环境验收。
- 3 Mbps 出口下多人播放建议使用 S3 兼容私有桶。现有自动化使用模拟服务，实际部署需用目标服务验证读写、签名播放和删除。邮件服务也需用自己的 SMTP 账号测试。
- 交接包不含业务库、本地视频、真实配置或管理员密码。接管已有环境时应单独移交数据库、APP_SECRET、视频目录及对象存储访问配置，避免把这些文件提交到 Git。

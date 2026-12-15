# 信息学院创新中心论坛

湖南科技大学信息学院校内智能车竞赛交流平台。Go 程序内嵌前端和建表脚本，运行只需一个进程、已有的 PostgreSQL 和 Caddy。无需 Node、容器、Redis 或独立文件服务。所有时间按北京时间填写和显示。

## Linux 首次部署

需要带 systemd 的 Linux、PostgreSQL 13 或更高版本（建议 17 或更新的受支持版本）及 Caddy 2。发布目标为 Linux x64（x86_64）。服务器无需安装 Go。

先创建一个专用的数据库登录角色和空模式。示例在已有数据库 smartcar 内用 psql 执行，角色仅需连接该库和拥有这个模式的权限。

```sql
CREATE ROLE smartcar LOGIN;
\password smartcar
GRANT CONNECT ON DATABASE smartcar TO smartcar;
CREATE SCHEMA smartcar AUTHORIZATION smartcar;
```

将压缩包上传至服务器上的空目录，在该目录运行以下命令。

```sh
tar -xzf smartcar-linux-x64.tar.gz
sudo sh install.sh
sudoedit /etc/smartcar/config.env
sudo /usr/local/bin/smartcar admin init
sudo systemctl enable --now smartcar
```

编辑配置时，改好前两项即可。采用每行一个 `KEY=value`，无需引号或 export。

| 配置 | 用途 |
| --- | --- |
| DATABASE_URL | 例如 `postgres://smartcar:CHANGE_ME@127.0.0.1:5432/smartcar?sslmode=disable&search_path=smartcar`。用户名和密码内的特殊字符须做 URL 编码。示例仅用于同机数据库，远程数据库请配置可信 CA 和 `sslmode=verify-full`。指定自己创建的模式。 |
| ORIGIN | 填写完整公网来源，例如 `https://car.example.edu.cn`。如有非标准端口一并填写，无路径。 |
| LISTEN | 默认 `127.0.0.1:8090`，只允许监听回环地址。 |
| APP_SECRET | 安装脚本生成 32 字节随机密钥。用于保护 SMTP 密码和表单，请与数据库分开备份。重装时保留。 |

`admin init` 会在指定模式内建表，生成唯一的最高管理员，并只在终端输出一次临时密码。使用账号 **admin** 在 24 小时内登录，补全管理员资料，输入新密码和确认新密码，然后重新登录。该账号保留 admin 作为登录学号。请在公开网站前初始化。重复执行不会覆盖已有管理员。配置文件由 root 保管，权限 0600，systemd 从文件传入环境变量，服务进程使用动态低权限用户。

### Caddy 和验收

把随包的 Caddyfile 站点块合入现有配置，替换站点域名，保留其他站点。如更改 LISTEN，同步修改两处上游。静态文件和动态页面使用同一端口，榜单事件流单独转发，其他请求启用压缩。不要对 HTML、图片鉴权路径或 SSE 使用公共缓存。参见 [Caddy 反向代理文档](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy)。

```sh
sudo caddy validate --config /etc/caddy/Caddyfile
sudo systemctl reload caddy
curl -i http://127.0.0.1:8090/healthz
sudo systemctl status smartcar --no-pager
```

健康检查返回 204 表示 HTTP 进程存活。再通过域名访问首页以验证数据库读取，登录后进入「管理 → 邮件服务」。填入 SMTP 地址、发信邮箱、账号和授权码，支持 TLS 或 STARTTLS、PLAIN 认证。先打开发信，发送测试邮件，核实收到后再勾选注册邮箱验证。启用前已注册的用户可在个人资料中补验证。邮件验证码 10 分钟有效，最多尝试 5 次，重启后须重新申请。

### 重置密码

```sh
sudo /usr/local/bin/smartcar admin reset
sudo /usr/local/bin/smartcar admin reset 2026000001
```

第一行重置最高管理员，第二行按学号重置指定账号。两条命令独立使用。旧会话同时失效，新临时密码有效期为 24 小时，不会重新启用已停用的账号。无需开放公网管理接口。密码采用 bcrypt 单向哈希。

首次登录及命令行重置后，临时密码只在登录时输入。设置密码页面要求新密码和确认新密码。普通用户主动修改密码时仍需验证当前密码。表单提交失败会在当前页面提示。首次设置管理员资料时，浏览器在当前标签页内保存姓名、邮箱、QQ、手机号、班级和年级草稿，30 分钟内可恢复，不存储密码。离开设置流程后清理。

## 升级与回退

先备份数据库和 /etc/smartcar/config.env，确认备份可还原。将可信的新包放在空目录后运行以下两行。以下示例使用固定名称的包，带版本号的包按实际文件名解压。

```sh
tar -xzf smartcar-linux-x64.tar.gz
sudo sh install.sh update
```

- 安装脚本验证包内 SHA-256 校验和与版本号，使用现有配置在事务中试跑数据库迁移并回滚。校验和用于发现传输损坏，发布来源须另外确认。
- 预检通过后将旧程序、服务文件保存到 `/var/lib/smartcar-release/last-good`，在目标文件系统内替换文件并重启服务。更新保留数据库、密钥、管理员与 Caddy 配置。请通过 systemd drop-in 定制服务，随包的主服务文件会替换原文件。
- 重启后检查新版本及数据库就绪状态，失败时自动恢复旧程序和服务文件。相同包再次安装会保留上一个回退点。首次从无版本号的旧包升级时，旧版回退验证使用 /healthz。
- 单进程重启有短暂中断，进行中的请求可能失败，榜单连接会尝试重连，内存中的验证码需要重新申请。尽量避开集中报名或录分时段。
- 如需主动回退，在本次发布包的解压目录执行 `sudo sh install.sh rollback`。保留最近一版程序及服务文件。已提交的数据库迁移和新写入的业务数据不会被删除。迁移须对上一版本保持向后兼容。特殊情况下需要回退数据时，应先保存新写入数据，再按备份恢复方案处理。

```sh
/usr/local/bin/smartcar version
sudo /usr/local/bin/smartcar check
sudo /usr/local/bin/smartcar probe
sudo journalctl -u smartcar -n 100 --no-pager
```

`check` 校验配置并在数据库事务内试跑迁移，`probe` 检查回环地址的 /readyz 和服务版本。修改配置后执行 `sudo systemctl restart smartcar`。若部署进程被强制终止，先确认没有其他部署任务，再检查 `/var/lib/smartcar-release/lock` 目录、日志及当前版本。数据库包含个人信息、图片和待发邮件，备份应限制访问并定期验证还原。

## 使用和权限

- 首页是技术交流，另有教程资料、校赛报名。访客可看公开帖子和比赛列表。查看实名榜单、发布、互动和报名须登录。用户可通过学号或邮箱登录，年级为入学年份后两位。手机仅校验格式，QQ 不用于第三方登录。验证码、蜜罐、频率控制用于减少批量注册。学校共用出口可能触发每 IP 每小时 40 次成功注册的限制，可在 internal/accounts/auth.go 中调整。
- 「管理 → 用户与权限」按账号设置跟随默认、允许或禁止。只有最高管理员可设置全站普通权限默认值、分配管理员角色和管理权限。管理员角色本身不自动取得管理能力，降职时请一并撤销单独授予的管理权限。授权普通用户的管理员只能调整无管理权限的普通账号的日常权限，不能修改自己、管理员或带管理权限的用户。用户资料管理、授权、日志、邮箱分别授权。管理操作有日志。公开内容退出后仍可浏览。
- 每个版块可分别控制浏览、发帖、评论、点赞、配图、审核、置顶和删除。版主可授予审核、置顶，版块管理员再授予删除。每版最多 10 个置顶主题。作者用昵称显示，可在个人页修改。主题和回复命中敏感词后先进入待审核，审核通过才公开。词表可在后台调整，默认词表仅作起点，不识别图片语义。
- 仅在发帖时接收 JPEG 或 PNG，每帖最多 3 张，单张最多 3 MiB、800 万像素、长边 6000 像素。支持的浏览器先缩图，服务器解码再编码成最长 1920 像素的 JPEG，按需生成缩略图。每人每日限 8 MiB，存量限 64 MiB，全站限 8 GiB，以上为编码后的图片数据量。图片随帖存入 PostgreSQL，删帖级联清理。需预留数据库索引、备份和日志空间。
- 比赛设置、报名管理、录成绩三项独立授权。创建时可设 1–30 个赛道、每队 1–30 人、至多 12 个每人必填的附加字段。成绩单位及升降序按赛道设置，可录入最多三位小数，同分并列。创建后可改标题、说明、时间和榜单开关，赛道、人数及字段固定。
- 队员 1 为当前用户。每名成员的实名和 QQ 必须对应同一个可报名账号，其余字段为队长填报。每人每赛道限一队，可跨赛道。成功后每人均能在「我的报名」中查看并申请退出。报名管理员在对应赛道报名表中批准或驳回。批准队长退出或剩余人数不足下限会解散整队并清除成绩。邮件通知与报名同一事务入队，未配置发信时暂存，发信失败退避重试，24 次后可从后台手动重试。
- 实名榜单仅展示队名、成员姓名、成绩和排名。SSE 增量推送，25 秒心跳检查版本和会话权限。断线自动重连，版本不符时重新加载。单进程最多 1600 条连接、每账号 8 条。按单实例部署，广播和验证码在进程内。

## 性能和测试

服务文件配置 GOMAXPROCS=2、GOMEMLIMIT=172MiB、MemoryHigh=230M、MemoryMax=280M。最后一项约 294 MB，在启用对应 cgroup 内存控制的系统中限制应用服务。PostgreSQL、Caddy、系统开销另计。超限可能触发服务重启，应观察实际峰值。

```sh
systemctl show smartcar -p MemoryCurrent -p MemoryPeak -p MemoryMax
```

本机测试用 PostgreSQL 17、3 万账号、3 万帖子、100 支单人队伍，32 路并发建立 1000 个独立登录的 SSE 连接，经过一次心跳再录入一条成绩。首版在 WSL Ubuntu 22.04 x64 上，回环测试一次建连总耗时 403 ms，全部收到本次成绩耗时 36 ms。含模拟客户端的 Go 测试进程在 /proc 采样到的峰值常驻内存为 103052 KiB（约 101 MiB），不含数据库和 Caddy。1.1.0 版在 Windows 本机重测，1000 个连接接收单次成绩更新约 23 ms。该版本样本首页 HTML 与静态资源按文件 gzip 约 6.5 KB，榜单约 8.3 KB，不含请求头、图片和 TLS 开销。

3 Mbps 出口理论为 375 KB/s，1000 人同时冷加载 8.3 KB 的榜单仅传输内容就至少需要约 22 秒。保持长连接后，单次成绩更新仅传队伍 ID 和成绩，仍需计入每条连接的网络开销。建议赛前提前开放榜单，避免集中刷新。上述实验未复现公网、手机、限速、完整反向代理与生产服务器负载，无法保证集中冷启动或所有页面 1 秒内加载。

### 源码构建和开发

使用 go.mod 指定版本的 Go 或更新版本。更新 VERSION 后在 Linux 执行 `sh build.sh`，dist 中会生成带版本号及固定名称的 Linux x64 压缩包。也可以用 `sh build.sh 1.1.1` 指定本次版本。直接运行可用 `go build -o smartcar .`。本地配置可复制 config.env.example 到仓库外的私有文件，运行 `./smartcar keygen` 生成密钥并填入，ORIGIN 可用 `http://127.0.0.1:8090`。通过 SMARTCAR_CONFIG 指定配置文件路径，已设置的环境变量优先。

```sh
go vet ./...
go test ./...
# 使用独立测试库，测试账号须有建模式权限。每个测试会创建并清理独立随机模式。
export TEST_DATABASE_URL='postgres://tester:CHANGE_ME@127.0.0.1:5432/test?sslmode=disable'
go test -count=1 -v ./...
ulimit -n 8192
GOMAXPROCS=2 GOMEMLIMIT=172MiB TEST_RACE_LOAD=1 go test -run TestRaceSSELoad -count=1 -v .
```

未设置 TEST_DATABASE_URL 时数据库集成测试自动跳过。SSE 压测使用进程内 HTTP 测试服务，不向外部站点发送流量。

## 开发结构

整个程序保持一个进程。根目录的 main.go 负责启动和注册业务路由，cli.go 负责服务器本地管理。主要模块如下。

| 目录 | 职责 |
| --- | --- |
| internal/web | 请求上下文、会话、权限清单、CSRF、限流、模板、静态资源和表单反馈 |
| internal/accounts | 注册、密码、资料校验、验证码、SMTP 配置及发送任务 |
| internal/admin | 账号管理、授权及操作日志 |
| internal/forum | 版块、发帖、互动、审核及图片处理 |
| internal/race | 赛事、队伍、成绩、排行榜及 SSE 广播 |
| internal/outbox | 使用调用者的数据库事务写入通知，报名回滚时通知随之取消 |
| internal/schema | 按版本执行 SQL、记录文件名及校验和、预检和事务锁 |
| internal/testkit | PostgreSQL 隔离测试环境 |

### 扩展一个功能

1. 在 internal 下新增业务包，按 `func Register(app *web.App, mux *http.ServeMux)` 挂载路由，在 main.go 的 routes 中注册。跨模块交互优先抽取小型公共服务，例如 outbox。数据库连接和请求上下文复用已有设施。
2. 在 internal/web/permissions.go 登记权限并在服务端校验。Default 为 true 的条目属于普通授权范围，为 false 的条目属于管理范围。新增权限只写入缺失的默认记录，不覆盖后台设置。
3. 将模板和脚本放入 internal/web/templates 和 internal/web/static。静态资源使用 asset 按内容指纹缓存。POST 表单使用 csrf 模板，错误调用 web.Fail，成功跳转使用 http.Redirect 和 303。公共脚本会在错误时保留表单并弹窗，重定向通过 X-Next 完成。
4. 在 internal/schema/migrations 新增连续编号的 SQL 文件，例如 `0005_example.sql`。只追加文件，已发布的文件禁止改名、删除或修改。迁移使用同一事务，避免非事务语句及不可回滚的外部副作用。先新增表或可空字段，新旧代码并行兼容，等回退窗口结束后再单独清理旧结构。
5. 添加模块测试及涉及真实 HTTP 路由的集成测试。发布前检查 `go vet ./...`、PostgreSQL 集成测试和升级回退。测试代码不进入生产程序。

可选浏览器回归测试需要开发机上的 Node、playwright-core 和浏览器。设置 TEST_DATABASE_URL 后运行 `TEST_BROWSER=msedge go test -run TestBrowserForms -count=1 .`。testdata/deploy.sh 可在非 root 的 Linux 环境演练升级，需要 OLD_BIN 指向旧版程序的绝对路径，TEST_DATABASE_URL 指向专用测试库。仅在临时目录模拟 systemctl，实际执行新旧二进制和数据库迁移。

"""Create a developer ZIP from a clean main branch, without local state."""

import re
import subprocess
import tempfile
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile


ROOT = Path(__file__).resolve().parent.parent


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT).decode("utf-8").strip()


def main():
    if git("branch", "--show-current") != "main" or git("status", "--porcelain"):
        raise SystemExit("请先在 main 分支提交待交接的更改。")
    revision = git("rev-parse", "HEAD")
    version = git("show", "HEAD:VERSION")
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+(?:-[A-Za-z0-9.-]+)?", version):
        raise SystemExit("请检查 VERSION。")
    prefix = f"smartcar-{version}/"
    dist = ROOT / "dist"
    dist.mkdir(exist_ok=True)
    target = dist / f"smartcar-dev-{version}-{revision[:7]}.zip"
    with tempfile.TemporaryDirectory(dir=dist) as tmp:
        stage = Path(tmp)
        snapshot = stage / "snapshot.zip"
        bundle = stage / "main.bundle"
        vendor = stage / "vendor"
        git("archive", "--format=zip", "-o", snapshot, revision)
        git("bundle", "create", bundle, "refs/heads/main")
        subprocess.run(["go", "mod", "vendor", "-o", vendor], cwd=ROOT, check=True)
        if git("rev-parse", "main") != revision or git("status", "--porcelain"):
            raise SystemExit("打包时项目发生变动，请检查后重试。")
        output = stage / "handoff.zip"
        with ZipFile(output, "w", ZIP_DEFLATED, compresslevel=9) as archive:
            archive.writestr(prefix + "START-HERE.md", f"""# 信息学院智能车竞赛系统 {version}

交接版本为 main 分支的 `{revision}`。

1. 先读 [本届维护交接](source/维护交接.md)。直接浏览 [源码](source/) 或阅读 [开发交接说明](source/DEVELOPMENT.md)。
2. 继续开发建议在此目录运行 `git clone -b main main.bundle work`，然后进入 work。Git 历史已随包提供，无需连接原电脑。source 和 work 择一使用。
3. [部署说明](source/README.md) 包含数据库、视频、邮件、Caddy 和 systemd 配置。包内仅提供配置样例。

## 离线构建

已安装 Go 1.27.4 时，可把 offline/vendor 复制到所选项目根目录，与 go.mod 同级。下面以 work 为例。

Linux 使用 `cp -R offline/vendor work/`，PowerShell 使用 `Copy-Item -Recurse offline/vendor work/`。进入 work 运行 `go build -mod=vendor .`。这份依赖对应本次提交，修改 go.mod 后应重新生成。vendor 可留在本地，无需随代码提交。

Go 工具链、PostgreSQL、视频工具与可选浏览器测试环境需自行安装。
""")
            archive.write(bundle, prefix + "main.bundle")
            with ZipFile(snapshot) as src:
                for item in src.infolist():
                    if not item.is_dir():
                        archive.writestr(prefix + "source/" + item.filename, src.read(item))
            for file in sorted(vendor.rglob("*")):
                if file.is_file():
                    archive.write(file, prefix + "offline/" + file.relative_to(stage).as_posix())
        output.replace(target)
    print(target)


if __name__ == "__main__":
    main()

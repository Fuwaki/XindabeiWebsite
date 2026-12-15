#!/bin/sh
set -eu
cd "$(dirname "$0")"
if [ "$(id -u)" != 0 ]; then echo "请使用 sudo sh install.sh" >&2; exit 1; fi
if [ "$(uname -m)" != x86_64 ]; then echo "发布包仅支持 Linux x64" >&2; exit 1; fi
bin=./smartcar-linux-x64
if [ ! -f "$bin" ]; then echo "未找到 $bin，请使用发布包或执行构建脚本" >&2; exit 1; fi
install -d -m 0755 /usr/local/bin
install -d -m 0700 /etc/smartcar
install -m 0755 "$bin" /usr/local/bin/smartcar.new
mv -f /usr/local/bin/smartcar.new /usr/local/bin/smartcar
install -m 0644 smartcar.service /etc/systemd/system/smartcar.service
if [ ! -f /etc/smartcar/config.env ]; then
  umask 077
  key=$(/usr/local/bin/smartcar keygen)
  sed "s/GENERATE_ON_INSTALL/$key/" config.env.example > /etc/smartcar/config.env
fi
chmod 0600 /etc/smartcar/config.env
systemctl daemon-reload
echo "请编辑 /etc/smartcar/config.env"
echo "首次安装运行 sudo /usr/local/bin/smartcar admin init"
echo "启动服务运行 sudo systemctl enable --now smartcar，升级后运行 sudo systemctl restart smartcar"

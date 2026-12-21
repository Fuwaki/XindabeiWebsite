"""Render a Caddyfile for the school's private HTTPS endpoint."""

import ipaddress
import re
import sys


def render(domain, address, *cidrs):
    if len(domain) > 253 or not re.fullmatch(
        r"(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}", domain
    ):
        raise ValueError("请填入学校分配的域名")
    bind = ipaddress.ip_address(address)
    if bind.is_unspecified or bind.is_multicast or "%" in address:
        raise ValueError("请指定虚拟机的校内网卡地址")
    if not cidrs:
        raise ValueError("请提供学校核准的来源网段")
    sources = ["127.0.0.1"]
    for value in cidrs:
        net = ipaddress.ip_network(value, strict=True)
        if net.version != bind.version or net.is_multicast or "%" in value:
            raise ValueError("请使用与监听地址相同协议族的校内来源网段")
        if net.prefixlen < (8 if net.version == 4 else 16):
            raise ValueError("来源网段过宽，请确认学校核准的具体网段")
        sources.append(str(net))
    return f"""{{
    auto_https off
    servers {{
        protocols h1 h2
    }}
}}

https://{domain}:443 {{
    bind {' '.join(dict.fromkeys(['127.0.0.1', str(bind)]))}
    tls /etc/caddy/smartcar/fullchain.pem /etc/caddy/smartcar/privkey.pem
    @campus remote_ip {' '.join(sources)}
    handle @campus {{
        @stream path /tracks/*/events
        handle @stream {{
            reverse_proxy 127.0.0.1:8090
        }}
        handle {{
            encode zstd gzip
            reverse_proxy 127.0.0.1:8090
        }}
    }}
    handle {{
        respond 403
    }}
}}"""


if __name__ == "__main__":
    if len(sys.argv) < 4:
        sys.exit("用法 campus.py 域名 虚拟机校内IP 获批来源网段 [更多网段...]")
    try:
        print(render(*sys.argv[1:]))
    except ValueError as error:
        sys.exit(str(error))

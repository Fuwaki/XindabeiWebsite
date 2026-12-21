"""Generate a restricted Caddy configuration. Make a QR only after HTTPS works."""
from pathlib import Path
import argparse, ipaddress, re, sys, socket, ssl, http.client
root=Path(__file__).resolve().parent
sys.path.insert(0,str(root.parents[1]/'.local/feishu-check/qr-tools'))
def prepare(name,addr,ranges):
    name=name.lower()
    if not re.fullmatch(r'(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+hnust\.edu\.cn|race-example(?:-[a-z0-9]{1,12})?\.duckdns\.org',name):
        raise ValueError('请输入校内子域名或信达杯授权域名')
    ip=ipaddress.IPv4Address(addr)
    valid=[ipaddress.ip_network(x) for x in ['192.168.0.0/16','172.16.0.0/12','10.0.0.0/8']]
    networks=[ipaddress.IPv4Network(r) for r in ranges]
    if not networks or not any(ip in net for net in valid) or not all(any(n.subnet_of(v) for v in valid) for n in networks):
        raise ValueError('需填写校方确认的内网服务器地址及来源网段')
    return """{
    admin off
    auto_https off
}
https://%s {
    bind %s
    tls campus-fullchain.pem campus-key.pem
    @campus remote_ip %s
    handle @campus {
        reverse_proxy 127.0.0.1:18091
    }
    respond 403
}
"""%(name,ip,' '.join(map(str,networks)))
def qr(url):
    import qrcode,zxingcpp
    im=qrcode.make(url,box_size=18,border=4).convert('RGB')
    if zxingcpp.read_barcode(im).text!=url:
        raise ValueError('二维码校验失败')
    return im
if __name__=='__main__':
    p=argparse.ArgumentParser()
    p.add_argument('domain')
    p.add_argument('ip')
    p.add_argument('networks',nargs='+')
    p.add_argument('--verify',action='store_true')
    a=p.parse_args()
    conf=prepare(a.domain,a.ip,a.networks)
    if not a.verify:
        (root/'Caddyfile').write_text(conf,encoding='utf8')
        print('配置已生成，尚未开站。')
    else:
        if set(socket.gethostbyname_ex(a.domain)[2])!={a.ip}:
            raise ValueError('校内解析与目标地址不符')
        conn=http.client.HTTPSConnection(a.domain,context=ssl.create_default_context(),timeout=6)
        for path,status in [('/readyz',204),('/',200),('/races',200),('/login',200),('/register',200)]:
            conn.request('GET',path)
            r=conn.getresponse()
            data=r.read()
            if r.status!=status or (path=='/readyz' and not r.getheader('X-Smartcar-Version')) or (path=='/' and '智能车'.encode() not in data):
                raise ValueError('校内站响应不符合预期')
            if path=='/races' and ('童派－信达杯'.encode() not in data or '报名中'.encode() not in data or not all(f'/tracks/{n}/signup'.encode() in data for n in (1,2,3))):
                raise ValueError('未找到正式比赛或三个组的报名入口')
        conn.close()
        qr('https://'+a.domain+'/races').save(root/'校内报名二维码.png')
        print('HTTPS 与二维码校验通过，仍需在学生手机验证。')

const site = document.getElementById('site');
const status = document.getElementById('browser-status');
const cookie = 'sc_browser=ok';
const scope = '; Path=/; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');

function check() {
  if (!isSecureContext) return '当前连接不安全，请从 HTTPS 地址访问。';
  if (!crypto.subtle || !globalThis.HTMLDialogElement?.prototype.showModal)
    return '请更新浏览器后再访问网站。';
  if (site) {
    document.getElementById('browser-check').remove();
    site.inert = site.hidden = false;
    return;
  }
  document.cookie = cookie + scope;
  if (!document.cookie.split('; ').includes(cookie)) return '请允许本站使用 Cookie 后重新检测。';
  location.reload();
}

const message = check();
if (message) {
  document.cookie = cookie + scope + '; Max-Age=0';
  site?.remove();
  status.textContent = message;
}

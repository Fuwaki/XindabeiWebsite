const site = document.getElementById('site');
const status = document.getElementById('browser-status');
const config = {codec:'avc1.64001f', width:1280, height:720, bitrate:1600000, framerate:25};
const cookie = 'sc_codec=avc1';
const scope = '; Path=/; SameSite=Lax' + (location.protocol === 'https:' ? '; Secure' : '');

// A browser may advertise H.264 while the device cannot actually start the codec.
// Round-trip a blank frame on entry; subsequent pages still check the live APIs.
async function probe() {
  let packet, decoderConfig, decoded = false;
  const error = err => console.error('H.264 编解码检测失败', err);
  const encoder = new VideoEncoder({
    output(chunk, meta) { packet = chunk; decoderConfig = meta.decoderConfig; },
    error
  });
  const decoder = new VideoDecoder({
    output(frame) { decoded = true; frame.close(); },
    error
  });
  try {
    encoder.configure(config);
    const canvas = new OffscreenCanvas(config.width, config.height);
    canvas.getContext('2d').fillRect(0, 0, config.width, config.height);
    const frame = new VideoFrame(canvas, {timestamp:0, duration:40000});
    try { encoder.encode(frame, {keyFrame:true}); } finally { frame.close(); }
    await encoder.flush();
    decoder.configure(decoderConfig);
    decoder.decode(packet);
    await decoder.flush();
    return decoded;
  } finally {
    if (encoder.state !== 'closed') encoder.close();
    if (decoder.state !== 'closed') decoder.close();
  }
}

async function check() {
  if (!isSecureContext) return '当前连接不安全，无法使用视频压缩。请从 HTTPS 地址访问。';
  if (!globalThis.VideoEncoder || !globalThis.VideoDecoder || !globalThis.VideoFrame ||
      !globalThis.AudioEncoder || !globalThis.AudioDecoder || !globalThis.OffscreenCanvas ||
      !crypto.subtle || !HTMLDialogElement.prototype.showModal ||
      !(await VideoEncoder.isConfigSupported(config)).supported ||
      !(await VideoDecoder.isConfigSupported({codec:config.codec})).supported) {
    return '当前浏览器不支持所需的视频压缩功能，无法进入网站。';
  }
  if (site) {
    document.getElementById('browser-check').remove();
    site.inert = site.hidden = false;
    return;
  }
  if (!await probe()) return '此设备无法完成 H.264 视频压缩，请更换浏览器或设备。';
  document.cookie = cookie + scope;
  if (!document.cookie.split('; ').includes(cookie)) return '请允许本站使用 Cookie 后重新检测。';
  location.reload();
}

status.textContent = '正在检测本机视频压缩能力…';
check().catch(() => '此设备无法完成 H.264 视频压缩，请更换浏览器或设备。').then(message => {
  if (!message) return;
  document.cookie = cookie + scope + '; Max-Age=0';
  site?.remove();
  status.textContent = message;
});

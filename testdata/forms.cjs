const {chromium}=require('playwright-core');
const assert=require('node:assert/strict');
const fs=require('node:fs');
(async()=>{
 const addr=process.argv.at(-1);
 const password=fs.readFileSync(0,'utf8');
 const browser=await chromium.launch({channel:process.env.TEST_BROWSER,
  args:['--no-proxy-server','--host-resolver-rules=MAP contest.invalid 127.0.0.1']});
 try{
  // The fallback still requires a secure context.
  const insecure=await browser.newPage();
  await insecure.goto(`http://contest.invalid:${new URL(addr).port}/register`);
  await insecure.getByText('当前连接不安全',{exact:false}).waitFor({timeout:5000});
  assert.equal(await insecure.locator('form').count(),0);
  await insecure.close();
  const disabled=await browser.newPage({javaScriptEnabled:false});
  await disabled.goto(addr+'/login');
  assert.match(await disabled.innerText('body'),/启用 JavaScript/);
  assert.equal(await disabled.locator('form').count(),0);
  await disabled.close();
  const context=await browser.newContext({viewport:{width:375,height:812}});
  const page=await context.newPage();
  const cdn='https://cdn.jsdelivr.net/npm/@ffmpeg/core';
  const single=cdn+'@0.12.10/dist/umd/ffmpeg-core.';
  const multi=cdn+'-mt@0.12.10/dist/umd/ffmpeg-core.';
  const downloads=[];
  context.on('request',req=>{
   if(req.url().startsWith(cdn))downloads.push(req.url());
  });
  page.setDefaultTimeout(4500);
  const errors=[];
  page.on('pageerror',err=>errors.push(err.message));
  const fill=async fields=>{
   for(const [k,v] of Object.entries(fields))await page.fill('main [name='+k+']',v);
  };
  const submit=()=>page.locator('main button.primary').last().click();
  const error=async text=>{
   await page.waitForSelector('dialog[open]');
   assert.ok((await page.innerText('#feedback-text')).includes(text));
   await page.click('dialog button');
   await page.waitForSelector('dialog[open]',{state:'hidden'});
  };
  await page.goto(addr+'/login');
  await fill({login:'admin',password:'incorrect'});
  await submit();await error('账号或密码');
  await fill({password});await submit();await page.waitForURL(addr+'/account');
  await page.waitForSelector('main [name=confirm]');
  assert.deepEqual(await page.locator('main input:not([type=hidden]), main select, main textarea')
   .evaluateAll(fields=>fields.map(el=>[el.name,el.type])),[['password','password'],['confirm','password']]);
  if(process.env.TEST_SCREENSHOTS)await page.screenshot({path:'.local/temporary-password.png',fullPage:true});
  await fill({confirm:'not-the-same',password});
  await submit();await error('两次输入');
  const next='updated-test-password';
  await fill({confirm:password,password});await submit();await error('新密码不能与临时密码相同');
  await fill({password:next,confirm:next});await submit();await page.waitForURL(addr+'/login');
  await fill({login:'admin',password:next});await submit();await page.waitForURL(addr+'/');
  const accountLink=page.locator('header a[href="/account"]');
  assert.equal(await accountLink.innerText(),'个人资料');
  assert.ok(await accountLink.evaluate(el=>el.scrollWidth<=el.clientWidth),'mobile header cuts off the account link');
  await accountLink.click();
  await page.getByText('修改个人信息',{exact:true}).click();
  await fill({name:'站务员'});
  await page.getByRole('button',{name:'保存个人信息'}).click();
  await accountLink.filter({hasText:'站务员'}).waitFor();
  await page.goto(addr+'/races/new');
  await page.click('#race-add');
  await fill({title:'测试比赛',start:'2026-06-01T08:00',end:'2026-05-01T08:00'});
  await page.locator('input[name=track]').first().fill('甲');
  await page.locator('input[name=track]').last().fill('乙');
  await submit();await error('报名时间');
  assert.equal(await page.locator('input[name=track]').last().inputValue(),'乙');
  await page.goto(addr+'/docs/new?announcement=1');
  await fill({title:'关于信达杯智能车竞赛报名的通知',body:'保留表单内容'});
  await submit();await page.waitForURL(/\/docs\/p\/\d+/);
  await page.goto(addr+'/');
  assert.deepEqual(await page.locator('.mainnav a').allTextContents(),['竞赛报名','成绩提交','排行榜']);
  await page.waitForSelector('a.bulletin-row');
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
  if(process.env.TEST_SCREENSHOTS){
   await page.screenshot({path:'.local/mobile.png',fullPage:true});
   await page.setViewportSize({width:1290,height:730});
   await page.screenshot({path:'.local/home.png'});
   await page.setViewportSize({width:375,height:812});
  }
  if(process.argv.length===4){
   const captain=await browser.newPage({viewport:{width:375,height:812}});
   await captain.goto(addr+'/login');
   await captain.fill('main [name=login]','025-b1');
   await captain.fill('main [name=password]',password);
   await captain.click('main button.primary');
   await captain.waitForURL(addr+'/');
   await captain.goto(addr+'/account');
   await captain.getByText('修改个人信息',{exact:true}).click();
   const profile=captain.locator('form:has(input[value="profile"])');
   assert.equal(await profile.locator('[name=phone]').inputValue(),'13800000001');
   await profile.locator('[name=name]').fill('李明');
   await profile.locator('[name=phone]').fill('13900000001');
   await profile.locator('[name=qq]').fill('120002');
   await profile.getByRole('button',{name:'保存个人信息'}).click();
   await captain.waitForSelector('dialog[open]');
   assert.match(await captain.innerText('#feedback-text'),/QQ/);
   await captain.click('dialog button');
   await profile.locator('[name=qq]').fill('120001');
   if(process.env.TEST_SCREENSHOTS){
    await profile.evaluate(el=>el.scrollIntoView({block:'center'}));
    await captain.screenshot({path:'.local/profile-edit.png'});
   }
   await profile.getByRole('button',{name:'保存个人信息'}).click();
   await captain.locator('header a[href="/account"]').filter({hasText:'李明'}).waitFor();
   await captain.reload();
   assert.match(await captain.innerText('main'),/13900000001/);
   await captain.goto(addr+'/tracks/2/signup');
   await captain.waitForSelector('main [name=student_id1]');
   assert.equal(await captain.inputValue('[name=student_id1]'),'025-b1');
   assert.ok(!await captain.isEditable('[name=student_id1]'));
   assert.doesNotMatch(await captain.innerText('main'),/QQ/);
   await captain.fill('[name=team]','学号报名队');
   await captain.fill('[name=name2]','队员2');
   await captain.fill('[name=student_id2]','025-B2');
   if(process.env.TEST_SCREENSHOTS)await captain.screenshot({path:'.local/signup.png',fullPage:true});
   await captain.click('main button.primary');
   await captain.waitForURL(addr+'/races');
   await captain.waitForSelector('main :text-is("学号报名队")');
   assert.doesNotMatch(await captain.innerText('main'),/申请退出/);
   await captain.goto(addr+'/tracks/2/board');
   await captain.waitForSelector('#live:text("实时更新中")');
   await captain.waitForSelector('#race-empty:visible');
   assert.equal(await captain.locator('#race-board tbody tr').count(),0);
   await page.goto(addr+'/tracks/2/score');
   const saveScore=async value=>{
    await page.fill('input[name=score]',value);
    await Promise.all([page.waitForNavigation(),submit()]);
   };
   await saveScore('0');
   const ranked=captain.locator('#race-board tbody tr');
   await ranked.first().waitFor({timeout:5000});
   assert.deepEqual(await ranked.locator('td').allTextContents(),['1','学号报名队','李明、队员2','0']);
   await saveScore('');
   await captain.waitForSelector('#race-empty:visible',{timeout:5000});
   assert.equal(await ranked.count(),0);
   if(process.env.TEST_SCREENSHOTS)await captain.screenshot({path:'.local/board-empty.png',fullPage:true});
   await saveScore('12.3');
   await ranked.first().waitFor({timeout:5000});
   await page.goto(addr+'/tracks/2/entries');
   await page.waitForSelector('main tbody tr');
   assert.match(await page.innerText('main table'),/025-b2/);
   if(process.env.TEST_SCREENSHOTS)await page.screenshot({path:'.local/entries.png',fullPage:true});
   const confirmAction=async name=>{
    page.once('dialog',dialog=>dialog.accept());
    await Promise.all([page.waitForNavigation(),page.getByRole('button',{name}).click()]);
   };
   await confirmAction('移除队员');
   await captain.waitForSelector('#race-board td:text-is("李明")',{timeout:5000});
   assert.deepEqual(await ranked.locator('td').allTextContents(),['1','学号报名队','李明','12.3']);
   await confirmAction('解散队伍');
   await captain.waitForSelector('#race-empty:visible',{timeout:5000});
   assert.equal(await ranked.count(),0);
   const board=captain;
   await board.goto(addr+'/tracks/1/board');
   await board.waitForSelector('#live:text("实时更新中")');
   await page.goto(addr+'/tracks/1/submit');
   await fill({score:'17.321'});
   const consent=page.locator('input[name=consent]');
   assert.ok(!await consent.isChecked());
   await consent.check();
   const pick=page.locator('[data-video] input[type=file]');
   const note=page.locator('[data-video] [role=status]');
   const starts=[],parts=[];
   let interrupted=false;
   page.on('request',req=>{
    if(req.url()===addr+'/videos/1/begin')starts.push(new URLSearchParams(req.postData()));
   });
   await pick.setInputFiles({name:'bad.mp4',mimeType:'video/mp4',buffer:Buffer.from('broken video')});
   await page.waitForSelector('[data-video] [role=status]:not([aria-busy])');
   assert.match(await note.innerText(),/压缩失败|无法解码/);
   const black=process.argv[2]+'.black.mp4';
   require('node:child_process').execFileSync('ffmpeg',['-v','error','-f','lavfi','-i','color=black:s=320x180:d=1',
    '-f','lavfi','-i','sine=duration=1','-threads','1','-c:v','libx264','-c:a','aac',black]);
   await pick.setInputFiles(black);
   await page.waitForSelector('[data-video] [role=status]:not([aria-busy])',{timeout:15000});
   assert.match(await note.innerText(),/全黑，未上传/);
   if(process.env.TEST_SCREENSHOTS)await page.screenshot({path:'.local/black-video.png',fullPage:true});
   assert.equal(starts.length,0);
   assert.ok(await page.locator('main button[type=submit]').isDisabled());
   // Drop the second slice. Retry must send exactly the missing suffix.
   await page.route('**/videos/1/chunk',async route=>{
    const req=route.request();
    if(parts.length===1&&!interrupted){
     interrupted=true;
     return route.abort('connectionreset');
    }
    parts.push({offset:Number(req.headers()['upload-offset']),bytes:req.postDataBuffer()});
    await route.continue();
   });
   await pick.setInputFiles(process.argv[2]);
   await page.waitForSelector('[data-video] [role=status]:not([aria-busy])',{timeout:20000});
   assert.ok(interrupted,await note.innerText());
   await page.getByRole('button',{name:'重试'}).click();
   await page.waitForSelector('[data-video] [role=status]:not([aria-busy])',{timeout:15000});
   assert.ok(await page.locator('main button[type=submit]').isEnabled(),await note.innerText());
   assert.equal(starts.length,2);
   assert.equal(starts[0].get('fingerprint'),starts[1].get('fingerprint'));
   let offset=0;
   for(const part of parts){assert.equal(part.offset,offset);offset+=part.bytes.length}
   assert.equal(offset,Number(starts[0].get('size')));
   const original=fs.statSync(process.argv[2]).size;
   assert.ok(offset<original/2,`original ${original}, uploaded ${offset}`);
   const uploaded=process.argv[2]+'.uploaded.mp4';
   fs.writeFileSync(uploaded,Buffer.concat(parts.map(part=>part.bytes)));
   const {streams}=JSON.parse(require('node:child_process').execFileSync('ffprobe',
    ['-v','error','-show_streams','-of','json',uploaded]));
   const video=streams.find(s=>s.codec_type==='video');
   assert.equal(video.codec_name,'h264');
   assert.equal(video.width,1280);
   assert.equal(video.height,720);
   assert.ok(Math.abs(Number(video.duration)-4)<0.12);
   assert.ok(streams.some(s=>s.codec_type==='audio'));
   console.log(`Browser compressed ${original} -> ${offset} bytes, ${video.width}x${video.height}, ${video.duration}s, ${video.avg_frame_rate} fps; resumed at ${parts[1].offset}`);
   if(process.env.TEST_SCREENSHOTS)await page.screenshot({path:'.local/compressed.png',fullPage:true});
   await submit();
   await page.locator('main strong').filter({hasText:/^17\.321 秒$/}).waitFor();
   const link=board.locator('#race-board a');
   await board.locator('#race-board').filter({hasText:'17.321'}).waitFor({timeout:5000});
   assert.equal(await link.count(),0);
   await page.goto(addr+'/races/1/edit');
   const visibility=page.getByRole('checkbox',{name:'公开比赛视频'});
   assert.ok(!await visibility.isChecked());
   await visibility.check();
   if(process.env.TEST_SCREENSHOTS)await page.screenshot({path:'.local/public-videos.png',fullPage:true});
   await submit();
   await page.waitForURL(addr+'/races');
   await link.waitFor({timeout:5000});
   await board.waitForSelector('#live:text("实时更新中")');
   assert.match(await board.innerText('#race-board'),/追风队/);
   assert.ok((await board.innerText('#race-board')).includes('17.321'));
   const response=await board.request.get(addr+await link.getAttribute('href'),{headers:{Range:'bytes=0-31'}});
   assert.equal(response.status(),206);
   assert.equal((await response.body()).length,32);
   const videoURL=response.url();
   await page.goto(addr+'/tracks/1/score');
   if(process.env.TEST_SCREENSHOTS)await page.screenshot({path:'.local/score-delete.png',fullPage:true});
   page.once('dialog',dialog=>dialog.dismiss());
   await page.getByRole('button',{name:/删除/}).click();
   assert.ok(await link.isVisible());
   await confirmAction(/删除/);
   await board.waitForSelector('#race-empty:visible',{timeout:5000});
   assert.equal((await board.request.get(videoURL)).status(),404);
   await page.goto(addr+'/tracks/1/submit');
   assert.match(await page.innerText('main'),/已提交 0 \//);
   assert.doesNotMatch(await page.innerText('main'),/17\.321/);
   await board.close();
   assert.deepEqual(downloads,[],'WebCodecs should not download FFmpeg');

   // Start without a compatibility cookie, even on an authenticated browser.
   await context.clearCookies({name:'sc_browser'});
   await page.addInitScript(()=>{
    for(const name of ['VideoEncoder','VideoDecoder','VideoFrame','AudioEncoder','AudioDecoder','AudioData','OffscreenCanvas'])
     Reflect.deleteProperty(window,name);
   });
   await page.goto(addr+'/tracks/1/submit');
   await pick.waitFor();
   assert.equal(await page.evaluate(()=>typeof VideoEncoder),'undefined');
   assert.deepEqual(downloads,[],'Opening the form must not load the CDN');
   const failed=route=>route.abort('failed');
   assert.ok(await page.evaluate(()=>crossOriginIsolated&&typeof SharedArrayBuffer==='function'));
   await context.route(cdn+'**',failed);
   const beginCount=starts.length;
   await pick.setInputFiles(black);
   await page.waitForSelector('[data-video] [role=status]:not([aria-busy])');
   assert.match(await note.innerText(),/jsDelivr.*未上传/);
   assert.equal(starts.length,beginCount);
   assert.ok(await page.locator('main button[type=submit]').isDisabled());
   await context.unroute(cdn+'**',failed);
   assert.ok(!downloads.some(url=>url.startsWith(single)));
   if(process.env.TEST_FFMPEG_WASM==='1'){
    downloads.length=0;
    const done=()=>page.waitForSelector('[data-video] [role=status]:not([aria-busy])',{timeout:240000});
    await pick.setInputFiles(black);
    await done();
    assert.match(await note.innerText(),/全黑，未上传/);
    assert.equal(starts.length,beginCount);
    assert.deepEqual(downloads.sort(),[multi+'js',multi+'wasm',multi+'worker.js']);
    const sample=process.env.TEST_WASM_VIDEO||process.argv[2];
    const probe=path=>JSON.parse(require('node:child_process').execFileSync('ffprobe',
     ['-v','error','-show_streams','-of','json',path])).streams;
    const source=probe(sample);
    const inputVideo=source.find(s=>s.codec_type==='video');
    await pick.setInputFiles(sample);
    await done();
    assert.match(await note.innerText(),/视频已就绪/);
    assert.ok(!downloads.includes(single+'wasm'),'multi-thread compression must complete without fallback');
    assert.equal(starts.length,beginCount+1);
    const preview=await page.locator('[data-video] a').getAttribute('href');
    const result=await page.request.get(addr+preview);
    assert.equal(result.status(),200);
    const output=process.argv[2]+'.wasm.mp4';
    fs.writeFileSync(output,await result.body());
    const streams=probe(output);
    const video=streams.find(s=>s.codec_type==='video');
    const rotated=inputVideo.side_data_list?.some(s=>Math.abs(s.rotation)===90);
    assert.equal(video.codec_name,'h264');
    assert.equal(video.height>video.width,rotated?inputVideo.width>inputVideo.height:inputVideo.height>inputVideo.width);
    assert.ok(Math.abs(video.duration-inputVideo.duration)<0.15);
    assert.equal(streams.some(s=>s.codec_type==='audio'),source.some(s=>s.codec_type==='audio'));
    console.log(`FFmpeg WASM: ${await note.innerText()}；服务器成片 ${video.width}x${video.height}, ${video.duration}s, ${video.avg_frame_rate} fps`);
    if(process.env.TEST_SCREENSHOTS)await page.screenshot({path:'.local/wasm-ready.png',fullPage:true});
   }
   downloads.length=0;
   await page.addInitScript(()=>Reflect.deleteProperty(window,'SharedArrayBuffer'));
   await page.reload();
   await page.getByText('请更换浏览器',{exact:false}).waitFor();
   assert.ok(await pick.isDisabled());
   assert.deepEqual(downloads,[]);
   if(process.env.TEST_SCREENSHOTS)await page.screenshot({path:'.local/multithread-required.png',fullPage:true});
  }
  assert.deepEqual(errors,[]);
 }finally{await browser.close()}
})().catch(err=>{console.error(err);process.exitCode=1});

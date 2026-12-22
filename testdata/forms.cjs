const {chromium}=require('playwright-core');
const assert=require('node:assert/strict');
const fs=require('node:fs');
(async()=>{
 const addr=process.argv.at(-1);
 const password=fs.readFileSync(0,'utf8');
 const browser=await chromium.launch({channel:process.env.TEST_BROWSER,
  args:['--no-proxy-server','--host-resolver-rules=MAP contest.invalid 127.0.0.1']});
 try{
  // Non-loopback HTTP has no secure-context WebCodecs, even on modern Chromium.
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
   assert.deepEqual(await ranked.locator('td').allTextContents(),['1','学号报名队','队员1、队员2','0']);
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
   await captain.waitForSelector('#race-board td:text-is("队员1")',{timeout:5000});
   assert.deepEqual(await ranked.locator('td').allTextContents(),['1','学号报名队','队员1','12.3']);
   await confirmAction('解散队伍');
   await captain.waitForSelector('#race-empty:visible',{timeout:5000});
   assert.equal(await ranked.count(),0);
   await captain.close();
   const board=await page.context().newPage();
   await board.goto(addr+'/tracks/1/board');
   await board.waitForSelector('#live:text("实时更新中")');
   await page.goto(addr+'/tracks/1/submit');
   await fill({score:'17.321'});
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
   await link.waitFor({timeout:5000});
   assert.match(await board.innerText('#race-board'),/追风队/);
   assert.ok((await board.innerText('#race-board')).includes('17.321'));
   const response=await board.request.get(addr+await link.getAttribute('href'),{headers:{Range:'bytes=0-31'}});
   assert.equal(response.status(),206);
   assert.equal((await response.body()).length,32);
   await board.close();
  }
  assert.deepEqual(errors,[]);
 }finally{await browser.close()}
})().catch(err=>{console.error(err);process.exitCode=1});

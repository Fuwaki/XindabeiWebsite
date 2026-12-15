const {chromium}=require('playwright-core');
const assert=require('node:assert/strict');
(async()=>{
 const addr=process.argv.at(-1);
 const password=require('node:fs').readFileSync(0,'utf8');
 const browser=await chromium.launch({channel:process.env.TEST_BROWSER});
 try{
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
  const profile={name:'测试用户',email:'profile@example.org',qq:'123456',phone:'13800000000',class:'电气二班',grade:'24'};
  assert.equal(await page.locator('input[name=old]').count(),0);
  await fill({...profile,confirm:'not-the-same',password});
  await submit();await error('两次输入');
  for(const [k,v] of Object.entries(profile))assert.equal(await page.inputValue('[name='+k+']'),v);
  await page.reload();
  for(const [k,v] of Object.entries(profile))assert.equal(await page.inputValue('[name='+k+']'),v);
  const next='updated-test-password';
  await fill({confirm:password,password});await submit();await error('新密码不能与临时密码相同');
  assert.equal(await page.inputValue('[name=email]'),profile.email);
  await fill({password:next,confirm:next});await submit();await page.waitForURL(addr+'/login');
  await fill({login:'admin',password:next});await submit();await page.waitForURL(addr+'/');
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
   const board=await page.context().newPage();
   await board.goto(addr+'/tracks/1/board');
   await board.waitForSelector('#live:text("实时更新中")');
   await page.goto(addr+'/tracks/1/submit');
   await fill({score:'17.321'});
   await page.setInputFiles('[data-video] input[type=file]',process.argv[2]);
   await page.waitForSelector('button[type=submit]:enabled',{timeout:15000});
   await submit();
   await page.waitForSelector('text=本队提交记录');
   const link=board.locator('#race-board a');
   await link.waitFor({timeout:5000});
   assert.ok((await board.innerText('#race-board')).includes('17.321'));
   const response=await board.request.get(addr+await link.getAttribute('href'),{headers:{Range:'bytes=0-31'}});
   assert.equal(response.status(),206);
   assert.equal((await response.body()).length,32);
   await board.close();
  }
  assert.deepEqual(errors,[]);
 }finally{await browser.close()}
})().catch(err=>{console.error(err);process.exitCode=1});

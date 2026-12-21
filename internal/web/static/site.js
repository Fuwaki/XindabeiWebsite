'use strict';
const root = document.documentElement;
try {root.dataset.theme = localStorage.theme || (matchMedia('(prefers-color-scheme:dark)').matches ? 'dark':'light')} catch {}
document.addEventListener('click', e=>{
 if(e.target.closest('#theme')){
  root.dataset.theme = root.dataset.theme==='dark'?'light':'dark';
  try {localStorage.theme=root.dataset.theme} catch {}
 }
 const link=e.target.closest('a.btn');
 if(link && !e.defaultPrevented && !e.ctrlKey && !e.metaKey && !link.target && !link.download) busy(link)
});
function busy(el){
 el.setAttribute('aria-busy','true');
 setTimeout(()=>el.removeAttribute('aria-busy'),30000)
}
function feedback(message){
 const dialog=document.getElementById('feedback');
 if(!dialog?.showModal){alert(message);return}
 document.getElementById('feedback-text').textContent=message;
 if(!dialog.open)dialog.showModal();
}
const pad2=n=>String(Math.max(0,Math.floor(n))).padStart(2,'0');
const cstFmt=(()=>{try{return new Intl.DateTimeFormat('zh-CN',{timeZone:'Asia/Shanghai',hour12:false,hour:'2-digit',minute:'2-digit',second:'2-digit'})}catch{return null}})();
function syncTelemetry(){
 const clock=document.getElementById('sys-clock');
 if(clock&&cstFmt)clock.textContent=cstFmt.format(new Date());
 const now=Date.now()/1000;
 document.querySelectorAll('.window-bar[data-window-start]').forEach(bar=>{
  const s=Number(bar.dataset.windowStart), e=Number(bar.dataset.windowEnd);
  const meter=bar.querySelector('progress');
  if(!meter||!s||!e||e<=s)return;
  if(now<s)meter.value=0;
  else if(now>=e)meter.value=100;
  else meter.value=Math.min(100,Math.max(2,Math.round(((now-s)/(e-s))*100)));
 });
 document.querySelectorAll('.clock-digits[data-countdown-start]').forEach(box=>{
  const s=Number(box.dataset.countdownStart), e=Number(box.dataset.countdownEnd);
  const lbl=document.getElementById('hero-clock-label');
  let diff=0;
  if(now<s){
   diff=s-now;
   if(lbl)lbl.textContent='距报名开始';
  }else if(now<e){
   diff=e-now;
   if(lbl)lbl.textContent='报名倒计时';
  }else{
   diff=0;
   if(lbl)lbl.textContent='报名已截止';
  }
  const d=Math.floor(diff/86400), h=Math.floor((diff%86400)/3600), m=Math.floor((diff%3600)/60), sec=Math.floor(diff%60);
  const set=(k,v)=>{const el=box.querySelector('[data-cd="'+k+'"]');if(el)el.textContent=v};
  set('d',pad2(d));set('h',pad2(h));set('m',pad2(m));set('s',pad2(sec));
 });
}
document.addEventListener('submit',async e=>{
 const form=e.target;
 if(e.defaultPrevented || form.method==='dialog')return;
 const btn=e.submitter || form.querySelector('button');
 if(!btn)return;
 if(form.dataset.pending || btn.hasAttribute('aria-busy')){e.preventDefault();return}
 if(btn.dataset.confirm && !confirm(btn.dataset.confirm)){e.preventDefault();return}
 if(form.method!=='post'){busy(btn);return}
 e.preventDefault();
 const data=new FormData(form);
 if(btn.name)data.append(btn.name,btn.value);
 form.dataset.pending='1';
 busy(btn);
 try{
  const body=form.enctype==='multipart/form-data'?data:new URLSearchParams(data);
  const response=await fetch(form.getAttribute('action')||location.href,{method:'POST',body,headers:{'X-Form':'1'},mode:'same-origin'});
  const next=response.headers.get('X-Next');
  if(next){
   const target=new URL(next,location.href);
   if(target.origin!==location.origin)throw Error();
   if(target.pathname===location.pathname && target.search===location.search && target.hash){
    history.replaceState(null,'',target);
    location.reload();
   }else location.assign(target);
   return;
  }
  const text=await response.text();
  if(response.headers.has('X-Form-Error')){feedback(text.trim());return}
  const page=new DOMParser().parseFromString(text,'text/html');
  const error=page.querySelector('[role=alert]');
  if(error){
   // The previous image code was consumed. Keep the user's other inputs.
   const challenge=page.querySelector('[name=challenge]');
   if(challenge && form.elements.challenge){
    form.elements.challenge.value=challenge.value;
    form.querySelector('.auth-image img').src=page.querySelector('.auth-image img').src;
    form.elements.answer.value='';
   }
   feedback(error.textContent);
   return;
  }
  if(!response.ok || !page.querySelector('main')){feedback('提交失败，请稍后重试');return}
  // Successful multi-step forms return the next step as server-rendered HTML.
  for(const tag of ['header','main'])document.querySelector(tag).replaceWith(page.querySelector(tag));
  document.title=page.title;
  syncTelemetry();
 }catch{feedback('连接中断，请确认提交结果后再试')}
 finally{delete form.dataset.pending;btn.removeAttribute('aria-busy')}
});
window.addEventListener('pageshow',()=>document.querySelectorAll('[aria-busy]').forEach(el=>el.removeAttribute('aria-busy')));

document.addEventListener('DOMContentLoaded',()=>{
 syncTelemetry();
 setInterval(syncTelemetry,1000);
 const alertText=document.getElementById('feedback-text').textContent;
 if(alertText)feedback(alertText);
 const repeat=document.querySelector('input[name=confirm]');
 if(repeat)repeat.form.addEventListener('submit',e=>{
  if(repeat.value!==repeat.form.elements.password.value){
   e.preventDefault();
   repeat.focus();
   repeat.select();
   feedback('两次输入的新密码不一致');
  }
 });
 const old=document.querySelector('input[name=old]');
 if(!old)return;
 const next=old.form.elements.password;
 old.form.addEventListener('submit',e=>{
  if(next.value && next.value===old.value){
   e.preventDefault();
   next.focus();
   next.select();
   feedback('新密码不能与当前密码相同');
  }
 });
});

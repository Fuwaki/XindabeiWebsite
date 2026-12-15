'use strict';
for(const box of document.querySelectorAll('[data-video]')){
 const form=box.closest('form'),submit=form.querySelector('[type=submit]');
 const base='/videos/'+box.dataset.video;
 const seconds=Number(box.dataset.seconds),mbps=Number(box.dataset.kbps)/1000;
 const add=(tag,text)=>{
  const el=document.createElement(tag);
  if(text)el.textContent=text;
  box.append(el);
  return el;
 };
 box.classList.add('stack');
 add('small','比赛视频 · MP4 / MOV（H.264 或 H.265）· 最高 1080p · 最大 500 MiB'+(seconds?' · 限 '+seconds+' 秒 · 压缩至 '+mbps+' Mbps 以内':''));
 const input=add('input');
 input.type='file';
 input.accept='video/mp4,video/quicktime,.mp4,.mov';
 input.setAttribute('aria-label','选择比赛视频');
 const hidden=add('input');
 hidden.type='hidden';
 hidden.name='video';
 const progress=add('progress');
 progress.setAttribute('aria-label','视频上传进度');
 progress.hidden=true;
 const note=add('span','网络中断后，可在 24 小时内重新选择同一视频续传。');
 note.className='small';
 note.setAttribute('role','status');
 const link=add('a','预览已上传视频');
 link.target='_blank';
 link.rel='noopener';
 const retry=add('button','重试');
 retry.type='button';
 retry.hidden=link.hidden=true;
 submit.disabled=true;
 function ready(id){
  hidden.value=id;
  note.textContent='视频已就绪';
  link.href='/videos/'+id;
  link.hidden=submit.disabled=false;
 }
 const wait=t=>new Promise(resolve=>setTimeout(resolve,t));
 async function request(url,body,headers={}){
  const opts={mode:'same-origin',redirect:'error'};
  if(body){
   headers['X-CSRF-Token']=form.elements.csrf.value;
   Object.assign(opts,{method:'POST',body,headers});
  }
  const res=await fetch(url,opts);
  if(!res.headers.get('content-type')?.startsWith('application/json')){
   throw Error(res.status===403?'登录已过期，请重新登录后续传':'无法连接视频服务，请稍后重试');
  }
  const data=await res.json();
  if(!res.ok||data.error)throw Error(data.error||'视频上传失败');
  return data;
 }
 async function poll(id){
  progress.hidden=true;
  note.textContent='上传完成，服务器正在压缩，请稍候';
  let delay=1000;
  for(;;){
   await wait(delay);
   const state=await request('/videos/'+id+'/status');
   if(state.complete){ready(id);return}
   delay=Math.min(5000,delay+500);
  }
 }
 function duration(file){
  return new Promise(resolve=>{
   const v=document.createElement('video');
   v.preload='metadata';
   const finish=()=>{
    clearTimeout(timer);
    v.onloadedmetadata=v.onerror=null;
    URL.revokeObjectURL(v.src);
    resolve(v.duration);
   };
   const timer=setTimeout(finish,2000);
   v.onloadedmetadata=v.onerror=finish;
   v.src=URL.createObjectURL(file);
  });
 }
 async function upload(file){
  if(file.size>500*1048576||!file.size)throw Error('请选择不超过 500 MiB 的视频');
  const length=await duration(file);
  if(seconds&&Number.isFinite(length)&&length>seconds)throw Error('视频长度不能超过 '+seconds+' 秒');
  // Fingerprint small samples only. A large video is never loaded into memory.
  const mid=Math.floor(file.size/2);
  const sample=new Blob([file.slice(0,65536),file.slice(mid,mid+65536),file.slice(-65536)]);
  const hash=await crypto.subtle.digest('SHA-256',await sample.arrayBuffer());
  const fingerprint=Array.from(new Uint8Array(hash),b=>b.toString(16).padStart(2,'0')).join('');
  const begin=()=>request(base+'/begin',new URLSearchParams({size:file.size,fingerprint}));
  let state=await begin();
  hidden.value='';
  link.hidden=true;
  progress.hidden=false;
  progress.max=file.size;
  while(state.received<file.size){
   const start=state.received;
   progress.value=start;
   note.textContent='正在上传 '+Math.floor(start/file.size*100)+'%';
   const part=file.slice(start,start+262144,'application/octet-stream');
   state=await request(base+'/chunk',part,{'Upload-ID':state.id,'Upload-Offset':start});
  }
  if(state.complete)ready(state.id);
  else await poll(state.id);
 }
 async function run(fn){
  submit.disabled=input.disabled=retry.hidden=true;
  note.setAttribute('aria-busy','true');
  try{await fn()}
  catch(err){
   note.textContent=err instanceof TypeError?'连接中断，请重试续传':err.message;
   retry.hidden=false;
   retry.onclick=()=>run(fn);
   submit.disabled=!hidden.value;
  }finally{
   note.removeAttribute('aria-busy');
   input.disabled=false;
   progress.hidden=true;
  }
 }
 input.addEventListener('change',()=>{
  const file=input.files[0];
  input.value='';
  if(!file||hidden.value&&!confirm('更换视频会删除本队尚未提交的上一个视频，继续吗？'))return;
  note.textContent='正在检查视频';
  run(()=>upload(file));
 });
 if(box.dataset.ready)ready(box.dataset.ready);
 else if(box.dataset.pending)run(()=>poll(box.dataset.pending));
}

'use strict';
window.scInitVideo = (root = document) => {
for(const box of root.querySelectorAll('[data-video]')){
 if(box.dataset.videoInit)continue;
 box.dataset.videoInit='1';
 const form=box.closest('form'),submit=form.querySelector('[type=submit]');
 const base='/videos/'+box.dataset.video;
 const seconds=Number(box.dataset.seconds),kbps=Math.min(2000,Number(box.dataset.kbps));
 const MiB=1024*1024;
 const size=bytes=>(bytes/1_000_000).toFixed(2)+' MB';
 const add=(tag,text)=>{
  const el=document.createElement(tag);
  if(text)el.textContent=text;
  box.append(el);
  return el;
 };
 box.classList.add('stack');
 add('small',`上传的比赛视频必须是 MP4 或 MOV 格式，建议使用 H.264 格式，原视频最大 500 MB，视频时长最大 ${seconds} 秒。`);
 add('small','上传视频后会先在本地进行压缩，请在上传完成之前保持页面打开。');
 const input=add('input');
 input.type='file';
 input.accept='video/mp4,video/quicktime,.mp4,.mov';
 input.setAttribute('aria-label','选择比赛视频');
 const hidden=add('input');
 hidden.type='hidden';
 hidden.name='video';
 const progress=add('progress');
 progress.hidden=true;
 const note=add('span','网络中断后点击重试，可继续上传已压缩的视频。');
 note.className='small';
 note.setAttribute('role','status');
 const link=add('a','预览已上传视频');
 link.target='_blank';
 link.rel='noopener';
 const retry=add('button','重试');
 retry.type='button';
 retry.hidden=link.hidden=true;
 function ready(id,summary=''){
  hidden.value=id;
  note.textContent='视频已就绪'+summary;
  link.href='/videos/'+id;
  link.hidden=submit.disabled=false;
 }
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
  if(res.ok&&data.error)throw new VideoError(data.error);
  if(!res.ok)throw Error(data.error||'视频上传失败');
  return data;
 }
 async function poll(id,summary=''){
  progress.hidden=true;
  note.textContent='上传完成，服务器正在复核和转码，请稍候'+summary;
  let delay=1000;
  for(;;){
   await new Promise(resolve=>setTimeout(resolve,delay));
   const state=await request('/videos/'+id+'/status');
   if(state.complete){ready(state.id||id,summary);return}
   delay=Math.min(5000,delay+500);
  }
 }
 class VideoError extends Error {}
 // Inspect the encoded MP4, not the source. Stop at the first visible frame;
 // a black intro alone must not cause a retry or rejection.
 async function hasPicture(video,VideoSampleSink){
  const ctx=new OffscreenCanvas(64,36).getContext('2d',{willReadFrequently:true});
  const sink=new VideoSampleSink(video);
  for await(const frame of sink.samples()){
   try{
    frame.draw(ctx,0,0,64,36);
    const pixels=ctx.getImageData(0,0,64,36).data;
    for(let i=0;i<pixels.length;i+=4){
     if(pixels[i]>3||pixels[i+1]>3||pixels[i+2]>3)return true;
    }
   }finally{frame.close()}
  }
  return false;
 }
 async function compress(file){
  const result=await convert(file,false);
  if(result)return result;
  const retry=await convert(file,true);
  if(!retry)throw new VideoError('压缩后视频全黑，未上传。请检查原片，换用其他设备或导出为 H.264 MP4 后重试。');
  return retry;
 }
 async function convert(file,software){
  if(!file.size||file.size>500*MiB)throw new VideoError('请选择不超过 500 MiB 的视频');
  note.textContent='正在本机检查视频，不会上传原片…';
  const {Input,BlobSource,BufferSource,MP4,QTFF,Output,Mp4OutputFormat,BufferTarget,
   Conversion,Quality,VideoSampleSink,getFirstEncodableAudioCodec}=await import(box.dataset.codecs);
  const source=new Input({formats:[MP4,QTFF],source:new BlobSource(file)});
  try{
   const track=await source.getPrimaryVideoTrack();
   if(!track||!['avc','hevc'].includes(await track.getCodec())||!await track.canDecode())
    throw new VideoError('无法解码此视频，请改用本机支持的 H.264 MP4 视频');
   const duration=await track.computeDuration()-await track.getFirstTimestamp();
   if(!(duration>0&&duration<=seconds))throw new VideoError(`视频时长须大于零且不超过 ${seconds} 秒`);
   const w=await track.getDisplayWidth(),h=await track.getDisplayHeight();
   const scale=Math.min(1,1280/Math.max(w,h),720/Math.min(w,h));
   const even=n=>Math.max(2,2*Math.floor(n*scale/2));
   const audioTrack=await source.getPrimaryAudioTrack();
   const audio={numberOfChannels:1,sampleRate:48000,quality:new Quality({bitrate:64000})};
   if(audioTrack){
    audio.codec=await getFirstEncodableAudioCodec(['aac','opus'],audio);
    if(!audio.codec||!await audioTrack.canDecode())throw new VideoError('本机无法处理此音轨，请改用带 AAC 音轨的 MP4 视频');
   }
   // Reserve headroom for audio, MP4 headers and variable-rate encoder overshoot.
   const bitrate=Math.floor(Math.min(kbps*1000,Math.max(300000,file.size*8/duration))*0.82)-(audioTrack?64000:0);
   const target=new BufferTarget();
   target.on('write',({end})=>{
    if(end>80*MiB)throw new VideoError('压缩后超过 80 MiB，请降低拍摄码率或缩短视频');
   });
   const output=new Output({format:new Mp4OutputFormat({fastStart:false}),target});
   const conversion=await Conversion.init({
    input:source,output,tracks:'primary',copy:false,tags:{},showWarnings:false,
    video:{codec:'avc',width:even(w),height:even(h),fit:'contain',allowTransformationMetadata:false,
     frameRate:25,quality:new Quality({bitrate}),hardwareAcceleration:software?'prefer-software':'no-preference'},audio
   });
   if(!conversion.isValid||!conversion.utilizedTracks.includes(track)||
      (audioTrack&&!conversion.utilizedTracks.includes(audioTrack)))
    throw new VideoError('浏览器无法完整压缩此视频，请更换视频格式或设备');
   progress.max=100;
   progress.value=0;
   progress.hidden=false;
   progress.setAttribute('aria-label','本机压缩进度');
   const action=software?'检测到黑屏，正在兼容模式下重新压缩':'正在本机压缩';
   note.textContent=action+'，请勿关闭页面…';
   conversion.onProgress=fraction=>{
    const percent=Math.floor(fraction*100);
    if(progress.value!==percent){
     progress.value=percent;
     note.textContent=`${action} ${percent}% · 原片 ${size(file.size)}`;
    }
   };
   await conversion.execute();
   const buffer=target.buffer;
   if(buffer.byteLength>80*MiB||buffer.byteLength>duration*250000+65536)
    throw new VideoError('压缩结果过大，请降低拍摄码率或缩短视频后重试');
   const result=new Input({formats:[MP4],source:new BufferSource(buffer)});
   try{
    const video=await result.getPrimaryVideoTrack();
    if(!video||Math.abs(await video.computeDuration()-duration)>0.12)
     throw new VideoError('压缩后视频不完整，请更换视频后重试');
    note.textContent='正在检查压缩后的视频画面…';
    if(!await hasPicture(video,VideoSampleSink))return null;
   }finally{result.dispose()}
   // Never resume with bytes from a different encode of the same source.
   const hash=await crypto.subtle.digest('SHA-256',buffer);
   const fingerprint=Array.from(new Uint8Array(hash),b=>b.toString(16).padStart(2,'0')).join('');
   return {buffer,fingerprint,summary:`，源视频大小 ${size(file.size)}，压缩后 ${size(buffer.byteLength)}`};
  }finally{source.dispose()}
 }
 async function upload({buffer,fingerprint,summary}){
  const total=buffer.byteLength;
  let state=await request(base+'/begin',new URLSearchParams({size:total,fingerprint}));
  progress.setAttribute('aria-label','视频上传进度');
  progress.hidden=false;
  progress.max=total;
  while(state.received<total){
   const start=state.received;
   progress.value=start;
   note.textContent='正在上传 '+Math.floor(start/total*100)+'%'+summary;
   const part=new Uint8Array(buffer,start,Math.min(262144,total-start));
   state=await request(base+'/chunk',part,{'Content-Type':'application/octet-stream','Upload-ID':state.id,'Upload-Offset':start});
  }
  if(state.complete)ready(state.id,summary);
  else await poll(state.id,summary);
 }
 async function run(fn){
  submit.disabled=input.disabled=retry.hidden=true;
  retry.onclick=null;
  note.setAttribute('aria-busy','true');
  try{await fn()}
  catch(err){
   note.textContent=err instanceof TypeError?'连接中断，请重试续传':err.message;
   if(!(err instanceof VideoError)){
    retry.hidden=false;
    retry.onclick=()=>run(fn);
   }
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
  let compressed;
  run(async()=>{
   if(!compressed){
    try{compressed=await compress(file)}
    catch(err){
     if(err instanceof VideoError)throw err;
     throw new VideoError('本机压缩失败，未上传原片。请检查文件和设备，或改用 H.264 MP4 后重试。');
    }
    hidden.value='';
    link.hidden=true;
   }
   await upload(compressed);
  });
 });
 if(box.dataset.ready)ready(box.dataset.ready);
 else if(box.dataset.pending)run(()=>poll(box.dataset.pending));
}
};
window.scInitVideo(document);

'use strict';

const coreURL='https://cdn.jsdelivr.net/npm/@ffmpeg/core-mt@0.12.10/dist/umd/ffmpeg-core.';
async function download(ext,integrity){
 const response=await fetch(coreURL+ext,{integrity,credentials:'omit',redirect:'error',referrerPolicy:'no-referrer'});
 if(!response.ok)throw new TypeError('FFmpeg download failed');
 return response;
}
async function loadCore(threads){
 const [script,binary,pthread]=await Promise.all([
  download('js','sha384-91GpZ3Ow5AIa5wmICIKrQaOAmJPc0sPFNaeuZKtD1Dx7Xr/F8kfGZHM++VOj308v'),
  download('wasm','sha384-IXnr5PE2UFcQ5DvI5LyubPqmMF46EkyIMlbdn4CNQR1iQ8/2irEkyhDFnVDxv4f/'),
  download('worker.js','sha384-h19AXK35916sCbdJrzAeYw2kl/zEt4B6PTy94TTPup7kgO7r/7mwb43Orcu+xTW1')
 ]);
 // The integrity-pinned 0.12.10 glue hardcodes 32 eager workers, independent
 // of -threads. Reserve decoder + encoder slots and two pipeline helpers.
 const glue=(await script.text()).replace('var pthreadPoolSize=32;',`var pthreadPoolSize=${2*threads+2};`);
 // Pthreads import the core again, so retain both blob URLs until this worker
 // terminates. No nested worker fetches executable code from the site.
 const url=URL.createObjectURL(new Blob([glue],{type:'text/javascript'}));
 importScripts(url);
 const workerURL=URL.createObjectURL(await pthread.blob());
 const mainScriptUrlOrBlob=url+'#'+btoa(JSON.stringify({workerURL}));
 return createFFmpegCore({wasmBinary:new Uint8Array(await binary.arrayBuffer()),mainScriptUrlOrBlob});
}

self.onmessage=async({data})=>{
 const threads=String(data.threads);
 if(!self.crossOriginIsolated||!self.SharedArrayBuffer||!self.Worker||!self.FileReaderSync){
  postMessage({unavailable:true});
  return;
 }
 let ff;
 try{
  ff=await loadCore(data.threads);
 }catch(err){
  if(err instanceof TypeError)postMessage({error:'无法从 jsDelivr 加载 FFmpeg WASM，请检查网络后重试，未上传原片。'});
  else postMessage({unavailable:true});
  return;
 }
 try{
  const {file,width,height,bitrate,video,audio,seconds}=data;
  // WORKERFS reads slices of the File on demand rather than copying up to 500 MiB.
  ff.FS.mkdir('/input');
  ff.FS.mount(ff.FS.filesystems.WORKERFS,{blobs:[{name:'source',data:file}]},'/input');
  let last=-1;
  ff.setProgress(({progress})=>{
   const percent=Math.min(99,Math.floor(progress*100));
   if(percent>last){last=percent;postMessage({percent})}
  });
  if(!data.direct){
   postMessage({percent:0});
   if(ff.exec('-v','error','-xerror','-protocol_whitelist','file','-f','mov','-enable_drefs','0',
   '-threads',threads,'-i','/input/source','-map',`0:v:${video}`,...(audio===null?[]:['-map',`0:a:${audio}`]),
   '-filter_threads','1','-threads:v',threads,'-threads:a','1',
   '-map_metadata','-1','-map_chapters','-1','-vf',`fps=25,scale=${width}:${height},setsar=1,format=yuv420p`,
   '-c:v','libx264','-preset','ultrafast','-b:v',String(bitrate),'-maxrate',String(bitrate),'-bufsize',String(bitrate),
   '-c:a','aac','-ac','1','-ar','48000','-b:a','64k','-t',String(seconds+1),'-fs',String(data.maxUpload),'out.mp4')!==0)
   throw Error('encode');
   ff.reset();
  }
  ff.setProgress(()=>{});
  postMessage({checking:true});
  // Stop decoding the result as soon as a non-black frame is found.
  const filter="blackframe=amount=0:threshold=19,metadata=mode=select:key=lavfi.blackframe.pblack:function=expr:value=100:expr='lt(VALUE1,VALUE2)',scale=1:1,format=gray";
  if(ff.exec('-v','error','-xerror','-protocol_whitelist','file','-f','mov','-enable_drefs','0','-threads','1','-i',data.direct?'/input/source':'out.mp4','-map','0:v:0','-filter_threads','1','-vf',filter,'-frames:v','1','-threads','1','-f','rawvideo','pixel')!==0)
   throw Error('decode');
  if(!ff.FS.stat('pixel').size){
   postMessage({black:true});
   return;
  }
  if(data.direct){postMessage({direct:true});return}
  const {buffer}=ff.FS.readFile('out.mp4');
  postMessage({buffer},[buffer]);
 }catch{
  postMessage({error:'兼容模式压缩失败，未上传原片。请检查视频或更换设备。'});
 }
};

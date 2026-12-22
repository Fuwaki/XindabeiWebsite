'use strict';

// Single-threaded FFmpeg: no SharedArrayBuffer or cross-origin isolation needed.
const coreURL='https://cdn.jsdelivr.net/npm/@ffmpeg/core@0.12.10/dist/umd/ffmpeg-core.';
async function download(ext,integrity){
 const response=await fetch(coreURL+ext,{integrity,credentials:'omit',redirect:'error',referrerPolicy:'no-referrer'});
 if(!response.ok)throw Error('FFmpeg download failed');
 return response;
}
async function loadCore(){
 const [script,binary]=await Promise.all([
  download('js','sha384-sKfkiFtvUk+vexk+0EUhEh366190/4WpgUAsUvaxEfyg7+E1Zt5Y5hrsU808g8Q9'),
  download('wasm','sha384-U1VDhkPYrM3wTCT4/vjSpSsKqG/UjljYrYCI4hBSJ02svbCkxuCi6U6u/peg5vpW')
 ]);
 const url=URL.createObjectURL(await script.blob());
 try{importScripts(url)}finally{URL.revokeObjectURL(url)}
 return createFFmpegCore({wasmBinary:new Uint8Array(await binary.arrayBuffer())});
}

self.onmessage=async({data})=>{
 let error='无法从 jsDelivr 加载 FFmpeg WASM，请检查网络或更换浏览器，未上传原片。';
 try{
  const ff=await loadCore();
  error='兼容模式压缩失败，未上传原片。请检查视频或更换设备。';
  const {file,width,height,bitrate,video,audio,seconds}=data;
  // WORKERFS reads slices of the File on demand rather than copying up to 500 MiB.
  ff.FS.mkdir('/input');
  ff.FS.mount(ff.FS.filesystems.WORKERFS,{blobs:[{name:'source',data:file}]},'/input');
  let last=-1;
  ff.setProgress(({progress})=>{
   const percent=Math.min(99,Math.floor(progress*100));
   if(percent>last){last=percent;postMessage({percent})}
  });
  postMessage({percent:0});
  if(ff.exec('-v','error','-xerror','-protocol_whitelist','file','-f','mov','-enable_drefs','0',
   '-i','/input/source','-map',`0:v:${video}`,...(audio===null?[]:['-map',`0:a:${audio}`]),
   '-map_metadata','-1','-map_chapters','-1','-vf',`fps=25,scale=${width}:${height},setsar=1,format=yuv420p`,
   '-c:v','libx264','-preset','ultrafast','-b:v',String(bitrate),'-maxrate',String(bitrate),'-bufsize',String(bitrate),
   '-c:a','aac','-ac','1','-ar','48000','-b:a','64k','-t',String(seconds+1),'-fs','83886080','out.mp4')!==0)
   throw Error('encode');
  ff.reset();
  ff.setProgress(()=>{});
  postMessage({checking:true});
  // Stop decoding the result as soon as a non-black frame is found.
  const filter="blackframe=amount=0:threshold=19,metadata=mode=select:key=lavfi.blackframe.pblack:function=expr:value=100:expr='lt(VALUE1,VALUE2)',scale=1:1,format=gray";
  if(ff.exec('-v','error','-xerror','-i','out.mp4','-map','0:v:0','-vf',filter,'-frames:v','1','-f','rawvideo','pixel')!==0)
   throw Error('decode');
  if(!ff.FS.stat('pixel').size){
   postMessage({black:true});
   return;
  }
  const {buffer}=ff.FS.readFile('out.mp4');
  postMessage({buffer},[buffer]);
 }catch{
  postMessage({error});
 }
};

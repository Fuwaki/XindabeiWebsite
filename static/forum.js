'use strict';
// Downsize large phone photos before upload. The server always validates and
// re-encodes, including when this browser cannot replace the selected files.
(() => {
 const field=document.querySelector('[name=images]'), button=field.form.querySelector('button');
 const hint=document.getElementById('image-hint'), instructions=hint.textContent;
 field.addEventListener('change',async()=>{
  hint.textContent=instructions;
  field.setCustomValidity('');
  if(field.files.length>3){
   field.setCustomValidity('最多选择 3 张图片');
   field.reportValidity();
   return;
  }
  if(!window.createImageBitmap || !window.DataTransfer || !field.files.length)return;
  field.disabled=button.disabled=true;
  button.setAttribute('aria-busy','true');
  try{
   const batch=new DataTransfer();
   for(const file of field.files){
    if(!['image/jpeg','image/png'].includes(file.type)){batch.items.add(file);continue}
    const bitmap=await createImageBitmap(file);
    const scale=Math.min(1,1920/Math.max(bitmap.width,bitmap.height));
    if(scale===1 && file.size<=384*1024){bitmap.close();batch.items.add(file);continue}
    const canvas=document.createElement('canvas');
    canvas.width=Math.max(1,Math.round(bitmap.width*scale));
    canvas.height=Math.max(1,Math.round(bitmap.height*scale));
    const ctx=canvas.getContext('2d');
    ctx.fillStyle='white';
    ctx.fillRect(0,0,canvas.width,canvas.height);
    ctx.drawImage(bitmap,0,0,canvas.width,canvas.height);
    bitmap.close();
    const jpeg=await new Promise(resolve=>canvas.toBlob(resolve,'image/jpeg',.87));
    canvas.width=canvas.height=1;
    if(!jpeg)throw Error();
    batch.items.add(new File([jpeg],file.name.replace(/\.[^.]*$/,'')+'.jpg',{type:'image/jpeg'}));
   }
   field.files=batch.files;
   hint.textContent='已选择 '+batch.files.length+' 张，共 '+Math.ceil([...field.files].reduce((n,f)=>n+f.size,0)/1024)+' KB';
  }catch{hint.textContent=instructions}
  finally{
   field.disabled=button.disabled=false;
   button.removeAttribute('aria-busy');
  }
 });
})();

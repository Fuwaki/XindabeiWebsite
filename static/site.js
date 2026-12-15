'use strict';
const root = document.documentElement;
try {root.dataset.theme = localStorage.theme || (matchMedia('(prefers-color-scheme:dark)').matches ? 'dark':'light')} catch {}
document.addEventListener('click', e=>{
 if(e.target.closest('#theme')){
  root.dataset.theme = root.dataset.theme==='dark'?'light':'dark';
  try {localStorage.theme=root.dataset.theme} catch {}
 }
 if(e.target.id==='back')history.back();
 const link=e.target.closest('a.btn');
 if(link && !e.defaultPrevented && !e.ctrlKey && !e.metaKey && !link.target && !link.download) busy(link)
});
function busy(el){
 el.setAttribute('aria-busy','true');
 setTimeout(()=>el.removeAttribute('aria-busy'),30000)
}
document.addEventListener('submit',e=>{
 if(e.defaultPrevented)return;
 const btn=e.submitter || e.target.querySelector('button');
 if(!btn)return;
 if(btn.hasAttribute('aria-busy')){e.preventDefault();return}
 if(btn.dataset.confirm && !confirm(btn.dataset.confirm)){e.preventDefault();return}
 queueMicrotask(()=>{if(!e.defaultPrevented)busy(btn)})
});
window.addEventListener('pageshow',()=>document.querySelectorAll('[aria-busy]').forEach(el=>el.removeAttribute('aria-busy')));

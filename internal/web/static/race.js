'use strict';
(() => {
 const add = document.querySelector('#race-add');
 if (add) {
   const tracks = document.querySelector('#tracks');
   const pattern = tracks.firstElementChild.cloneNode(true);
   add.onclick = () => {
     if (tracks.childElementCount >= 30) return;
     const group = pattern.cloneNode(true);
     const remove = group.querySelector('button');
     remove.hidden = false;
     remove.onclick = () => { group.remove(); add.disabled = false };
     tracks.append(group);
     group.querySelector('input').focus();
     add.disabled = tracks.childElementCount >= 30;
   };
 }
 const board = document.querySelector('#race-board');
 if (!board) return;
 const status = document.querySelector('#live');
 const body = board.tBodies[0];
 const entries = new Map(Array.from(body.rows, tr => [Number(tr.dataset.id), tr]));
 const sign = board.dataset.asc === 'true' ? 1 : -1;
 const score = tr => tr.dataset.score === '' ? Infinity : sign * Number(tr.dataset.score);
 function update([id, value, video, team, members]) {
   let row = entries.get(id);
   if (value === undefined) {
     row?.remove();
     entries.delete(id);
   } else {
     if (!row) {
       row = body.insertRow();
       for (let i = 0; i < 4; i++) row.insertCell();
       entries.set(id, row);
     }
     row.dataset.score = value;
     row.cells[3].textContent = value || '—';
     if (video) {
       const link = document.createElement('a');
       link.href = '/videos/' + encodeURIComponent(video);
       link.target = '_blank';
       link.rel = 'noopener';
       link.textContent = '视频';
       row.cells[3].append(' ', link);
     }
     if (team !== undefined) {
       row.cells[1].textContent = team;
       row.cells[2].textContent = members;
     }
   }
   const sorted = [...entries].sort(([a, x], [b, y]) => score(x)-score(y) || a-b);
   let rank = 0, last;
   sorted.forEach(([,tr], i) => {
     if (body.rows[i] !== tr) body.insertBefore(tr, body.rows[i]);
     if (tr.dataset.score !== last) rank = i+1;
     last = tr.dataset.score;
     const n = last === '' ? '—' : String(rank);
     if (tr.cells[0].textContent !== n) tr.cells[0].textContent = n;
   });
   document.querySelector('#race-empty').hidden = entries.size > 0;
 }
 let stream;
 function connect() {
   stream = new EventSource('/tracks/'+board.dataset.id+'/events?v='+board.dataset.version);
   stream.onopen = () => { status.textContent = '实时更新中' };
   stream.onerror = () => { status.textContent = stream.readyState === EventSource.CLOSED ? '连接已断开，请刷新' : '正在重连…' };
   stream.onmessage = e => {
     update(JSON.parse(e.data));
     board.dataset.version = e.lastEventId;
   };
   stream.addEventListener('reset', () => { stream.close(); location.reload() });
 }
 connect();
 window.addEventListener('pagehide', () => stream.close());
 window.addEventListener('pageshow', e => { if (e.persisted) connect() });
})();

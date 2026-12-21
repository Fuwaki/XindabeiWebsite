'use strict';
window.scInitRace = (root = document) => {
 const cleanups = [];
 const add = root.querySelector('#race-add');
 if (add && !add.dataset.raceInit) {
   add.dataset.raceInit = '1';
   const tracks = root.querySelector('#tracks');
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
 const board = root.querySelector('#race-board');
 if (!board || board.dataset.raceInit) return () => {};
 board.dataset.raceInit = '1';
 const status = root.querySelector('#live');
 const body = board.tBodies[0];
 const podium = root.querySelector('#podium');
 const kpiCount = root.querySelector('#kpi-count');
 const kpiBest = root.querySelector('#kpi-best');
 const emptyEl = root.querySelector('#race-empty');
 const unit = board.dataset.unit || '';
 const entries = new Map(Array.from(body.rows, tr => [Number(tr.dataset.id), tr]));
 const sign = board.dataset.asc === 'true' ? 1 : -1;
 const score = tr => sign * Number(tr.dataset.score);

 function syncPodium() {
   const rows = Array.from(body.rows);
   if (kpiCount) kpiCount.textContent = String(rows.length);
   if (kpiBest) {
     kpiBest.textContent = '';
     if (rows.length > 0) {
       kpiBest.append(rows[0].dataset.score || '');
       if (unit) {
         const u = document.createElement('small');
         u.textContent = ' ' + unit;
         kpiBest.append(u);
       }
     } else {
       kpiBest.textContent = '—';
     }
   }
   if (!podium) return;
   podium.textContent = '';
   if (rows.length === 0) {
     podium.hidden = true;
     return;
   }
   podium.hidden = false;
   rows.slice(0, 3).forEach((tr, idx) => {
     const card = document.createElement('article');
     card.className = 'podium-card podium-p' + (idx + 1);

     const head = document.createElement('div');
     head.className = 'spread';
     const pos = document.createElement('span');
     pos.className = 'podium-pos';
     pos.textContent = '#' + (tr.cells[0]?.textContent || (idx + 1));
     head.append(pos);
     const videoLink = tr.cells[3]?.querySelector('a');
     if (videoLink) {
       const a = document.createElement('a');
       a.className = 'podium-video';
       a.href = videoLink.getAttribute('href');
       a.target = '_blank';
       a.rel = 'noopener';
       a.textContent = '上榜视频 ↗';
       head.append(a);
     }
     card.append(head);

     const scoreEl = document.createElement('div');
     scoreEl.className = 'podium-score';
     scoreEl.append(tr.dataset.score || '');
     if (unit) {
       const u = document.createElement('span');
       u.className = 'podium-unit';
       u.textContent = unit;
       scoreEl.append(u);
     }
     card.append(scoreEl);

     const team = document.createElement('div');
     team.className = 'podium-team';
     team.textContent = tr.cells[1]?.textContent || '';
     card.append(team);

     const members = document.createElement('div');
     members.className = 'podium-members small muted';
     members.textContent = tr.cells[2]?.textContent || '';
     card.append(members);

     podium.append(card);
   });
 }

 function update([id, value, video, team, members]) {
   let row = entries.get(id);
   if (value === undefined) {
     if (!row) return;
     row.remove();
     entries.delete(id);
   } else {
     if (!row) {
       row = body.insertRow();
       row.dataset.id = id;
       for (let i = 0; i < 4; i++) row.insertCell();
       entries.set(id, row);
     }
     row.dataset.score = value;
     row.cells[3].textContent = value;
     if (video) {
       const link = document.createElement('a');
       link.href = '/videos/' + encodeURIComponent(video);
       link.target = '_blank';
       link.rel = 'noopener';
       link.textContent = '视频';
       row.cells[3].append(' ', link);
     }
     row.cells[1].textContent = team;
     row.cells[2].textContent = members;
     row.classList.remove('row-flash');
     void row.offsetWidth;
     row.classList.add('row-flash');
   }
   const sorted = [...entries].sort(([a, x], [b, y]) => score(x)-score(y) || a-b);
   let rank = 0, last;
   sorted.forEach(([,tr], i) => {
     if (body.rows[i] !== tr) body.insertBefore(tr, body.rows[i]);
     if (tr.dataset.score !== last) rank = i+1;
     last = tr.dataset.score;
     const n = String(rank);
     if (tr.cells[0].textContent !== n) tr.cells[0].textContent = n;
   });
   if (emptyEl) emptyEl.hidden = entries.size > 0;
   syncPodium();
 }

 syncPodium();
 let stream;
 function connect() {
   stream = new EventSource('/tracks/'+board.dataset.id+'/events?v='+board.dataset.version);
   stream.onopen = () => { if (status) status.textContent = '实时更新中' };
   stream.onerror = () => { if (status) status.textContent = stream.readyState === EventSource.CLOSED ? '连接已断开，请刷新' : '正在重连…' };
   stream.onmessage = e => {
     update(JSON.parse(e.data));
     board.dataset.version = e.lastEventId;
   };
   stream.addEventListener('reset', () => { stream.close(); location.reload() });
 }
 connect();
 const onHide = () => stream?.close();
 const onShow = e => { if (e.persisted) connect() };
 window.addEventListener('pagehide', onHide);
 window.addEventListener('pageshow', onShow);
 cleanups.push(() => {
   stream?.close();
   window.removeEventListener('pagehide', onHide);
   window.removeEventListener('pageshow', onShow);
 });
 return () => cleanups.forEach(fn => fn());
};
window.scInitRace(document);

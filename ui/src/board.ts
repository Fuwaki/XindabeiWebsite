import { subscribeBoard } from './api';
import { blank, get, type Surface } from './shell';

const status = { open: '实时更新中', retry: '正在重连…' };
// --spring from scene.css; Safari before 17.2 cannot parse linear().
const spring = CSS.supports('transition-timing-function', 'linear(0, 1)') ? getComputedStyle(document.documentElement).getPropertyValue('--spring') : 'ease-out';
const reduced = matchMedia('(prefers-reduced-motion: reduce)');

interface Row {
  tr: HTMLTableRowElement;
  position: HTMLTableCellElement;
  name: HTMLTableCellElement;
  members: HTMLTableCellElement;
  finish: HTMLTableCellElement;
  delta: HTMLTableCellElement;
  score: HTMLTableCellElement;
  id: number;
  milli: number;
}

function adoptRow(tr: HTMLTableRowElement): Row {
  const position = tr.cells[0]!;
  const name = tr.cells[1]!;
  const members = tr.cells[2]!;
  const score = tr.cells[3]!;
  const finish = tr.insertCell(3);
  const delta = tr.insertCell(4);
  finish.setAttribute('aria-hidden', 'true');
  finish.append(document.createElement('i'));
  position.className = 'position';
  name.className = 'name';
  members.className = 'members';
  finish.className = 'finish';
  delta.className = 'delta';
  score.className = 'score';
  return { tr, position, name, members, finish, delta, score, id: Number(tr.dataset.id),
    milli: Math.round(Number(tr.dataset.score) * 1000) };
}

export interface BoardStats {
  team: string;
  rank: string;
  score: string;
  gap: string;
}

export function mountBoard({ source, desk, readout }: Surface, change: (stats: BoardStats) => void, reset: () => void) {
  const board = get<HTMLTableElement>('#race-board', source);
  const live = get('#live', source);
  const empty = get('#race-empty', source);
  const tbody = board.tBodies[0]!;
  const unit = board.dataset.unit!;
  const ascending = board.dataset.asc === 'true';
  const timed = ascending && ['秒', 's'].includes(unit);
  const direction = ascending ? 1 : -1;
  const mineId = Number(board.dataset.mine);
  const rows = new Map<number, Row>();
  // The server snapshot already has the correct order, including tied teams.
  const order = Array.from(tbody.rows, adoptRow);
  for (const row of order) rows.set(row.id, row);
  let compare = false;

  desk.classList.add('board-view');
  board.classList.add('race-board');
  desk.innerHTML = `<div class="board-head"><span id="count"></span><button id="compare" class="compare" aria-pressed="false">与我对比</button></div>
    <div class="board-table-wrap"></div><p class="fine"></p>`;
  live.className = 'board-live';
  get('.board-head', desk).append(live);
  get('.board-table-wrap', desk).append(board, empty);
  get('.fine', desk).textContent = `${ascending ? '成绩越低越好' : '成绩越高越好'} · 同分并列 · 差值为正表示落后`;
  const count = get('#count', desk);
  const compareButton = get<HTMLButtonElement>('#compare', desk);
  const head = board.tHead!.rows[0]!;
  head.cells[0]!.className = 'position';
  head.cells[1]!.className = 'name';
  head.cells[2]!.className = 'members';
  const scoreHead = head.cells[3]!;
  scoreHead.className = 'score';
  scoreHead.textContent = `${timed ? '用时' : '成绩'} / ${unit}`;
  const finishHead = document.createElement('th');
  finishHead.className = 'finish';
  finishHead.setAttribute('aria-hidden', 'true');
  finishHead.textContent = '冲线差距';
  const gapHead = document.createElement('th');
  gapHead.className = 'delta';
  scoreHead.before(finishHead, gapHead);

  // One column, one precision: 26.57 next to 24.846 reads as 26.570.
  function align() {
    const places = Math.max(0, ...order.map(row => (row.tr.dataset.score!.split('.')[1] ?? '').length));
    for (const row of order) {
      const text = Number(row.tr.dataset.score).toFixed(places);
      const node = row.score.firstChild;
      if (node?.nodeType !== Node.TEXT_NODE) row.score.prepend(text);
      else if (node.textContent !== text) node.textContent = text;
    }
  }
  function render() {
    align();
    const best = order[0];
    const mine = rows.get(mineId);
    if (!mine) compare = false;
    compareButton.hidden = !mine;
    compareButton.setAttribute('aria-pressed', String(compare));
    compareButton.textContent = '与我对比';
    gapHead.textContent = compare ? '距我' : '距榜首';
    count.textContent = `${order.length} 支队伍上榜`;
    empty.hidden = !!best;
    desk.classList.toggle('is-empty', !best);
    const label = timed ? '最快单圈' : '领先成绩';
    if (!best) {
      readout(label, blank(unit), unit, '暂无有效成绩', '等待首个有效成绩');
      change({team: '', rank: '', score: '', gap: ''});
      return;
    }
    const reference = compare && mine ? mine : best;
    const range = order[order.length - 1]!.milli - best.milli;
    let rank = 0, leaders = 0;
    for (const [i, row] of order.entries()) {
      if (row.milli !== order[i - 1]?.milli) rank = i + 1;
      if (rank === 1) leaders++;
      if (row.position.textContent !== String(rank)) row.position.textContent = String(rank);
      row.tr.classList.toggle('mine', row === mine);
      row.tr.classList.toggle('first', rank === 1);
      const fraction = range ? (row.milli - best.milli) / range : 0;
      row.finish.style.setProperty('--at', `${100 - 83 * fraction}%`);
      const gap = direction * (row.milli - reference.milli);
      const text = row === reference ? '—' : gap === 0 ? '并列' : `${gap < 0 ? '−' : '+'}${(Math.abs(gap) / 1000).toFixed(3)}`;
      if (row.delta.textContent !== text) row.delta.textContent = text;
    }
    // Entrants keep reading their own result while the standings open.
    if (!mine) readout(label, best.tr.dataset.score!, unit, best.name.textContent!, leaders > 1 ? `${leaders} 队并列第一` : count.textContent);
    const ownRank = mine?.position.textContent ?? '';
    const ahead = order[Number(ownRank) - 2];
    const gap = mine && ahead ? `距上一名 ${(Math.abs(ahead.milli - mine.milli) / 1000).toFixed(3)} ${unit}` : '';
    change({team: mine?.name.textContent ?? '', rank: ownRank, score: mine?.score.firstChild?.textContent ?? '', gap});
  }
  compareButton.onclick = () => { compare = !compare; render(); };
  render();

  const close = subscribeBoard(Number(board.dataset.id), Number(board.dataset.version), {
    onState(state) {
      live.dataset.state = state;
      live.textContent = status[state];
    },
    onReset: reset,
    onUpdate([id, score, video, team, members], version) {
      board.dataset.version = version;
      let row = rows.get(id);
      const old = row ? order.indexOf(row) : -1;
      const top = row && !reduced.matches ? row.tr.offsetTop : null;
      if (old >= 0) order.splice(old, 1);
      if (score === undefined) {
        row?.tr.remove();
        rows.delete(id);
        render();
        return;
      }
      if (!row) {
        const tr = document.createElement('tr');
        tr.dataset.id = String(id);
        for (let i = 0; i < 4; i++) tr.insertCell();
        row = adoptRow(tr);
        rows.set(id, row);
      }
      row.tr.dataset.score = score;
      const milli = row.milli = Math.round(Number(score) * 1000);
      row.score.textContent = score;
      row.name.textContent = team!;
      row.members.textContent = members!;
      if (video) {
        const link = document.createElement('a');
        link.href = `/videos/${encodeURIComponent(video)}`;
        link.target = '_blank';
        link.rel = 'noopener';
        link.textContent = '视频';
        row.score.append(' ', link);
      }
      // Only one team changed. Move just that row; leave focused links intact.
      let index = order.findIndex(other => direction * (other.milli - milli) > 0 || (other.milli === milli && other.id > id));
      if (index < 0) index = order.length;
      if (old !== index) tbody.insertBefore(row.tr, order[index]?.tr ?? null);
      order.splice(index, 0, row);
      render();
      if (!reduced.matches) {
        const dy = top === null ? 0 : top - row.tr.offsetTop;
        row.tr.animate([{ transform: `translateY(${dy}px)`, opacity: .55 }, { transform: 'none', opacity: 1 }],
          { duration: 480, easing: spring });
      }
    },
  });

  function predict(score: string, previousBest: string | undefined) {
    if (!mineId || !/^\d{1,9}(?:\.\d{1,3})?$/.test(score)) return null;
    // A manual score is not a previous submission. Only a current, valid
    // Xinda attempt may beat the proposed time; other races take the latest.
    const candidate = previousBest ? Math.min(Number(previousBest), Number(score)) : Number(score);
    const milli = Math.round(candidate * 1000);
    let rank = 1;
    for (const row of order) {
      if (direction * (row.milli - milli) >= 0) break;
      if (row.id !== mineId) rank++;
    }
    return rank;
  }
  return {close, predict};
}

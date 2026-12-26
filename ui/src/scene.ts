import arena from './arena.html';
import { submitForm } from './api';
import { mountDirectory, showProfile } from './directory';
import { mountForm } from './forms';
import { blank, get, readout, setupMenu, setupPanel, type Surface } from './shell';
import { compactLayout, motion, type Focus } from './motion';
import { standings } from './standings';
import { fetchPage, mountAccount, prefetch, sendAccount } from './session';

type Readout = Parameters<Surface['readout']>;
/** One form on the paper. Unfinished ones are kept while the user looks elsewhere. */
interface Sheet {
  kind: 'signup' | 'submit' | 'account' | 'info';
  path: string;
  nodes: Node[];
  look: string;
  dirty: boolean;
  reading?: Readout;
  best?: string;
}

const main = get('main');
main.innerHTML = arena;
const page = main.dataset.page!;
const auth = page === 'auth_login' || page === 'auth_register';
const entry = auth || page === 'race_signup' || page === 'submission' || page === 'race_board';
const directory = !entry && page !== 'races';
const source = get('#source');
const options = get('#options');
const home = page === 'races' || (entry && await adopt());

const panel = setupPanel();
const dialog = get<HTMLDialogElement>('#panel');
const menu = get('#menuItems');
let mine = document.querySelector<HTMLElement>('#mine');
const guest = !!menu.querySelector('[href="/login"]');
const account = get<HTMLAnchorElement>('#account');
account.href = guest ? '/login' : '/account';
account.textContent = guest ? '登录' : menu.dataset.name || '我的账号';
// Share the server-rendered links and permissions across layouts.
account.before(menu);
const menuButton = get('#menu');
menuButton.onclick = () => {
  panel('赛场菜单', menu, ...(mine ? [mine] : []));
  menuButton.setAttribute('aria-expanded', 'true');
};
dialog.addEventListener('close', () => {
  if (!dialog.open) menuButton.setAttribute('aria-expanded', 'false');
});
compactLayout.addEventListener('change', event => {
  if (!event.matches && dialog.contains(menu)) dialog.close();
});
const canRead = home || !!menu.querySelector('[href="/races#registration"]');
const canSubmit = !guest && !!menu.querySelector('[href="/submissions"]');
const canRank = !guest && !!menu.querySelector('[href="/boards"]');
const group = get<HTMLButtonElement>('#group');
const groupMenu = get('#groupMenu');
const signup = get<HTMLAnchorElement>('#signup');
const registration = get<HTMLButtonElement>('#registration');
const timing = get<HTMLAnchorElement>('#toTiming');
const resume = get<HTMLButtonElement>('#resume');
const toBoard = get<HTMLButtonElement>('#toBoard');
const viewBoard = get<HTMLAnchorElement>('#viewBoard');
const instrument = get('#instrument');
const editor = get('#editor');
const paper = get('.sheet', editor);
const formDesk = get('.desk', editor);
const feedback = get<HTMLDialogElement>('#feedback');
const message = get('#feedback-text');
const parent = document.querySelector<HTMLElement>(home ? '#events' : '#groups');
const announcements = document.querySelector<HTMLElement>('#bulletins');
const homeURL = page === 'races' ? location.pathname + location.search : '/races';
if (!canRead) get('#toHome').removeAttribute('href');
const camera = motion(main);
const board = standings(renderReading);
const scripts = window as Window & {scInitTiming?: (root: HTMLElement) => void; scInitVideo?: (root: HTMLElement) => void};
const notice = get('#result');
const drafts = new Map<string, Sheet>();
let current: HTMLElement | undefined;
let team = '', score = '', unit = '';
let mode: Focus = 'home';
/** What the standings were pulled over, and what closing them shows again. */
let under: Focus = 'home';
let active: Sheet | undefined;
let authNext = homeURL;
let loading: AbortController | undefined;
let posting = false;
let noticeTimer: number;

// Whichever address opened the arena, it holds the same events, groups and
// notices. Going back to the start never needs another page.
async function adopt() {
  const id = document.querySelector<HTMLElement>('#groups')?.dataset.current;
  try {
    const {document: doc, url} = await fetchPage('/races', AbortSignal.timeout(2500));
    const events = doc.querySelector('#events');
    if (url.pathname !== '/races' || !events || (id && !events.querySelector(`button[data-id="${id}"]`))) return false;
    for (const id of ['#events', '#mine', '#bulletins']) {
      const part = doc.querySelector(id);
      if (part) options.append(part);
    }
    return true;
  } catch {
    return false;
  }
}

function notify(text: string) {
  notice.textContent = text;
  notice.hidden = false;
  clearTimeout(noticeTimer);
  noticeTimer = window.setTimeout(() => { notice.hidden = true; }, 5000);
}
function problem(error: unknown) {
  message.textContent = error instanceof Error ? error.message : '连接中断，请刷新后重试';
  feedback.showModal();
}
function go(next: URL) {
  const same = next.pathname + next.search === location.pathname + location.search;
  location.assign(next);
  if (same && next.hash) location.reload();
}
function membership(track: HTMLElement) {
  return mine?.querySelector<HTMLElement>(`[data-track="${track.dataset.id}"]`) ?? (track.hasAttribute('data-joined') ? track : null);
}
function route(action: string) { return `/tracks/${current!.dataset.id}/${action}`; }
function code(track: HTMLElement) {
  return String([...track.parentElement!.querySelectorAll('button[data-id]')].indexOf(track) + 1).padStart(2, '0');
}

const calendar = new Intl.DateTimeFormat('zh-CN', {timeZone: 'Asia/Shanghai', month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false});
function deadline(seconds: number) {
  const left = seconds - Date.now() / 1000;
  if (!(left > 0)) return '';
  const part = Object.fromEntries(calendar.formatToParts(seconds * 1000).map(p => [p.type, p.value]));
  const rest = left > 86400 ? `${Math.floor(left / 86400)} 天` : left > 3600 ? `${Math.floor(left / 3600)} 小时` : `${Math.ceil(left / 60)} 分钟`;
  return `${part.month}月${part.day}日 ${part.hour}:${part.minute} 截止 · 还剩 ${rest}`;
}
function outlook(track: HTMLElement) {
  if (!home) return '';
  const event = track.parentElement!.dataset;
  if (membership(track)) return event.submit === 'true' && deadline(Number(event.due)) ? '成绩提交 ' + deadline(Number(event.due)) : '';
  if (track.hasAttribute('data-reviewed')) return '已审核本组成绩，不能报名本组';
  const until = event.signup === 'true' ? deadline(Number(event.end)) : '';
  return [`${track.dataset.count} 队报名`, until || event.status].join(' · ');
}

function renderReading() {
  if (directory) return;
  const stats = board.stats;
  instrument.hidden = false;
  if (mode === 'edit' && active?.reading) readout(...active.reading);
  else if (mode !== 'edit' && current && membership(current)) {
    const value = stats?.score ?? score;
    const status = stats?.rank ? [`第 ${stats.rank} 名`, stats.gap].filter(Boolean).join(' · ') : value ? '已报名' : '已报名 · 等待首个成绩';
    readout('我的队伍', value || blank(unit), unit, team || stats?.team || '我的队伍', status);
  } else if (mode === 'board' && board.reading) readout(...board.reading);
  else instrument.hidden = true;
  get('#home').hidden = !instrument.hidden;
}

// In-page transitions can render before history updates the address bar.
function markNavigation(target: string) {
  const {pathname, searchParams, hash} = new URL(target, location.href);
  let href = pathname;
  if (hash === '#registration' || hash === '#rules' || pathname.endsWith('/signup')) href = '/races#registration';
  else if (pathname.endsWith('/submit')) href = '/submissions';
  else if (hash === '#notices' || (pathname.startsWith('/docs') &&
    (searchParams.get('view') === 'announcements' || source.querySelector('.forum-topic[data-kind="通知公告"]')))) {
    href = '/docs?view=announcements';
  } else if (pathname.startsWith('/docs/')) href = '/docs';
  else if (pathname.startsWith('/tech/')) href = '/tech';

  for (const item of [account, ...menu.querySelectorAll<HTMLElement>('a, #registrationMenu')]) {
    const destination = item.id === 'registrationMenu' ? '/races#registration' : item.getAttribute('href');
    if (destination === href) item.setAttribute('aria-current', 'page');
    else item.removeAttribute('aria-current');
  }
}

/** Switches the layout. Where the camera goes is up to the caller. */
function show(next: Focus) {
  const from = main.dataset.mode;
  if (next === 'board' && mode !== 'board') under = mode;
  camera.change(() => {
    mode = next;
    main.dataset.mode = next;
    const editing = next === 'edit';
    const trackForm = active?.kind === 'signup' || active?.kind === 'submit';
    editor.inert = !editing;
    get('#standings').hidden = editing;
    viewBoard.hidden = !editing || !trackForm || !board.url;
    if (!viewBoard.hidden) viewBoard.href = board.url;
    group.hidden = !current || (editing && !trackForm && active?.path !== homeURL + '#rules');
    toBoardState();
    const joined = current && membership(current), event = current?.parentElement?.dataset;
    const kept = current && drafts.get(route(joined ? 'submit' : 'signup'));
    resume.hidden = !trackForm || editing;
    resume.textContent = active?.kind === 'submit' ? '成绩与记录' : '继续报名';
    signup.hidden = !!active || !!joined || event?.signup !== 'true' || !!current?.hasAttribute('data-reviewed');
    signup.textContent = guest ? '登录报名' : kept ? '继续报名' : '组建队伍';
    timing.hidden = !!active || !joined || event?.submit !== 'true' || !canSubmit;
    timing.textContent = kept ? '继续提交成绩' : '提交成绩与记录';
    registration.hidden = !home || !!active || !current || !signup.hidden || !timing.hidden;
    renderReading();
    if (from !== next) main.scrollTop = get('.overview').scrollTop = get('.rail').scrollTop = 0;
  }, from === 'board' && next !== 'board');
}
function toBoardState() {
  const open = mode === 'board';
  toBoard.setAttribute('aria-expanded', String(open));
  get('span', toBoard).textContent = open ? '收起' : '展开';
}

function focus(next: Focus, push = true) {
  if (directory) return;
  if (next === 'edit' && !active) next = 'home';
  show(next);
  const target = next === 'edit' ? active!.path : next === 'board' && board.url ? board.url : homeURL;
  markNavigation(next === 'board' ? '/boards' : target);
  const state = {mode: next, id: current?.dataset.id, editPath: active?.path};
  if (!history.state?.mode) history.replaceState(state, '', location.href);
  else if (push && (history.state.mode !== next || history.state.id !== state.id || location.pathname + location.search !== target)) {
    history.pushState(state, '', target);
  }
  if (!main.hasAttribute('data-ready')) {
    camera.open(next);
    return;
  }
  camera.move(next);
  // The sheet keeps its content until it is out of sight.
  if (!active) camera.after(() => { if (!active) formDesk.replaceChildren(); });
}

function showNeighbors(track: HTMLElement, event: HTMLElement) {
  const open = event.dataset.board === 'true';
  if (open && canRank) {
    board.connect(route('board'), page === 'race_board' && source.querySelector('#race-board')?.getAttribute('data-id') === track.dataset.id ? source : undefined);
    return;
  }
  const desk = board.explain(open ? '实时排名' : '参赛组别', open ? guest ? '登录后查看本站实时榜单。' : '当前账号没有查看排名的权限。' : '排行榜尚未开放。', open && guest ? route('board') : undefined);
  const list = document.createElement('div');
  list.className = 'neighbors';
  event.querySelectorAll<HTMLElement>('button[data-id]').forEach(item => {
    const row = document.createElement('button');
    const num = document.createElement('b');
    num.textContent = code(item);
    const info = document.createElement('small');
    info.textContent = membership(item) ? '已报名' : item.dataset.count ? `${item.dataset.count} 队` : '';
    row.setAttribute('aria-pressed', String(item === track));
    row.append(num, item.textContent!, info);
    row.onclick = () => { if (item !== track) switchGroup(item); };
    list.append(row);
  });
  desk.prepend(list);
  if (home) {
    const details = get('.registration-info', event).cloneNode(true) as HTMLElement;
    details.classList.add('expanded-only');
    desk.append(details);
  }
}

function choose(track: HTMLElement) {
  current = track;
  const event = track.parentElement!;
  const id = track.dataset.id!;
  parent?.querySelector('button[aria-current]')?.removeAttribute('aria-current');
  track.setAttribute('aria-current', 'true');
  const member = membership(track);
  // Looking up an old result must not turn a finished race into the home page.
  if (page === 'races' || event.dataset.signup === 'true' || (member && event.dataset.submit === 'true')) {
    try { sessionStorage.setItem('raceTrack', id); } catch { /* Selection still works without storage. */ }
  }
  group.hidden = false;
  get('b', group).textContent = code(track);
  get('span', group).textContent = track.textContent;
  team = member?.dataset.team || '';
  score = member?.dataset.score || '';
  unit = track.dataset.unit!;
  signup.href = track.dataset.signupUrl || route('signup');
  timing.href = route('submit');
  registration.textContent = member ? '我的报名' : '报名详情';
  const title = event.dataset.title || get('#eventTitle').textContent!;
  const heading = get('h1', main);
  const edition = title.match(/第[一二三四五六七八九十百零〇\d]+届/)?.[0];
  const cup = event.dataset.cup === 'true' && title.includes('信达杯');
  get('#home .edition span').textContent = (cup && edition) || event.dataset.status || '智能车竞赛';
  heading.classList.toggle('custom', !cup);
  heading.textContent = cup ? '信达杯' : title;
  if (cup) {
    const subtitle = document.createElement('span');
    subtitle.textContent = '智能车竞赛';
    heading.append(subtitle);
  } else heading.style.setProperty('--size', String(Math.min(10, Math.max(3, Math.ceil(Array.from(title).length / 2)))));
  get('#meta').textContent = outlook(track);
  get('#rules').hidden = !home;
  get('#rules').onclick = () => openInfo('rules');
  showNeighbors(track, event);
}

function registrationContent() {
  const sections: HTMLElement[] = [];
  for (const event of parent!.querySelectorAll('section')) {
    const rows = document.createElement('div');
    rows.className = 'registration-rows';
    for (const track of event.querySelectorAll<HTMLElement>('button[data-id]')) {
      const team = membership(track);
      const reviewed = track.hasAttribute('data-reviewed');
      const available = !team && !reviewed && event.dataset.signup === 'true';
      const row = document.createElement(available ? 'a' : 'div');
      const state = document.createElement('em');
      if (row instanceof HTMLAnchorElement) {
        row.href = track.dataset.signupUrl!;
        row.onclick = event => {
          if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
          event.preventDefault();
          if (track !== current) {
            camera.change(() => choose(track));
            camera.plate(code(track));
          }
          void openEditor(row.pathname);
        };
        state.textContent = guest ? '登录报名' : '立即报名';
      } else {
        state.textContent = team ? `已报名 · ${team.dataset.team}` : reviewed ? '已审核 · 不可参赛' : event.dataset.unavailable!;
      }
      row.append(track.textContent!, state);
      rows.append(row);
    }
    const info = get('.registration-info', event).cloneNode(true) as HTMLElement;
    if (event.querySelector('button[aria-current]')) sections.unshift(info, rows);
    else sections.push(info, rows);
  }
  if (!sections.length) {
    const empty = document.createElement('p');
    empty.textContent = '暂无可报名的赛事。';
    sections.push(empty);
  }
  if (mine) {
    const entries = mine.cloneNode(true) as HTMLElement;
    entries.removeAttribute('id');
    entries.classList.add('my-entries');
    sections.push(entries);
  }
  const pager = get('.race-pages');
  if (pager.childElementCount) {
    const pages = pager.cloneNode(true) as HTMLElement;
    pages.querySelectorAll('a').forEach(link => link.hash = 'registration');
    sections.push(pages);
  }
  if (announcements) {
    const notices = document.createElement('button');
    notices.textContent = '查看通知公告';
    notices.onclick = () => openInfo('notices');
    sections.push(notices);
  }
  return sections;
}

const infoTitles = {registration: '竞赛报名', rules: '赛程与规则', notices: '通知公告'};
type Info = keyof typeof infoTitles;

function openInfo(name: Info, push = true) {
  if (posting || !home) return;
  const event = current?.parentElement;
  if ((name === 'rules' && !event) || (name === 'notices' && !announcements)) return;
  if (dialog.open) dialog.close();
  park();
  const path = homeURL + '#' + name;
  place({kind: 'info', path, nodes: [], look: '', dirty: false}, () => {
    const heading = document.createElement('h2');
    heading.tabIndex = -1;
    heading.textContent = infoTitles[name];
    formDesk.classList.add('info-page');
    formDesk.append(heading);
    if (name === 'registration') formDesk.append(...registrationContent());
    if (name === 'notices' && announcements) {
      const list = announcements.cloneNode(true) as HTMLElement;
      list.removeAttribute('id');
      list.classList.add('bulletins');
      if (!list.querySelector('a[href^="/docs/p/"]')) {
        const empty = document.createElement('p');
        empty.className = 'muted';
        empty.textContent = '暂无公告';
        list.prepend(empty);
      }
      formDesk.append(list);
    }
    if (name === 'rules') {
      formDesk.append(get('.schedule', event!).cloneNode(true));
      const tool = event!.querySelector<HTMLElement>(`[data-tool="${current!.dataset.id}"]`);
      if (tool) {
        // The calculator keeps its inputs and listeners when changing views.
        formDesk.append(tool);
        scripts.scInitTiming?.(tool);
      }
    }
  });
  focus('edit', push);
  get('h2', formDesk).focus({preventScroll:true});
}
function restoreInfo(path: string, push: boolean) {
  const key = path.split('#')[1];
  if (key !== 'registration' && key !== 'rules' && key !== 'notices') return false;
  openInfo(key, push);
  return true;
}

/** Takes the current form off the paper, keeping it if there is something to lose. */
function park() {
  loading?.abort();
  if (active?.kind === 'info') {
    const tool = formDesk.querySelector<HTMLElement>('[data-tool]');
    if (tool) parent?.querySelector(`button[data-id="${tool.dataset.tool}"]`)?.parentElement?.append(tool);
  }
  if (active && (active.kind === 'submit' || active.kind === 'signup') && (active.dirty || formDesk.querySelector('[aria-busy=true]'))) {
    active.nodes = [...formDesk.childNodes];
    drafts.set(active.path, active);
  }
  active = undefined;
  board.forecast('');
}
function place(sheet: Sheet, build: () => void) {
  const swap = mode === 'edit' && formDesk.childElementCount > 0;
  active = sheet;
  formDesk.removeAttribute('aria-busy');
  formDesk.className = 'desk';
  formDesk.replaceChildren();
  build();
  paper.scrollTop = 0;
  if (swap && !matchMedia('(prefers-reduced-motion: reduce)').matches) formDesk.animate([{opacity: 0}, {opacity: 1}], {duration: 220, easing: 'ease-out'});
}
function switchGroup(track: HTMLElement) {
  park();
  camera.change(() => choose(track));
  camera.relay(code(track));
  focus(mode === 'board' ? 'board' : 'home');
}
function groupChoices() {
  const action = mode === 'edit' && (active?.kind === 'submit' || active?.kind === 'signup') ? active.kind : undefined;
  const nodes: HTMLElement[] = [];
  for (const event of home ? parent!.querySelectorAll<HTMLElement>('section') : [parent!]) {
    const heading = document.createElement('h3');
    heading.textContent = event.dataset.title || get('#eventTitle').textContent;
    nodes.push(heading);
    for (const track of event.querySelectorAll<HTMLElement>('button[data-id]')) {
      const button = document.createElement('button');
      const number = document.createElement('b');
      number.textContent = code(track);
      const name = document.createElement('span');
      name.textContent = track.textContent;
      const state = document.createElement('em');
      const joined = !!membership(track), selected = track === current;
      button.setAttribute('aria-pressed', String(selected));
      const reviewed = track.hasAttribute('data-reviewed');
      button.disabled = action === 'submit' ? !joined : action === 'signup' && !selected && (joined || reviewed || (home && event.dataset.signup !== 'true'));
      state.textContent = joined ? '已报名' : reviewed ? '已审核' : button.disabled ? action === 'submit' ? '未报名' : event.dataset.status || '' : track.dataset.count ? `${track.dataset.count} 队` : '';
      button.append(number, name, state);
      button.onclick = () => {
        groupMenu.hidePopover?.();
        if (dialog.open) dialog.close();
        if (selected) return;
        if (mode === 'edit' && active?.kind === 'info') {
          park();
          choose(track);
          camera.plate(code(track));
          return openInfo('rules');
        }
        if (!action) return switchGroup(track);
        // Stay on the same paper and load the same form for the other group.
        park();
        formDesk.setAttribute('aria-busy', 'true');
        camera.change(() => choose(track));
        camera.relay(code(track));
        void openEditor(route(action));
      };
      nodes.push(button);
    }
  }
  const pager = home ? get('.race-pages') : undefined;
  if (pager?.childElementCount) nodes.push(pager.cloneNode(true) as HTMLElement);
  return nodes;
}

function attachForm(root: HTMLElement, path: string) {
  const kind = path.endsWith('/signup') ? 'signup' : 'submit';
  const form = root.querySelector('form');
  if (form) form.action = path;
  const best = current?.parentElement?.dataset.cup === 'true' ? root.querySelector<HTMLElement>('.history-row[data-current]')?.dataset.current : undefined;
  if (kind === 'submit') {
    const period = get('.poster-period', root);
    score = period.dataset.score!;
    team = period.dataset.team!;
  }
  const sheet: Sheet = {kind, path, nodes: [], look: '', dirty: false, best};
  place(sheet, () => {
    scripts.scInitTiming?.(root);
    scripts.scInitVideo?.(root);
    mountForm({source: root, desk: formDesk, readout: (...value) => {
      sheet.reading = value;
      if (active !== sheet) return;
      forecast(sheet);
      if (mode === 'edit') renderReading();
    }}, kind);
    sheet.look = formDesk.className;
  });
}
function forecast(sheet: Sheet) {
  if (sheet.kind === 'submit') board.forecast(sheet.reading?.[0] === '本次计时' ? sheet.reading[1] : '', sheet.best);
}
function attachAccount(doc: ParentNode, url: URL, next: string) {
  authNext = url.searchParams.get('next') || next;
  place({kind: 'account', path: url.pathname + url.search, nodes: [], look: '', dirty: false}, () => mountAccount(formDesk, doc, url, authNext));
}

async function openEditor(path: string, next = homeURL, push = true) {
  if (posting) return;
  if (active?.path === path) return focus('edit', push);
  const kept = drafts.get(path);
  if (kept) {
    park();
    drafts.delete(path);
    place(kept, () => {
      formDesk.className = kept.look;
      formDesk.append(...kept.nodes);
    });
    forecast(kept);
    return focus('edit', push);
  }
  loading?.abort();
  const request = loading = new AbortController();
  main.setAttribute('aria-busy', 'true');
  try {
    const {url, document: doc} = await fetchPage(path, request.signal);
    if (request.signal.aborted) return;
    const account = url.pathname === '/login' || url.pathname === '/register';
    if (!account && !doc.querySelector('main[data-page="race_signup"],main[data-page="submission"]')) return go(url);
    if (active) park();
    loading = request;
    if (account) attachAccount(doc, url, next);
    else attachForm(get('#source', doc), url.pathname);
    focus('edit', push);
    get('h2', editor).focus({preventScroll: true});
  } catch (error) {
    if (request.signal.aborted) return;
    if (!active && mode === 'edit') focus('home');
    problem(error);
  } finally {
    if (request === loading) {
      main.removeAttribute('aria-busy');
      loading = undefined;
    }
  }
}

// Refresh review results without replacing a new attempt's inputs or upload.
async function refreshReviews(button: HTMLButtonElement) {
  const sheet = active;
  if (sheet?.kind !== 'submit' || posting) return;
  button.disabled = true;
  try {
    const page = await fetchPage(sheet.path, new AbortController().signal);
    if (active !== sheet || posting || !button.isConnected) return;
    const fresh = page.document.querySelector<HTMLElement>('#source');
    const period = get('.fm-period', formDesk);
    const next = fresh?.querySelector<HTMLElement>('.poster-period');
    if (!fresh || !next || next.dataset.attempts !== period.dataset.attempts || next.dataset.team !== period.dataset.team) {
      throw new Error('队伍或提交次数有变，请刷新页面确认');
    }
    const aside = get('aside', fresh);
    const [currentScore, history] = aside.querySelectorAll('section');
    currentScore!.classList.add('fm-current');
    history!.classList.add('fm-history');
    get('.fm-current', formDesk).replaceWith(currentScore!);
    get('.fm-history', formDesk).replaceWith(history!);
    get('.review-progress div', formDesk).replaceWith(get('.review-progress div', aside));
    sheet.best = current?.parentElement?.dataset.cup === 'true' ? history!.querySelector<HTMLElement>('[data-current]')?.dataset.current : undefined;
    score = period.dataset.score = next.dataset.score!;
    period.dispatchEvent(new Event('form-refresh'));
    notify('已刷新提交记录');
  } catch (error) {
    if (active === sheet) problem(error);
  } finally {
    button.disabled = false;
  }
}

// Updating an existing video's consent must not replace a pending upload or
// discard the score being typed for the next attempt.
async function refreshConsent(form: HTMLFormElement, next: URL) {
  const page = await fetchPage(next.pathname, new AbortController().signal);
  const fresh = page.document.querySelector<HTMLFormElement>('form.video-consent');
  const record = form.closest('.fm-submit');
  if (!record) return;
  if (!fresh || get<HTMLInputElement>('[name=submission]', fresh).value !== get<HTMLInputElement>('[name=submission]', form).value) {
    throw new Error('当前成绩已变更，请刷新页面确认视频授权状态');
  }
  form.replaceWith(fresh);
  get('.history-row[data-current] small', record).replaceWith(get('.history-row[data-current] small', page.document));
  get('button', fresh).focus({preventScroll: true});
  notify('视频公开授权已更新');
}

async function committed(next: URL) {
  const submitted = active!.kind === 'submit', path = active!.path;
  const destination = submitted ? route('submit') : homeURL;
  if (!submitted && !home) return go(next);
  active!.dirty = false;
  drafts.delete(path);
  try {
    const page = await fetchPage(destination, new AbortController().signal);
    const fresh = page.document.querySelector<HTMLElement>('#source');
    if (!fresh || page.url.pathname !== new URL(destination, location.href).pathname) return go(next);
    if (submitted) {
      attachForm(fresh, destination);
      focus('edit');
      notify('已提交，视频审核通过后计分。');
    } else {
      const updated = get('#mine', fresh);
      if (mine) mine.replaceWith(updated);
      else options.append(updated);
      mine = updated;
      const track = current!;
      const freshTrack = fresh.querySelector<HTMLElement>(`#events button[data-id="${track.dataset.id}"]`);
      if (!freshTrack || !membership(track)) return go(next);
      track.dataset.count = freshTrack.dataset.count;
      park();
      camera.change(() => choose(track));
      board.refresh();
      focus('home');
      notify('报名成功，已加入' + team);
    }
    camera.relay();
  } catch {
    // A confirmed POST must not be offered a second time if the read fails.
    go(next);
  }
}

function mountTracks() {
  const tracks = parent ? [...parent.querySelectorAll<HTMLElement>('button[data-id]')] : [];
  if (announcements) {
    get('#notices').hidden = false;
    get('#notices').onclick = () => openInfo('notices');
  }
  if (!tracks.length) {
    get('#home .edition span').textContent = '竞赛报名';
    get('#home h1').textContent = '智能车';
    get('#meta').textContent = '暂无赛事';
    board.explain('赛场动态', '暂无赛事，请留意通知公告。');
  } else {
    let id = document.querySelector<HTMLElement>('#groups')?.dataset.current;
    try { id ??= sessionStorage.getItem('raceTrack') ?? undefined; } catch { /* optional */ }
    const track = tracks.find(t => t.dataset.id === id) || tracks.find(membership) || tracks[0]!;
    choose(track);
    camera.plate(code(track));
    if ('popover' in HTMLElement.prototype) setupMenu(group, groupMenu, groupChoices);
    else group.onclick = () => panel('选择组别', ...groupChoices());
    if (page === 'race_signup' || page === 'submission') attachForm(source, location.pathname);
  }
  if (auth) attachAccount(source, new URL(location.href), homeURL);
  const initialHash = location.hash;
  focus(page === 'race_board' ? 'board' : active ? 'edit' : 'home');
  if (home) {
    registration.onclick = () => openInfo('registration');
    const entry = menu.querySelector<HTMLElement>('#registrationMenu');
    if (entry) entry.onclick = () => openInfo('registration');
    if (page === 'races' && initialHash) {
      restoreInfo(initialHash, false);
      history.replaceState({mode, id: current?.dataset.id, editPath: active?.path}, '', active?.path || homeURL);
    }
  }
  const fold = () => {
    if (active?.kind === 'account' || active?.kind === 'info') park();
    focus('home');
  };
  const back = () => focus(under);
  resume.onclick = () => focus('edit');
  toBoard.onclick = () => mode === 'board' ? back() : focus('board');
  document.addEventListener('keydown', event => {
    if (event.key !== 'Escape' || dialog.open || feedback.open || groupMenu.matches(':popover-open') || mode === 'home') return;
    if (mode === 'board') back();
    else fold();
  });
  const inside = (link: HTMLAnchorElement) => {
    const path = link.pathname;
    return path === '/login' || path === '/register' || (!!current && [route('signup'), route('submit'), route('board')].includes(path));
  };
  const plain = (link: HTMLAnchorElement | null, event: MouseEvent): link is HTMLAnchorElement =>
    !!link && !(event.ctrlKey || event.metaKey || event.shiftKey || event.altKey || event.button || link.target) && link.origin === location.origin;
  document.addEventListener('pointerdown', event => {
    const link = (event.target as Element).closest('a');
    if (!plain(link, event) || !inside(link) || link.pathname.endsWith('/board')) return;
    const path = link.pathname + link.search;
    if (!posting && path !== active?.path && !drafts.has(path)) prefetch(path);
  });
  document.addEventListener('click', event => {
    const link = (event.target as Element).closest('a');
    if (event.defaultPrevented || !plain(link, event)) return;
    if (link.id === 'toHome' && home) {
      event.preventDefault();
      fold();
    } else if (home && link.pathname === '/races' && link.hash === '#registration' && !link.search) {
      event.preventDefault();
      openInfo('registration');
    } else if (inside(link)) {
      event.preventDefault();
      if (dialog.open) dialog.close();
      if (link.pathname.endsWith('/board') && board.url) focus('board');
      else void openEditor(link.pathname + link.search, active?.kind === 'account' ? authNext : homeURL);
    }
  });
  window.addEventListener('popstate', event => {
    const state = event.state;
    if (!state?.mode) return;
    if (dialog.open) dialog.close();
    loading?.abort();
    main.removeAttribute('aria-busy');
    if (state.id !== current?.dataset.id) {
      const track = tracks.find(t => t.dataset.id === state.id);
      if (!track) return location.reload();
      park();
      camera.change(() => choose(track));
      camera.relay(code(track));
    }
    if (state.mode === 'edit' && state.editPath !== active?.path) {
      if (state.editPath.endsWith('/signup') && current && membership(current)) {
        focus('home', false);
        return history.replaceState({mode: 'home', id: current.dataset.id}, '', homeURL);
      }
      if (!restoreInfo(state.editPath, false)) void openEditor(state.editPath, authNext, false);
    } else {
      if (state.mode !== 'edit' && (active?.kind === 'account' || active?.kind === 'info')) park();
      focus(state.mode, false);
    }
  });
  formDesk.addEventListener('click', event => {
    const button = (event.target as Element).closest<HTMLButtonElement>('.refresh-reviews');
    if (button) void refreshReviews(button);
  });
  window.addEventListener('pageshow', () => formDesk.querySelector('.fm-period')?.dispatchEvent(new Event('form-refresh')));
  const touched = () => { if (active) active.dirty = true; };
  editor.addEventListener('input', touched);
  editor.addEventListener('change', touched);
}

if (directory) {
  markNavigation(location.href);
  mountDirectory(page, source, camera);
} else mountTracks();
document.addEventListener('click', event => {
  // Let the sheet leave while the next page loads.
  if (!event.defaultPrevented && dialog.open && (event.target as Element).closest('#choices a[href]')) dialog.close();
});
if (message.textContent) feedback.showModal();
main.addEventListener('submit', async event => {
  const form = event.target;
  if (!(form instanceof HTMLFormElement) || menu.contains(form) || form.method !== 'post' || event.defaultPrevented) return;
  event.preventDefault();
  if (posting) return;
  const prompt = event.submitter?.dataset.confirm;
  if (prompt && !confirm(prompt)) return;
  posting = true;
  form.setAttribute('aria-busy', 'true');
  try {
    if (active?.kind === 'account') {
      const next = new URL(await sendAccount(form), location.href);
      if (next.origin !== location.origin) throw new Error('外部跳转');
      if (next.pathname === '/login') {
        posting = false;
        await openEditor(next.pathname + next.search, authNext);
      } else go(next);
      return;
    }
    const result = await submitForm(form, event.submitter);
    if (!result.ok) throw new Error(result.message);
    if (result.page && page === 'auth_account') {
      const done = result.page.querySelector('.notice');
      done?.remove();
      showProfile(get('#source', result.page));
      account.textContent = get('#menuItems', result.page).dataset.name || account.textContent;
      if (done) notify(done.textContent!);
      return;
    }
    if (!result.next) throw new Error('请刷新确认提交结果');
    const next = new URL(result.next, location.href);
    if (next.origin !== location.origin) throw new Error('外部跳转');
    if (form.matches('.video-consent') && next.href === form.action) await refreshConsent(form, next);
    else if (active && (next.pathname === '/races' || next.pathname === route('submit'))) await committed(next);
    else go(next);
  } catch (error) {
    problem(error instanceof TypeError ? new Error('连接中断，请确认提交结果后再试') : error);
  } finally {
    posting = false;
    form.removeAttribute('aria-busy');
  }
});

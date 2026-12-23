// DOM overlay for the scene pages. It rebuilds the server-rendered markup from
// JSON using the existing class names, so the design language, the sheet
// navigation (data-sheet) and the form protocol keep working unchanged.
import type { Me, Race, RacesData } from './api';

function el<K extends keyof HTMLElementTagNameMap>(tag: K, className?: string, text?: string): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function link(href: string, text: string, className: string): HTMLAnchorElement {
  const anchor = el('a', className, text);
  anchor.href = href;
  return anchor;
}

/** Opens inside the shared stage sheet, exactly like the rendered links. */
function sheetLink(href: string, text: string, className: string, tabLabel?: string): HTMLAnchorElement {
  const anchor = link(href, text, className);
  anchor.dataset.sheet = '';
  if (tabLabel) anchor.dataset.tabLabel = tabLabel;
  return anchor;
}

const stamp = new Intl.DateTimeFormat('zh-CN', {
  timeZone: 'Asia/Shanghai',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hour12: false,
});
const dayStamp = new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', month: '2-digit', day: '2-digit' });

function timefmt(iso: string): string {
  return stamp.format(new Date(iso)).replace(/\//g, '-');
}

function dayfmt(iso: string): string {
  return dayStamp.format(new Date(iso)).replace(/\//g, '-');
}

function unix(iso: string): string {
  return String(Math.floor(new Date(iso).getTime() / 1000));
}

export function can(me: Me | null, permission: string): boolean {
  return !!me && (me.role === 'root' || !!me.grants?.[permission]);
}

function posterActions(data: RacesData, me: Me | null): HTMLElement {
  const actions = el('div', 'actions poster-actions');
  if (data.forumEnabled) actions.append(link('/tech', '技术交流', 'poster-ghost'));
  if (!me || can(me, 'docs.read')) actions.append(link('/docs', '教程资料', 'poster-ghost'));
  if (can(me, 'race.manage')) actions.append(sheetLink('/races/new', '＋ 创建比赛', 'poster-solid'));
  return actions;
}

function countdown(race: Race): HTMLElement {
  const right = el('div', 'poster-right');
  const label = el('div', 'poster-cd-label', race.pending ? '开放时间' : '报名倒计时');
  label.id = 'hero-clock-label';
  right.append(label);
  if (race.pending) {
    right.append(el('div', 'poster-cd-pending', '待定'));
    return right;
  }
  const clock = el('div', 'clock-digits poster-cd');
  clock.dataset.countdownStart = unix(race.start);
  clock.dataset.countdownEnd = unix(race.end);
  const units: Array<[string, string]> = [['d', '天'], ['h', '时'], ['m', '分'], ['s', '秒']];
  units.forEach(([key, text], index) => {
    if (index > 0) {
      const separator = el('span', 'cd-sep', '/');
      separator.setAttribute('aria-hidden', 'true');
      clock.append(separator);
    }
    const unit = el('div', 'cd-unit');
    const number = el('span', key === 's' ? 'cd-num cd-sec' : 'cd-num', '--');
    number.dataset.cd = key;
    unit.append(number, el('span', 'cd-lbl', text));
    clock.append(unit);
  });
  right.append(clock);
  return right;
}

function heroSection(race: Race | undefined, data: RacesData, me: Me | null): HTMLElement {
  const section = el('section', 'poster-bleed poster-hero');
  const wrap = el('div', 'wrap poster-in scene-tilt');
  const top = el('div', 'poster-top spread');
  top.append(el('div', 'poster-kicker', '湖南科技大学信息学院 · 竞赛报名'), posterActions(data, me));
  wrap.append(top);

  if (!race) {
    const empty = el('div', 'poster-empty');
    empty.append(el('h1', 'poster-title', '竞赛报名'), el('p', 'poster-desc', '当前暂无进行中的赛事'));
    wrap.append(empty);
    section.append(wrap);
    return section;
  }

  const grid = el('div', 'poster-grid');
  const left = el('div', 'poster-left');
  const stamps = el('div', 'poster-stamps row');
  stamps.append(el('span', race.open ? 'poster-stamp is-live' : 'poster-stamp', race.status));
  stamps.append(el('span', 'poster-meta-item', `每队 ${race.min}${race.min !== race.max ? '–' + race.max : ''} 人`));
  if (race.selfSubmit) stamps.append(el('span', 'poster-meta-item', '无裁判模式'));
  if (race.xinda) stamps.append(el('span', 'poster-meta-item', '自动加减秒'));
  if (can(me, 'race.manage')) stamps.append(sheetLink(`/races/${race.id}/edit`, '比赛设置 ↗', 'poster-edit'));
  left.append(stamps, el('h1', 'poster-title', race.title));
  left.append(el('div', 'poster-period mono-num', race.pending ? '开放时间待定' : `${timefmt(race.start)} — ${timefmt(race.end)}`));
  if (race.details) {
    if (race.xinda) {
      const details = el('details', 'poster-details');
      details.append(el('summary', undefined, '查看参赛流程与计分规则'), el('div', 'poster-desc', race.details));
      left.append(details);
    } else {
      left.append(el('p', 'poster-desc', race.details));
    }
  }
  grid.append(left, countdown(race));
  wrap.append(grid);
  section.append(wrap);

  if (!race.pending) {
    const bar = el('div', 'window-bar poster-progress');
    bar.dataset.windowStart = unix(race.start);
    bar.dataset.windowEnd = unix(race.end);
    const meter = el('progress', 'meter poster-meter');
    meter.value = 0;
    meter.max = 100;
    meter.setAttribute('aria-label', '报名时间进度');
    bar.append(meter);
    section.append(bar);
  }
  return section;
}

function trackCards(race: Race, data: RacesData, me: Me | null, tools: Map<number, Element>): HTMLElement {
  const wrap = el('div', 'poster-tracks');
  const mine = data.mine ?? [];
  for (const track of race.tracks) {
    const joined = mine.some((entry) => entry.trackId === track.id);
    const card = el('article', 'poster-track race-line scene-card');
    card.dataset.track = track.name;
    card.dataset.trackGroup = String(track.id);

    const left = el('div', 'pt-left');
    const number = el('span', 'pt-num');
    number.setAttribute('aria-hidden', 'true');
    const info = el('div', 'pt-info');
    info.append(
      el('h3', 'pt-name', track.name),
      el('span', 'pt-rule small muted', `${track.unit} · ${track.asc ? '越低越好' : '越高越好'}`),
    );
    left.append(number, info);

    const right = el('div', 'pt-right');
    const count = el('div', 'pt-count');
    count.title = '当前已报名队伍数';
    count.append(el('span', 'pt-count-val mono-num', String(track.count)), el('span', 'pt-count-unit', '队'));
    const actions = el('div', 'actions pt-actions');
    if (joined) {
      actions.append(el('span', 'tag', '已报名'));
    } else if (race.open && (!me || can(me, 'race.signup'))) {
      actions.append(sheetLink(`/tracks/${track.id}/signup`, '立即报名 →', 'btn primary', '立即报名'));
    }
    if (joined && race.selfSubmit && can(me, 'race.submit')) {
      actions.append(sheetLink(`/tracks/${track.id}/submit`, '成绩提交 →', 'btn primary', '成绩提交'));
    }
    if (race.board && (!me || can(me, 'race.board'))) {
      actions.append(sheetLink(`/tracks/${track.id}/board`, '实时排行榜', 'btn race-highlight', '实时排行榜'));
    }
    if (can(me, 'race.entries')) actions.append(sheetLink(`/tracks/${track.id}/entries`, '报名表', 'track-admin-link', '报名表'));
    if (can(me, 'race.score')) actions.append(sheetLink(`/tracks/${track.id}/score`, '录成绩', 'track-admin-link', '录成绩'));
    right.append(count, actions);

    card.append(left, right);
    const tool = race.xinda ? tools.get(track.id) : undefined;
    if (tool) card.append(tool);
    wrap.append(card);
  }
  return wrap;
}

function tracksSection(race: Race, data: RacesData, me: Me | null, tools: Map<number, Element>): HTMLElement {
  const section = el('section', 'editorial-section');
  const head = el('div', 'editorial-head spread');
  head.append(el('h2', undefined, '参赛赛道'), el('span', 'small muted', `共 ${race.tracks.length} 项`));
  section.append(head, trackCards(race, data, me, tools));
  return section;
}

function archiveSection(race: Race, data: RacesData, me: Me | null, tools: Map<number, Element>): HTMLElement {
  const section = el('section', 'editorial-section archive-race');
  const head = el('div', 'editorial-head spread');
  const title = el('div', 'row');
  title.append(el('h2', undefined, race.title), el('span', race.open ? 'badge status-live' : 'status-pill', race.status));
  const meta = el('div', 'row small muted');
  meta.append(el('span', 'mono-num', race.pending ? '待定' : `${timefmt(race.start)} — ${timefmt(race.end)}`));
  if (can(me, 'race.manage')) meta.append(sheetLink(`/races/${race.id}/edit`, '设置 ↗', 'edit-link'));
  head.append(title, meta);
  section.append(head);
  if (race.details) {
    if (race.xinda) {
      const details = el('details', 'archive-desc');
      details.append(el('summary', undefined, '参赛流程与计分规则'), el('div', 'race-text', race.details));
      section.append(details);
    } else {
      section.append(el('p', 'race-text archive-desc', race.details));
    }
  }
  section.append(trackCards(race, data, me, tools));
  return section;
}

function sideColumn(data: RacesData, me: Me | null): HTMLElement {
  const aside = el('aside', 'editorial-side stack');
  const mine = data.mine ?? [];
  if (mine.length) {
    const section = el('section', 'editorial-section');
    const head = el('div', 'editorial-head spread');
    head.append(el('h2', undefined, '我的报名'), el('span', 'small muted', `${mine.length} 项`));
    const list = el('div', 'stack mine-list');
    for (const entry of mine) {
      const item = el('div', 'mine-item stack');
      item.dataset.trackGroup = String(entry.trackId);
      const row = el('div', 'spread');
      row.append(el('strong', undefined, entry.team));
      if (entry.captain) row.append(el('span', 'badge', '队长'));
      const actions = el('div', 'actions');
      if (entry.selfSubmit && can(me, 'race.submit')) {
        actions.append(sheetLink(`/tracks/${entry.trackId}/submit`, '成绩提交', 'btn primary', '成绩提交'));
      }
      if (entry.board && can(me, 'race.board')) {
        actions.append(sheetLink(`/tracks/${entry.trackId}/board`, '实时排行榜', 'btn race-highlight', '实时排行榜'));
      }
      item.append(row, el('div', 'muted small', `${entry.title} · ${entry.track}`), actions);
      list.append(item);
    }
    section.append(head, list);
    aside.append(section);
  }

  if (!me || can(me, 'docs.read')) {
    const section = el('section', 'editorial-section');
    const head = el('div', 'editorial-head spread');
    head.append(el('h2', undefined, '通知公告'), link('/docs?view=announcements', '全部 ›', 'small'));
    const list = el('div', 'notice-list');
    const notices = data.notices ?? [];
    if (!notices.length) list.append(el('div', 'editorial-empty muted small', '暂无通知公告'));
    for (const notice of notices) {
      const row = sheetLink(`/docs/p/${notice.id}`, '', 'bulletin-row');
      const time = el('time', 'small mono-num', dayfmt(notice.created));
      time.title = timefmt(notice.created);
      row.append(el('span', undefined, notice.title), time);
      list.append(row);
    }
    if (me && (me.role === 'root' || me.role === 'admin') && can(me, 'docs.post')) {
      list.append(sheetLink('/docs/new?announcement=1', '＋ 发布公告', 'bulletin-add'));
    }
    section.append(head, list);
    aside.append(section);
  }
  return aside;
}

/**
 * Builds the /races view. `tools` carries copies of the server-rendered cup
 * timing calculators, which go into the matching track cards so the scene keeps
 * that tool without reimplementing it.
 */
export function renderRaces(data: RacesData, me: Me | null, tools: Map<number, Element>): DocumentFragment {
  const view = document.createDocumentFragment();
  const hero = data.races[0];
  view.append(heroSection(hero, data, me));

  const body = el('div', 'editorial-body');
  const main = el('div', 'editorial-main');
  if (hero) {
    main.append(tracksSection(hero, data, me, tools));
    for (const race of data.races.slice(1)) main.append(archiveSection(race, data, me, tools));
    if (data.prev || data.next) {
      const pager = el('div', 'pagination editorial-pager');
      if (data.prev) {
        const previous = link(`/races?p=${data.prev}`, '上一页', 'btn');
        previous.dataset.nav = '';
        pager.append(previous);
      }
      if (data.next) {
        const next = link(`/races?p=${data.next}`, '下一页', 'btn');
        next.dataset.nav = '';
        pager.append(next);
      }
      main.append(pager);
    }
  }
  body.append(main, sideColumn(data, me));
  view.append(body);
  return view;
}

/**
 * Copies the server-rendered cup timing calculators, keyed by track id, so the
 * scene keeps that tool without reimplementing it. The copies drop the
 * initialised marker so timing.js binds them again.
 */
export function collectTools(root: ParentNode): Map<number, Element> {
  const tools = new Map<number, Element>();
  root.querySelectorAll('.poster-track[data-track-group]').forEach((card) => {
    const id = Number((card as HTMLElement).dataset.trackGroup);
    const source = card.querySelector('.time-tool');
    if (!id || !source) return;
    const copy = source.cloneNode(true) as Element;
    copy.querySelectorAll('[data-timing-init]').forEach((node) => node.removeAttribute('data-timing-init'));
    tools.set(id, copy);
  });
  return tools;
}

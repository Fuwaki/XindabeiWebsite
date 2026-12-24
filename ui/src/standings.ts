import { mountBoard, type BoardStats } from './board';
import { fetchPage } from './session';
import { get, type Surface } from './shell';

type Readout = Parameters<Surface['readout']>;
export function standings(main: HTMLElement, update: () => void, expand: () => void) {
  const desk = get('#standings .desk');
  const forecast = get('#forecast');
  const heading = get<HTMLAnchorElement>('#toBoard');
  const title = get('span', heading);
  const still = matchMedia('(prefers-reduced-motion: reduce)');
  let stream: ReturnType<typeof mountBoard> | undefined;
  let request: AbortController | undefined;
  let stats: BoardStats | undefined;
  let reading: Readout | undefined;
  let url = '';
  let projected = '';
  let previous: string | undefined;

  function showForecast() {
    const rank = stream?.predict(projected, previous);
    forecast.hidden = !rank;
    if (!rank) return;
    const label = document.createElement('span');
    label.textContent = '预计排名';
    const value = document.createElement('strong');
    value.textContent = `${stats?.rank || '—'} → ${rank}`;
    const note = document.createElement('small');
    note.textContent = '按当前榜单估算';
    forecast.replaceChildren(label, value, note);
  }
  function close() {
    stream?.close();
    stream = undefined;
    request?.abort();
    request = undefined;
  }
  function reset() {
    close();
    reading = stats = undefined;
    projected = url = '';
    forecast.hidden = true;
    heading.href = '#standings';
  }
  function replace() {
    desk.className = 'desk';
    desk.removeAttribute('aria-busy');
    desk.replaceChildren();
  }
  function offline(message: string, retry?: () => void) {
    stats = reading = undefined;
    forecast.hidden = true;
    update();
    replace();
    const note = document.createElement('p');
    note.textContent = message;
    desk.append(note);
    if (retry) {
      const button = document.createElement('button');
      button.className = 'primary';
      button.textContent = '重新连接';
      button.onclick = retry;
      desk.append(button);
    }
  }
  async function snapshot(source?: HTMLElement) {
    close();
    const controller = request = new AbortController();
    if (!source) {
      // The previous standings stay in place, dimmed, until these arrive.
      desk.setAttribute('aria-busy', 'true');
      const slow = setTimeout(() => {
        if (!controller.signal.aborted && !desk.childElementCount) desk.textContent = '正在读取排名…';
      }, 300);
      try {
        const page = await fetchPage(url, controller.signal);
        if (controller.signal.aborted) return;
        if (page.url.pathname === '/login') {
          offline('登录已过期，请重新登录后查看排名。');
          const login = document.createElement('a');
          login.href = page.url.href;
          login.className = 'login-board';
          login.textContent = '重新登录';
          desk.append(login);
          return;
        }
        source = page.document.querySelector<HTMLElement>('#source') ?? undefined;
        if (!source?.querySelector('#race-board')) throw new Error('榜单不可用');
      } catch (error) {
        if (controller.signal.aborted) return;
        offline(error instanceof Error ? error.message : '无法连接排行榜', () => void snapshot());
        return;
      } finally {
        clearTimeout(slow);
      }
      if (!still.matches) desk.animate([{opacity: 0}, {opacity: 1}], {duration: 220, easing: 'ease-out'});
    }
    replace();
    stream = mountBoard({source, desk, readout: (...value) => { reading = value; }}, data => {
      stats = data;
      if (data.rank) reading = undefined;
      update();
      showForecast();
    }, () => void snapshot());
    showForecast();
  }
  function connect(path: string, source?: HTMLElement) {
    if (path === url && stream) return;
    reset();
    url = path;
    title.textContent = '实时排名';
    heading.href = url;
    void snapshot(source);
  }
  function explain(label: string, message: string, login?: string) {
    reset();
    title.textContent = label;
    offline(message);
    if (login) {
      const link = document.createElement('a');
      link.href = login;
      link.className = 'login-board';
      link.textContent = '登录查看排名';
      desk.append(link);
    }
    return desk;
  }
  desk.addEventListener('click', event => {
    if (main.dataset.mode !== 'board' && desk.classList.contains('board-view') && !(event.target as Element).closest('button,a')) expand();
  });
  window.addEventListener('pagehide', close);
  window.addEventListener('pageshow', event => { if (event.persisted && url) void snapshot(); });
  return {
    connect, explain,
    /** Reads the standings again, for a user whose own team has changed. */
    refresh() { if (url) void snapshot(); },
    get stats() { return stats; }, get reading() { return reading; },
    get url() { return url; },
    forecast(score: string, best?: string) {
      projected = score;
      previous = best;
      showForecast();
    },
  };
}

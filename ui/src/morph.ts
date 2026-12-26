import { advance, type Spring } from './spring';
import { get } from './shell';

// The page has one layout per mode and switches between them in a single step.
// This keeps the switch invisible: whatever exists on both sides travels from
// its old place, whatever is new fades in, whatever is gone fades out.
const OVERVIEW = '.identity,#home,#home>*,#group,#instrument,#instrument>*,#meta,#actions,#links';
const RAIL = '#rankingTitle,#toBoard,#forecast,.board-head,.neighbors button,.expanded-only,.fine,.race-board thead,.race-board tbody tr';
const CELLS = ':scope>.position,:scope>.name,:scope>.members,:scope>.finish,:scope>.delta,:scope>.score';

interface Shot { x: number; y: number; width: number; size: number; alpha: number; text: string; display: string }
interface Item { el: HTMLElement; dx: number; dy: number; k: number; from: number; leaving?: boolean; late?: boolean }

const clamp = (n: number) => Math.max(0, Math.min(1, n));
const fontSize = (el: HTMLElement) => parseFloat(getComputedStyle(el.querySelector('output') ?? el).fontSize);

export function createMorph(main: HTMLElement) {
  const overview = get('.overview', main);
  const standings = get('#standings', main);
  const rail = get('.rail', main);
  const mix: Spring = {x: 1, v: 0, to: 1};
  let items: Item[] = [];
  let ghost: HTMLElement | undefined;

  // Positions are relative to the moving sheet (or row), so that a morph and
  // the camera can run together without counting the same distance twice.
  function shoot(el: HTMLElement, origin: DOMRect): Shot | undefined {
    const box = el.getBoundingClientRect();
    if (!box.width || !box.height || box.top > innerHeight + 80 || box.bottom < -80) return;
    const style = getComputedStyle(el);
    const k = parseFloat(style.scale) || 1;
    return {
      x: box.left - origin.left, y: box.bottom - origin.top, width: box.width / k, size: fontSize(el) * k,
      alpha: Number(style.opacity), text: el.textContent!, display: style.display,
    };
  }
  function survey() {
    const shots = new Map<HTMLElement, Shot>();
    const add = (el: HTMLElement, origin: DOMRect) => {
      const shot = shoot(el, origin);
      if (shot) shots.set(el, shot);
      return shot;
    };
    const frame = main.getBoundingClientRect();
    overview.querySelectorAll<HTMLElement>(OVERVIEW).forEach(el => add(el, frame));
    const sheet = standings.getBoundingClientRect();
    for (const el of rail.querySelectorAll<HTMLElement>(RAIL)) {
      if (!add(el, sheet) || el.localName !== 'tr' || el.parentElement!.localName !== 'tbody') continue;
      const row = el.getBoundingClientRect();
      el.querySelectorAll<HTMLElement>(CELLS).forEach(cell => add(cell, row));
    }
    return shots;
  }
  function clear() {
    for (const {el} of items) {
      for (const name of ['translate', 'scale', 'transform-origin', 'opacity', 'position', 'left', 'top', 'width', 'margin', 'display']) el.style.removeProperty(name);
    }
    items = [];
    ghost?.remove();
    ghost = undefined;
    main.classList.remove('morphing');
  }
  function render() {
    const rest = 1 - mix.x;
    for (const {el, dx, dy, k, from, leaving, late} of items) {
      if (leaving) {
        el.style.opacity = String(from * clamp(1 - mix.x / .3));
        continue;
      }
      el.style.translate = `${dx * rest}px ${dy * rest}px`;
      if (k !== 1) el.style.scale = String(1 + (k - 1) * rest);
      // On the red side the travelling elements cross the place of the new ones.
      el.style.opacity = from === 1 ? '' : String(from + (1 - from) * clamp(late ? (mix.x - .78) / .18 : (mix.x - .5) / .45));
    }
    if (ghost) ghost.style.opacity = String(clamp(1 - mix.x / .4));
  }

  // The full table is wider than the sheet it is leaving. A copy fades away
  // in place while the short list appears.
  function leaveTable() {
    const desk = get('.desk', rail);
    if (!desk.classList.contains('board-view')) return;
    const sheet = standings.getBoundingClientRect(), from = rail.getBoundingClientRect(), box = desk.getBoundingClientRect();
    const copy = desk.cloneNode(true) as HTMLElement;
    copy.querySelectorAll('[id]').forEach(el => el.removeAttribute('id'));
    ghost = document.createElement('div');
    ghost.className = 'ghost';
    ghost.inert = true;
    ghost.style.cssText = `left:${from.left - sheet.left}px;top:${from.top - sheet.top}px;width:${from.width}px;height:${from.height}px`;
    copy.style.cssText = `position:absolute;left:${box.left - from.left}px;top:${box.top - from.top}px;width:${box.width}px`;
    ghost.append(copy);
  }

  function apply(change: () => void, collapse: boolean, still: boolean) {
    const before = still ? undefined : survey();
    clear();
    if (before && collapse) leaveTable();
    const plane = overview.getBoundingClientRect(), frame = main.getBoundingClientRect();
    change();
    if (!before) {
      ghost?.remove();
      mix.x = 1;
      return;
    }
    const after = survey();
    const arriving = new Set<Element>();
    for (const [el, now] of after) {
      if (el.parentElement && arriving.has(el.parentElement)) continue;
      const old = ghost && !el.closest('.ranking-header') && rail.contains(el) ? undefined : before.get(el);
      if (!old) {
        arriving.add(el);
        items.push({el, dx: 0, dy: el.localName === 'td' ? 0 : 10, k: 1, from: 0, late: overview.contains(el)});
        continue;
      }
      // Its parts travel on their own.
      if (el.id === 'home' || el.id === 'instrument') continue;
      const dx = old.x - now.x, dy = old.y - now.y, k = old.size / now.size;
      const from = old.text === now.text ? old.alpha : 0;
      if (Math.abs(dx) + Math.abs(dy) < .5 && Math.abs(k - 1) < .005 && from === 1) continue;
      el.style.transformOrigin = '0 100%';
      items.push({el, dx, dy, k, from});
    }
    const gone = new Set<Element>();
    for (const [el, old] of before) {
      if (after.has(el) || !overview.contains(el)) continue;
      gone.add(el);
      if (gone.has(el.parentElement!)) continue;
      el.style.setProperty('display', old.display, 'important');
      Object.assign(el.style, {position: 'absolute', margin: '0', width: `${Math.ceil(old.width) + 1}px`});
      el.style.left = `${old.x + frame.left - plane.left}px`;
      el.style.top = `${old.y + frame.top - plane.top - el.offsetHeight + overview.scrollTop}px`;
      items.push({el, dx: 0, dy: 0, k: 1, from: old.alpha, leaving: true});
    }
    if (ghost) standings.append(ghost);
    main.classList.add('morphing');
    mix.x = mix.v = 0;
    render();
  }

  return {
    apply,
    get busy() { return mix.x !== 1; },
    step(dt: number) {
      if (mix.x === 1) return true;
      const done = advance(mix, dt);
      if (done) clear();
      else render();
      return done;
    },
  };
}

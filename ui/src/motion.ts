import { get } from './shell';
import { advance, type Spring } from './spring';
import { createMorph } from './morph';

export type Focus = 'home' | 'edit' | 'board';
const stop: Record<Focus, number> = {edit: -1, home: 0, board: 1};
const nearest = (p: number): Focus => p > .5 ? 'board' : p < -.5 ? 'edit' : 'home';

// The road never changes shape while it moves: both ends run far enough out
// of view for the widest screen at the smallest scale.
const rest = {x: 427, y: 539};
const entry = {x: -2884, y: 2999.5};
const bend = `M${entry.x} ${entry.y} 622 394 A166 166 0 0 0 `;
function road(compact: boolean, narrow: boolean) {
  if (compact) return bend + '523 94 H-5200';
  // A steeper exit keeps the school name clear on near-square displays.
  return bend + (narrow ? '640 143 l-4000 -4000' : `585 105 l-5400 ${-5400 * 473.4 / 1061}`);
}

export function motion(main: HTMLElement, ask: {focus(mode: Focus): void; preview(mode: Focus): void}) {
  const phone = matchMedia('(max-width: 850px) and (max-aspect-ratio: 3/2), (max-width: 650px), (max-aspect-ratio: 9/10)');
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  const split = get<HTMLButtonElement>('#split'), handle = get<HTMLAnchorElement>('#toBoard');
  const graphic = get('.graphic'), shade = get('.shade'), lane = get('.lane');
  const track = graphic.querySelector<SVGSVGElement>('.track')!, car = graphic.querySelector<SVGSVGElement>('.car')!;
  const line = track.querySelector<SVGPathElement>('#line')!, plate = car.querySelector('#plate')!;
  const overview = get('.overview'), controls = get('.controls'), standings = get('#standings'), editor = get('#editor');
  const morph = createMorph(main);
  const camera: Spring = {x: 0, v: 0, to: 0};
  const start = Math.hypot(rest.x - entry.x, rest.y - entry.y);
  const arrivals: Array<() => void> = [];
  const root = document.documentElement.style;

  let width = 0, height = 0, slant = 0, base = 1, unit = 1, frame = 0, last = 0;
  let edges = {home: 0, board: 0, edit: 0};
  let homeBottom = 0, tuck = 0;
  let lap: {t: number; out: number; back: number; swap?: () => void} | undefined;
  let drag: {id: number; at: number; edge: number; moved: boolean; v: number; time: number; from: Focus} | undefined;
  let dragged = false;

  const mode = () => main.dataset.mode as Focus | 'directory';
  const target = (m: Focus | 'directory') => m === 'directory' ? 1 : stop[m];

  // Everything that costs layout happens here, on resize and on a change of
  // mode. A frame of animation only writes transforms and opacity.
  function layout() {
    const compact = phone.matches;
    width = main.clientWidth;
    height = main.clientHeight;
    if (!width || !height) return;
    slant = compact ? Math.min(width * .035, 22) : width <= 1150 ? width * .032 : Math.min(width * .04, height * .07);
    if (compact) {
      const home = Math.round(height * .735);
      const board = mode() === 'directory' ? 158 : Math.min(Math.max(216, height * .26), height * .46);
      edges = {home, board: Math.round(board), edit: Math.max(home, height - 94)};
    } else edges = {home: width * .715, board: width * .365, edit: width * .801};
    for (const [name, value] of Object.entries({...edges, slant, w: width, h: height})) root.setProperty('--' + name, `${value}px`);
    const bottom = overview.getBoundingClientRect().bottom - main.getBoundingClientRect().top;
    if (mode() === 'home') homeBottom = overview.offsetTop + overview.offsetHeight + (overview.offsetParent as HTMLElement).offsetTop;
    // The road fades out behind the text, however far down that reaches.
    if (mode() !== 'home') root.setProperty('--text', `${controls.getBoundingClientRect().bottom - main.getBoundingClientRect().top}px`);
    if (mode() === 'edit') root.setProperty('--sheet', `${Math.min(bottom, height * .4)}px`);
    const sheetTop = parseFloat(root.getPropertyValue('--sheet')) || height * .2;
    tuck = compact ? edges.home + slant * 3 - sheetTop : edges.home + slant * 2 - editor.offsetLeft;
    base = compact ? Math.min(width, Math.max(height * .2, (edges.home - (homeBottom || height * .4) - 4) / .8))
      : Math.min(width * .55, height * 1.06);
    unit = base / 900;
    track.style.width = `${base}px`;
    car.style.width = `${528 * unit}px`;
    car.style.transformOrigin = `${320 * unit}px ${96 * unit}px`;
    const d = road(compact, width < height * 1.68);
    if (line.getAttribute('d') !== d) line.setAttribute('d', d);
  }
  function view() {
    const compact = phone.matches;
    const rank = Math.max(0, camera.x), edit = Math.max(0, -camera.x);
    const edge = edges.home + (edges.board - edges.home) * rank + (edges.edit - edges.home) * edit;
    const k = 1 - rank * (compact ? .59 : .42) - edit * (compact ? .47 : .55);
    const size = base * k;
    return {
      compact, rank, edit, edge, k, scale: size / 900,
      x: compact ? width - size * .94 : edge * (1 - edit * .67) - size * (.91 - rank * .045),
      y: compact ? edge - size * .75 : (height - 800 * size / 900) * (.53 + rank * .58 + edit * .44),
    };
  }
  function distance() {
    if (!lap) return 0;
    const u = lap.t < .5 ? lap.t / .5 : (lap.t - .5) / .62;
    return lap.t < .5 ? lap.out * u * u : -lap.back * (1 - Math.min(1, u)) ** 3;
  }
  function draw() {
    if (!width || !height) return;
    const {compact, rank, edit, edge, k, scale, x, y} = view();
    const middle = compact ? edge - 22 : edge - 23;
    const place = (at: number) => compact ? `translateY(${at}px)` : `translateX(${at}px)`;
    standings.style.transform = place(edge - slant);
    lane.style.transform = place(edge - slant - (compact ? 9 : 12));
    lane.style.opacity = String(Math.min(1, edit * 8));
    split.style.transform = compact ? `translate(${width / 2 - 40}px,${middle}px)` : `translate(${middle}px,${height / 2 - 42}px)`;
    editor.style.transform = place((1 - edit) * tuck);
    track.style.transform = `translate(${x}px,${y}px) scale(${k})`;
    graphic.style.opacity = compact ? String(Math.max(0, 1 - 1.8 * (rank + edit))) : '';
    shade.style.opacity = compact ? '0' : String(rank + edit);
    const offset = start + 97 * camera.x + distance();
    const p = line.getPointAtLength(offset), q = line.getPointAtLength(offset + 1);
    car.style.transform = `translate(${x + p.x * scale - 320 * unit}px,${y + p.y * scale - 96 * unit}px) rotate(${Math.atan2(q.y - p.y, q.x - p.x)}rad) scale(${k})`;
  }

  function settle() {
    main.classList.remove('moving');
    if (camera.x > -.001) editor.style.visibility = 'hidden';
    for (const done of arrivals.splice(0)) done();
  }
  function tick(now: number) {
    // A slow frame delays the motion instead of skipping part of it.
    const dt = Math.min(.034, last ? (now - last) / 1000 : 1 / 60);
    last = now;
    let still = drag?.moved ? true : advance(camera, dt);
    still = morph.step(dt) && still;
    if (lap) {
      const before = lap.t;
      lap.t += dt;
      if (before < .5 && lap.t >= .5) lap.swap?.();
      if (lap.t >= 1.12) lap = undefined;
      still = false;
    }
    draw();
    frame = still ? 0 : requestAnimationFrame(tick);
    if (still && !drag) settle();
  }
  function wake() {
    if (frame) return;
    last = 0;
    main.classList.add('moving');
    frame = requestAnimationFrame(tick);
  }
  function jump(to: number) {
    Object.assign(camera, {x: to, to, v: 0});
    draw();
    if (!morph.busy) settle();
  }

  function move(next: Focus | 'directory', instant = false) {
    camera.to = target(next);
    if (camera.to < 0 || camera.x < 0) editor.style.visibility = 'visible';
    if (instant || reduced.matches) return jump(camera.to);
    wake();
  }
  // Runs one layout change and hides the seam.
  function change(update: () => void, collapse = false) {
    const still = reduced.matches || !main.hasAttribute('data-ready');
    morph.apply(() => { update(); layout(); }, collapse, still);
    if (!still) wake();
    draw();
  }

  // The car leaves with the old number and comes back with the new one.
  function relay(code?: string) {
    const swap = code === undefined ? undefined : () => { plate.textContent = code; };
    if (reduced.matches || Number(graphic.style.opacity || 1) < .5) {
      swap?.();
      return;
    }
    if (lap && lap.t < .5) {
      lap.swap = swap ?? lap.swap;
      return;
    }
    const {x, y, scale} = view();
    const reach = (step: number) => {
      let s = 0;
      for (; Math.abs(s) < 3200; s += step) {
        const p = line.getPointAtLength(start + 97 * camera.x + s), px = x + p.x * scale, py = y + p.y * scale, m = 330 * scale;
        if (px < -m || px > width + m || py < -m || py > height + m) break;
      }
      return Math.abs(s);
    };
    lap = {t: 0, out: reach(40), back: reach(-40), swap};
    wake();
  }

  const axis = (event: PointerEvent) => phone.matches ? event.clientY : event.clientX;
  const progress = (edge: number) => {
    const {home, board, edit} = edges;
    if (edge < home) return Math.min(1, (home - edge) / (home - board));
    return main.dataset.editor === 'true' ? -Math.min(1, (edge - home) / Math.max(1, edit - home)) : 0;
  };
  function release(event: PointerEvent, cancelled = false) {
    if (!drag || drag.id !== event.pointerId) return;
    const {moved, from} = drag;
    // Holding still before letting go is not a flick.
    const v = event.timeStamp - drag.time > 120 ? 0 : drag.v;
    drag = undefined;
    if (!moved) return;
    dragged = true;
    setTimeout(() => { dragged = false; });
    // A flick lands where it was heading, not where the finger let go.
    camera.v = cancelled ? 0 : v;
    ask.focus(cancelled ? from : nearest(camera.x + camera.v * .2));
  }
  for (const grip of [split, handle] as HTMLElement[]) {
    grip.draggable = false;
    grip.addEventListener('pointerdown', event => {
      if (!event.isPrimary || event.button !== 0 || mode() === 'directory') return;
      drag = {id: event.pointerId, at: axis(event), edge: view().edge, moved: false, v: 0, time: event.timeStamp, from: mode() as Focus};
      // A quick flick leaves the handle before its first move event.
      grip.setPointerCapture(event.pointerId);
    });
    grip.addEventListener('pointermove', event => {
      if (!drag || event.pointerId !== drag.id) return;
      const delta = axis(event) - drag.at;
      if (!drag.moved) {
        if (Math.abs(delta) < 6) return;
        drag.moved = true;
        editor.style.visibility = 'visible';
      }
      const next = progress(drag.edge + delta), seconds = Math.max(.001, (event.timeStamp - drag.time) / 1000);
      drag.v = drag.v * .6 + (next - camera.x) / seconds * .4;
      drag.time = event.timeStamp;
      Object.assign(camera, {x: next, to: next, v: 0});
      if (nearest(next) !== mode()) ask.preview(nearest(next));
      wake();
    });
    grip.addEventListener('pointerup', release);
    grip.addEventListener('pointercancel', event => release(event, true));
  }
  main.addEventListener('click', event => {
    if (!dragged) return;
    event.preventDefault();
    event.stopPropagation();
  }, true);
  split.onclick = () => handle.click();
  split.onkeydown = event => {
    if (!['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(event.key)) return;
    event.preventDefault();
    const open = ['ArrowLeft', 'ArrowUp'].includes(event.key);
    ask.focus(open ? mode() === 'edit' ? 'home' : 'board' : mode() === 'board' ? 'home' : 'edit');
  };

  const resize = () => {
    layout();
    draw();
  };
  const settleResize = () => { if (!morph.busy) resize(); };
  new ResizeObserver(resize).observe(main);
  new ResizeObserver(settleResize).observe(overview);
  phone.addEventListener('change', resize);
  reduced.addEventListener('change', () => move(mode(), true));

  // A full page load continues from where the previous page left the camera.
  const saved = 'raceCamera';
  function resume(from: string | null) {
    const [x, at] = (from ?? '').split(' ').map(Number);
    if (at && Date.now() - at < 8000) camera.x = x!;
    return !!at && Date.now() - at < 8000;
  }
  window.addEventListener('pagehide', () => {
    try { sessionStorage.setItem(saved, `${camera.x} ${Date.now()}`); } catch { /* optional */ }
  });
  window.addEventListener('pageshow', event => {
    if (!event.persisted) return;
    try { resume(sessionStorage.getItem(saved)); } catch { /* optional */ }
    move(mode());
  });

  return {
    move, change, relay,
    /** Runs once the current motion has come to rest. */
    after(done: () => void) { if (frame) arrivals.push(done); else done(); },
    /** Shows the first view; returns whether it continues from another page. */
    open(first: Focus | 'directory') {
      layout();
      let continued = false;
      try {
        continued = resume(sessionStorage.getItem(saved));
        sessionStorage.removeItem(saved);
      } catch { /* optional */ }
      main.setAttribute('data-ready', '');
      draw();
      move(first, !continued);
      return continued && camera.x === target(first);
    },
    plate(code: string) { plate.textContent = code; },
  };
}

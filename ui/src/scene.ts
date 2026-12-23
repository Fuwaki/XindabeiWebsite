// Scene entry point. It progressively takes over the /races hub: the JSON twin
// is fetched, the overlay is rebuilt from it, and the Three.js stage runs behind
// the document. Any failure (no WebGL, ?classic=1, paginated list) leaves the
// server-rendered page untouched.
import { AuthRequired, api } from './api';
import { collectTools, renderRaces } from './overlay';
import { Stage, type StageFrame } from './stage';

interface SceneGlobals {
  scInitScene?: (root?: Document | Element) => void;
  scInitTiming?: (root?: Document | Element) => void;
}

const globals = window as Window & SceneGlobals;

let stage: Stage | null = null;
let mounted = false;
let busy = false;
const applied = { x: 9, y: 9 };

function main(): HTMLElement | null {
  return document.querySelector('main');
}

function isSceneRoute(): boolean {
  const search = new URLSearchParams(location.search);
  if (search.get('classic') === '1' || search.has('p')) return false;
  return location.pathname === '/' || location.pathname === '/races';
}

// Camera state reaches the DOM through custom properties on the overlay host.
// Setting them through the CSSOM stays inside the strict CSP; only inline
// style attributes and <style> blocks are blocked.
function writeFrame(frame: StageFrame): void {
  const host = main();
  if (!host) return;
  if (Math.abs(frame.x - applied.x) > 0.002) {
    applied.x = frame.x;
    host.style.setProperty('--scene-x', frame.x.toFixed(3));
  }
  if (Math.abs(frame.y - applied.y) > 0.002) {
    applied.y = frame.y;
    host.style.setProperty('--scene-y', frame.y.toFixed(3));
  }
}

async function mount(): Promise<void> {
  if (mounted || busy || !isSceneRoute()) return;
  const host = main();
  const canvas = document.getElementById('scene-canvas');
  if (!host || !(canvas instanceof HTMLCanvasElement) || host.dataset.scene) return;
  busy = true;
  let next: Stage | null = null;
  try {
    const { data, me } = await api.races();
    if (!isSceneRoute() || main() !== host) return;
    const tools = collectTools(host);
    canvas.hidden = false;
    try {
      next = new Stage(canvas, writeFrame);
    } catch {
      canvas.hidden = true;
      return;
    }
    const view = renderRaces(data, me, tools);
    if (!isSceneRoute() || main() !== host) {
      next.dispose();
      next = null;
      canvas.hidden = true;
      return;
    }
    host.replaceChildren(view);
    host.dataset.scene = '1';
    document.documentElement.classList.add('scene-on');
    globals.scInitTiming?.(host);
    applied.x = 9;
    applied.y = 9;
    stage = next;
    mounted = true;
    next.start();
  } catch (error) {
    next?.dispose();
    canvas.hidden = true;
    if (!(error instanceof AuthRequired)) console.warn('scene: 保留服务端渲染页面', error);
  } finally {
    busy = false;
  }
}

function unmount(): void {
  if (!mounted && !stage) return;
  mounted = false;
  stage?.dispose();
  stage = null;
  const canvas = document.getElementById('scene-canvas');
  if (canvas) canvas.hidden = true;
  document.documentElement.classList.remove('scene-on');
  const host = main();
  if (host) {
    delete host.dataset.scene;
    host.style.removeProperty('--scene-x');
    host.style.removeProperty('--scene-y');
  }
}

// Called by site.js after a canvas switch or a form result. Sheet content must
// never disturb the stage that lives behind the canvas.
function sync(root?: Document | Element): void {
  if (root instanceof Element && root.closest('#stage-sheet')) return;
  if (isSceneRoute()) void mount();
  else unmount();
}

globals.scInitScene = sync;

if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', () => sync());
else sync();

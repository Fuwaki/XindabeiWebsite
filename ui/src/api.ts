// Backend access layer for the scene frontend.
//
// Reads use the read-only JSON twins under /api, writes reuse the existing
// X-Form protocol (204 + X-Next on success, X-Form-Error + plain text on
// failure) and live leaderboards reuse the existing SSE stream. Nothing here
// parses HTML.

export interface Me {
  id: number;
  name: string;
  role: string;
  temporary: boolean;
  grants: Record<string, boolean> | null;
}

export interface Envelope<T> {
  me: Me | null;
  data: T;
}

export interface Track {
  id: number;
  name: string;
  unit: string;
  asc: boolean;
  count: number;
}

export interface Race {
  id: number;
  title: string;
  details: string;
  start: string;
  end: string;
  min: number;
  max: number;
  fields: string[];
  board: boolean;
  xinda: boolean;
  pending: boolean;
  selfSubmit: boolean;
  publicVideos: boolean;
  submitStart: string;
  submitEnd: string;
  submitLimit: number;
  open: boolean;
  status: string;
  tracks: Track[];
}

export interface Notice {
  id: number;
  title: string;
  created: string;
}

export interface Mine {
  trackId: number;
  title: string;
  track: string;
  team: string;
  captain: boolean;
  board: boolean;
  selfSubmit: boolean;
}

export interface RacesData {
  notices: Notice[] | null;
  mine: Mine[] | null;
  races: Race[];
  prev: number;
  next: number;
  forumEnabled: boolean;
}

export interface BoardRow {
  id: number;
  rank: number;
  team: string;
  members: string;
  score: string;
  value: number;
  video: string;
}

export interface BoardData {
  race: Race;
  track: Track;
  version: number;
  rows: BoardRow[];
}

export interface BoardLink {
  id: number;
  race: string;
  track: string;
  unit: string;
  asc: boolean;
  teams: number;
  scored: number;
}

export interface BoardsData {
  list: BoardLink[];
  prev: number;
  next: number;
}

const JSON_TYPE = 'application/json';

export class ApiError extends Error {
  readonly status: number;

  constructor(status: number, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
  }
}

/** The server redirected to the login page, so this view needs a session. */
export class AuthRequired extends ApiError {
  constructor() {
    super(401, '请先登录');
    this.name = 'AuthRequired';
  }
}

async function failure(res: Response): Promise<string> {
  const text = (await res.text()).trim();
  return text || res.statusText || '请求失败';
}

export async function getJSON<T>(path: string, signal?: AbortSignal): Promise<Envelope<T>> {
  const res = await fetch(path, {
    headers: { Accept: JSON_TYPE },
    credentials: 'same-origin',
    ...(signal ? { signal } : {}),
  });
  if (res.redirected && new URL(res.url).pathname === '/login') throw new AuthRequired();
  if (!res.ok) throw new ApiError(res.status, await failure(res));
  if (!(res.headers.get('Content-Type') ?? '').includes(JSON_TYPE)) {
    throw new ApiError(res.status, '服务器没有返回 JSON');
  }
  return (await res.json()) as Envelope<T>;
}

export const api = {
  races: (page?: number) => getJSON<RacesData>(page && page > 1 ? `/api/races?p=${page}` : '/api/races'),
  boards: (page?: number) => getJSON<BoardsData>(page && page > 1 ? `/api/boards?p=${page}` : '/api/boards'),
  board: (trackId: number) => getJSON<BoardData>(`/api/tracks/${trackId}/board`),
};

/** Signed form token rendered into the page shell by the server. */
export function csrfToken(): string {
  return document.querySelector('meta[name="csrf-token"]')?.getAttribute('content') ?? '';
}

export type SubmitResult = { ok: true; next?: string; page?: Document } | { ok: false; message: string };

/**
 * Posts a form the way site.js does: success is 204 with X-Next, failure is
 * X-Form-Error plus a plain message. The account page answers with itself.
 */
export async function submitForm(form: HTMLFormElement, submitter?: HTMLElement | null): Promise<SubmitResult> {
  const data = new FormData(form);
  if (submitter instanceof HTMLButtonElement && submitter.name) data.append(submitter.name, submitter.value);
  if (!data.has('csrf')) data.set('csrf', csrfToken());
  const multipart = form.enctype === 'multipart/form-data';
  const body: BodyInit = multipart ? data : new URLSearchParams(data as unknown as string[][]);
  // form.action would be the hidden field some forms have by that name.
  const res = await fetch(form.getAttribute('action') || location.href, {
    method: 'POST',
    body,
    headers: { 'X-Form': '1', 'X-CSRF-Token': csrfToken() },
    credentials: 'same-origin',
  });
  const next = res.headers.get('X-Next');
  if (next) return { ok: true, next };
  if (res.ok && res.headers.get('Content-Type')?.includes('text/html')) {
    const page = new DOMParser().parseFromString(await res.text(), 'text/html');
    if (page.querySelector('main')) return { ok: true, page };
  }
  const message = await failure(res);
  if (res.headers.has('X-Form-Error')) return { ok: false, message };
  return { ok: false, message: res.ok ? '提交结果未知，请刷新后确认' : message };
}

/** Payload of one leaderboard event: [teamId, score?, video?, team?, members?]. */
export type BoardUpdate = [number, string?, string?, string?, string?];

export interface BoardHandlers {
  onUpdate(update: BoardUpdate, lastEventId: string): void;
  /** The snapshot is stale; refetch it instead of patching. */
  onReset(): void;
  onState(state: 'open' | 'retry'): void;
}

export function subscribeBoard(trackId: number, version: number, handlers: BoardHandlers): () => void {
  let stream: EventSource;
  let last = String(version), wait = 3000, timer = 0;
  const reset = () => {
    stream.close();
    handlers.onReset();
  };
  const open = () => {
    stream = new EventSource(`/tracks/${trackId}/events?v=${last}`);
    stream.onopen = () => {
      wait = 3000;
      handlers.onState('open');
    };
    stream.onerror = () => {
      handlers.onState('retry');
      // Browsers reconnect after a dropped connection, but give up for good
      // on an error status, such as the proxy's while the server restarts.
      if (stream.readyState !== EventSource.CLOSED) return;
      timer = window.setTimeout(open, wait * (.75 + Math.random() / 2));
      wait = Math.min(wait * 2, 60_000);
    };
    stream.onmessage = (event) => {
      last = event.lastEventId;
      handlers.onUpdate(JSON.parse(event.data) as BoardUpdate, last);
    };
    stream.addEventListener('reset', reset);
  };
  open();
  return () => {
    clearTimeout(timer);
    stream.removeEventListener('reset', reset);
    stream.close();
  };
}

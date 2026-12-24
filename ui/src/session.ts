import { get } from './shell';

// Reuse the signed forms and validation rendered by Go. Only move their
// contents, never the scripts or navigation from the enclosing page.
export interface Loaded { document: Document; url: URL }
async function load(path: string, signal?: AbortSignal): Promise<Loaded> {
  const response = await fetch(path, {mode: 'same-origin', ...(signal ? {signal} : {})});
  if (!response.ok) throw new Error((await response.text()).trim() || '加载失败');
  const document = new DOMParser().parseFromString(await response.text(), 'text/html');
  return {document, url: new URL(response.url)};
}

// A press starts the request; the click that follows uses it. The sheet then
// opens with its content instead of sliding in empty.
let early: {path: string; at: number; page: Promise<Loaded>} | undefined;
export function prefetch(path: string) {
  if (early?.path === path && Date.now() - early.at < 3000) return;
  const page = load(path);
  page.catch(() => {});
  early = {path, at: Date.now(), page};
}
export async function fetchPage(path: string, signal: AbortSignal): Promise<Loaded> {
  const ready = early?.path === path && Date.now() - early.at < 3000 ? early.page : undefined;
  early = undefined;
  return ready ?? load(path, signal);
}

export function mountAccount(desk: HTMLElement, doc: ParentNode, url: URL, next: string) {
  const section = get('.auth-shell section', doc);
  const form = get<HTMLFormElement>('form', section);
  form.classList.add('fm-form');
  form.action = url.pathname === '/register' ? '/register' : `/login?next=${encodeURIComponent(next)}`;
  const heading = get('h1', section);
  const title = document.createElement('h2');
  title.tabIndex = -1;
  title.textContent = heading.textContent;
  heading.replaceWith(title);
  desk.classList.add('fm-desk', 'account-form');
  desk.append(section);
}

// Account errors may contain a new one-use captcha, unlike the plain text
// validation errors returned by the race endpoints.
export async function sendAccount(form: HTMLFormElement) {
  const response = await fetch(form.action, {
    method: 'POST', headers: {'X-Form':'1'}, mode:'same-origin',
    body: new URLSearchParams(new FormData(form) as unknown as string[][]),
  });
  const next = response.headers.get('X-Next');
  if (next) return next;
  const text = await response.text();
  if (!response.headers.get('Content-Type')?.includes('text/html')) throw new Error(text.trim() || '提交失败');
  const doc = new DOMParser().parseFromString(text, 'text/html');
  const challenge = doc.querySelector<HTMLInputElement>('[name=challenge]');
  if (challenge) {
    get<HTMLInputElement>('[name=challenge]', form).value = challenge.value;
    get<HTMLImageElement>('.auth-image img', form).src = get<HTMLImageElement>('.auth-image img', doc).src;
    get<HTMLInputElement>('[name=answer]', form).value = '';
  }
  throw new Error(doc.querySelector('[role=alert]')?.textContent || '提交失败，请刷新后重试');
}

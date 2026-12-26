export interface Surface {
  source: HTMLElement;
  desk: HTMLElement;
  readout(label: string, value: string, unit: string, team: string, summary: string): void;
}

export function get<T extends HTMLElement = HTMLElement>(selector: string, root: ParentNode = document): T {
  return root.querySelector<T>(selector)!;
}

/** Text shown on the display while there is no result yet. */
export const blank = (unit: string) => unit === '秒' ? '--.---' : '--';

export function readout(label: string, value: string, unit: string, team: string, summary: string): void {
  get('#readoutLabel').textContent = label;
  const display = get('#display');
  display.textContent = value;
  display.style.setProperty('--digits', String(Math.max(6, value.length)));
  display.classList.toggle('blank', /^[-–.]+$/.test(value));
  get('.digits').hidden = !value;
  get('.digits span').textContent = unit;
  get('#team').textContent = team;
  get('#summary').textContent = summary;
}

/** Side drawer for navigation and the fallback group picker. */
export function setupPanel() {
  const panel = get<HTMLDialogElement>('#panel');
  const choices = get('#choices');
  // Return moved nodes to their original parents, preserving state and handlers.
  let restore: Array<() => void> = [];
  let leaving = 0;
  const clear = () => {
    clearTimeout(leaving);
    for (const putBack of restore) putBack();
    restore = [];
    choices.replaceChildren();
  };
  panel.addEventListener('close', () => {
    if (panel.open) return;
    // The originals go home at once. The sheet slides away with a copy.
    const copies = Array.from(choices.childNodes, node => node.cloneNode(true) as HTMLElement);
    clear();
    for (const copy of copies) {
      copy.removeAttribute?.('id');
      copy.querySelectorAll?.('[id]').forEach(el => el.removeAttribute('id'));
    }
    choices.replaceChildren(...copies);
    leaving = window.setTimeout(clear, 450);
  });
  get('.close', panel).onclick = () => panel.close();
  panel.onclick = event => {
    const box = panel.getBoundingClientRect();
    if (event.target === panel && (event.clientX < box.left || event.clientX > box.right || event.clientY < box.top || event.clientY > box.bottom)) panel.close();
  };
  return (title: string, ...nodes: HTMLElement[]) => {
    clear();
    for (const node of nodes) {
      if (node.parentElement) {
        const anchor = document.createComment('');
        node.replaceWith(anchor);
        restore.push(() => anchor.replaceWith(node));
      }
      choices.append(node);
    }
    get('#panelTitle').textContent = title;
    if (panel.open) get('.close', panel).focus();
    else panel.showModal();
    choices.scrollTop = 0;
  };
}

/** A menu that opens under the button it belongs to. */
export function setupMenu(trigger: HTMLButtonElement, menu: HTMLElement, fill: () => HTMLElement[]) {
  menu.addEventListener('beforetoggle', event => {
    if ((event as ToggleEvent).newState !== 'open') return;
    menu.replaceChildren(...fill());
    const box = trigger.getBoundingClientRect(), left = Math.max(12, box.left - 18);
    menu.style.left = `${left}px`;
    menu.style.top = `${box.bottom + 6}px`;
    menu.style.maxWidth = `${innerWidth - left - 12}px`;
    menu.style.maxHeight = `${Math.max(180, innerHeight - box.bottom - 24)}px`;
  });
  menu.addEventListener('toggle', event => {
    const open = (event as ToggleEvent).newState === 'open';
    trigger.setAttribute('aria-expanded', String(open));
    if (open) menu.querySelector<HTMLElement>('[aria-pressed=true]')?.focus({preventScroll: true});
  });
}

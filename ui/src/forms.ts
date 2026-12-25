import { blank, type Surface } from './shell';

function heading(id: string, label: string): HTMLHeadingElement {
  const node = document.createElement('h2');
  node.id = id;
  node.tabIndex = -1;
  node.textContent = label;
  return node;
}

function mountSignup(surface: Surface): void {
  const { source, desk } = surface;
  const form = source.querySelector<HTMLFormElement>('form')!;
  const min = form.dataset.min!;
  const max = form.dataset.max!;
  const range = min === max ? max : `${min}–${max}`;

  form.querySelector('.board-title')!.closest('.spread')!.remove();
  form.classList.add('fm-form');
  desk.classList.add('fm-desk', 'fm-signup');
  desk.append(heading('signupTitle', '队伍报名'), form);

  surface.readout('每队人数', range, '人', '队伍报名', '队长填写所有队员信息');
}

function mountSubmit(surface: Surface): void {
  const { source, desk } = surface;
  // The consent form remains available even after the last attempt.
  const form = source.querySelector<HTMLFormElement>('form.submit-form');
  const aside = source.querySelector('aside')!;
  const sections = aside.querySelectorAll<HTMLElement>('section');
  const current = sections[0]!;
  const history = sections[1] ?? null;
  const period = source.querySelector<HTMLElement>('.poster-period')!;
  const statusNode = source.querySelector<HTMLElement>('.poster-stamp')!;
  const empty = source.querySelector<HTMLElement>('.editorial-empty');

  const team = period.dataset.team!;
  const unit = period.dataset.unit!;
  const attempts = period.dataset.attempts!;
  const limit = period.dataset.limit!;
  const status = statusNode.textContent!.trim();
  const summary = `已提交 ${attempts} / ${limit} 次 · ${status}`;

  desk.classList.add('fm-desk', 'fm-submit');
  desk.append(heading('timingTitle', '成绩提交'));

  const meta = document.createElement('div');
  meta.className = 'fm-meta';
  period.classList.add('fm-period');
  statusNode.classList.add('fm-status');
  meta.append(period, statusNode);
  desk.append(meta);
  const progress = aside.querySelector('.review-progress');
  if (progress) desk.append(progress);

  if (form) {
    form.classList.add('fm-form');
    desk.append(form);
  }
  current.classList.add('fm-current');
  desk.append(current);
  if (empty) {
    empty.classList.add('fm-empty');
    desk.append(empty);
  }
  if (history) {
    history.classList.add('fm-history');
    desk.append(history);
  }

  const renderBase = () => surface.readout('当前成绩', period.dataset.score || blank(unit), unit, team, summary);
  let sync: () => void = renderBase;

  if (form) {
    const timing = form.querySelector<HTMLElement>('[data-timing]');
    const scoreInput = form.querySelector<HTMLInputElement>('input[name="score"]');
    if (timing) {
      const output = timing.querySelector<HTMLElement>('.timing-sum output')!;
      const formula = timing.querySelector<HTMLElement>('.timing-sum small')!;
      const suffix = ` ${unit}`;
      sync = () => {
        const text = output.textContent!.trim();
        if (!text || text === '待输入') {
          renderBase();
          return;
        }
        if (!text.endsWith(suffix)) {
          surface.readout('本次计时', blank(unit), unit, team, `${text} · ${summary}`);
          return;
        }
        const value = text.slice(0, -suffix.length);
        const detail = formula.textContent!.trim();
        surface.readout('本次计时', value, unit, team, detail ? `${detail} · ${summary}` : summary);
      };
    } else if (scoreInput) {
      sync = () => {
        const value = scoreInput.value;
        if (!value) {
          renderBase();
          return;
        }
        surface.readout('本次计时', value, unit, team, summary);
      };
    }
    form.addEventListener('input', sync);
    form.addEventListener('change', sync);
  }

  period.addEventListener('form-refresh', sync);
  sync();
}

export function mountForm(surface: Surface, mode: 'signup' | 'submit'): void {
  if (mode === 'signup') mountSignup(surface);
  else mountSubmit(surface);
}

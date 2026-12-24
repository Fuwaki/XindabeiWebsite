'use strict';
window.scInitTiming = (root = document) => {
  for (const box of root.querySelectorAll('[data-timing]')) {
    if (box.dataset.timingInit) continue;
    box.dataset.timingInit = '1';
    const raw = box.querySelector('[name=raw_seconds]');
    const result = box.querySelector('output');
    const formula = box.querySelector('.timing-sum small');
    const options = [...box.querySelectorAll('[data-delta]')];
    const seconds = ms => (ms / 1000).toFixed(3);
    function calculate() {
      raw.setCustomValidity('');
      let delta = 0, valid = true;
      const terms = [];
      for (const item of options) {
        const count = item.dataset.count && box.querySelector('[name="' + item.dataset.count + '"]');
        if (count) {
          count.disabled = !item.checked;
          count.parentElement.hidden = !item.checked;
        }
        if (!item.checked) continue;
        const n = count ? count.valueAsNumber : 1;
        if (!Number.isSafeInteger(n) || n < 1) valid = false;
        const change = Number(item.dataset.delta);
        terms.push((change < 0 ? ' − ' : ' + ') + Math.abs(change) + (n > 1 ? ' × ' + n : ''));
        delta += n * change;
      }
      formula.textContent = '';
      if (!raw.value || !raw.validity.valid || !valid) {
        result.textContent = !valid ? '次数须为正整数' : raw.value ? '请核对用时' : '待输入';
        return;
      }
      const ms = Math.round(raw.valueAsNumber * 1000);
      const total = ms + delta * 1000;
      if (total <= 0 || total > 999999999999) {
        result.textContent = '请核对加减秒';
        raw.setCustomValidity('最终用时必须大于零且在有效范围内');
        return;
      }
      result.textContent = seconds(total) + ' 秒';
      formula.textContent = seconds(ms) + terms.join('') + ' = ' + seconds(total) + ' 秒';
    }
    box.addEventListener('input', calculate);
    box.addEventListener('change', calculate);
    box.addEventListener('timing-refresh', calculate);
    calculate();
  }
};
window.scInitTiming(document);
window.addEventListener('pageshow', () => {
  for (const box of document.querySelectorAll('[data-timing]')) box.dispatchEvent(new Event('timing-refresh'));
});

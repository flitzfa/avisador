// Puente con Go (Wails) y utilidades de UI compartidas.

const ready = new Promise((resolve) => {
  const check = () => (window.go?.main?.App && window.runtime ? resolve(window.go.main.App) : setTimeout(check, 20));
  check();
});

export const call = async (method, ...args) => (await ready)[method](...args);

export const onState = async (fn) => {
  await ready;
  window.runtime.EventsOn('state', fn);
};

export const errText = (e) => (typeof e === 'string' ? e : e?.message || String(e));

const ESC = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' };
export const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ESC[c]);

export const fmtPhone = (p) => (p ? '+' + p : '');

const modal = document.getElementById('modal');

// openModal muestra el diálogo propio (nunca confirm/alert). onOk(modal) corre al confirmar;
// si lanza, el error se muestra en línea y el modal queda abierto. Resuelve true/false.
export function openModal({ title, html, ok = 'Aceptar', cancel = 'Cancelar', danger = false, onOk }) {
  return new Promise((resolve) => {
    modal.innerHTML = `
      <form method="dialog">
        <div class="modal-body">
          <h2>${esc(title)}</h2>
          ${html}
          <p class="error" data-error role="alert"></p>
        </div>
        <div class="modal-foot">
          <button type="submit" class="btn ${danger ? 'danger solid' : 'primary'}" data-ok>${esc(ok)}</button>
          <button type="button" class="btn" data-cancel>${esc(cancel)}</button>
        </div>
      </form>`;
    const form = modal.querySelector('form');
    const errEl = modal.querySelector('[data-error]');
    const okBtn = modal.querySelector('[data-ok]');
    let done = false;
    const close = (v) => { if (done) return; done = true; modal.close(); resolve(v); };
    modal.querySelector('[data-cancel]').onclick = () => close(false);
    modal.oncancel = (e) => { e.preventDefault(); close(false); };
    form.onsubmit = async (e) => {
      e.preventDefault();
      errEl.textContent = '';
      okBtn.disabled = true;
      try {
        if (onOk) await onOk(modal);
        close(true);
      } catch (err) {
        errEl.textContent = errText(err);
      } finally {
        okBtn.disabled = false;
      }
    };
    modal.showModal();
    (modal.querySelector('input') || okBtn).focus();
  });
}

export const confirmModal = (title, text, ok, danger = true) =>
  openModal({ title, html: `<p class="muted">${esc(text)}</p>`, ok, danger });

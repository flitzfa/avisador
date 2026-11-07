// Editor de pasos reutilizable (Comandos y Programados).
import { call, esc, errText } from './api.js';

export const VARS = [
  ['{nombre}', 'Nombre de quien mandó el mensaje'],
  ['{texto}', 'Lo que escribió después del disparador'],
  ['{fecha}', 'Fecha de hoy (dd/mm/aaaa)'],
  ['{hora}', 'Hora actual (hh:mm)'],
  ['{resultado}', 'Lo que devolvió el último paso URL'],
];

const KINDS = {
  text: ['💬', 'Mensaje de texto'],
  file: ['📎', 'Archivo'],
  http: ['🌐', 'Consultar una URL'],
};

export function newStep(kind) {
  const Config = { text: { options: [''] }, file: { path: '', caption: '' }, http: { method: 'GET', url: '', body: '', jsonPath: '' } }[kind];
  return { ID: 0, Kind: kind, Config };
}

// insertAtCaret pone text en el cursor (o reemplaza la selección) y avisa con un evento input.
export function insertAtCaret(field, text) {
  const s = field.selectionStart ?? field.value.length;
  const e = field.selectionEnd ?? s;
  field.value = field.value.slice(0, s) + text + field.value.slice(e);
  field.selectionStart = field.selectionEnd = s + text.length;
  field.focus();
  field.dispatchEvent(new Event('input', { bubbles: true }));
}

const fileName = (p) => String(p || '').split(/[\\/]/).pop();

function fieldsHTML(st, i) {
  const c = st.Config;
  const id = (n) => `st-${i}-${n}`;
  if (st.Kind === 'text') {
    return `
      <div class="field">
        <span class="label">Respuesta</span>
        ${c.options.map((o, j) => `
          <div class="opt-row">
            <textarea class="input area" rows="2" data-var data-opt="${j}" aria-label="Opción ${j + 1}" placeholder="Escribí lo que va a responder el bot">${esc(o)}</textarea>
            ${c.options.length > 1 ? `<button type="button" class="btn subtle icon-btn" data-delopt="${j}" aria-label="Quitar opción ${j + 1}" title="Quitar opción">✕</button>` : ''}
          </div>`).join('')}
        <div><button type="button" class="btn subtle" data-addopt>+ opción</button></div>
        ${c.options.length > 1 ? '<span class="hint">Con varias opciones, el bot elige una al azar.</span>' : ''}
      </div>`;
  }
  if (st.Kind === 'file') {
    return `
      <div class="field">
        <span class="label">Archivo</span>
        <div class="file-row">
          <button type="button" class="btn" data-pick>Elegir archivo…</button>
          <span class="${c.path ? 'selectable' : 'muted'}" data-filename>${c.path ? '📎 ' + esc(fileName(c.path)) : 'Ningún archivo elegido'}</span>
        </div>
        <span class="hint">Se guarda una copia en la carpeta datos\\archivos.</span>
        <p class="error" data-pickerr role="alert"></p>
      </div>
      <div class="field">
        <label for="${id('cap')}">Texto que acompaña (opcional)</label>
        <input id="${id('cap')}" class="input" data-var data-k="caption" value="${esc(c.caption)}">
      </div>`;
  }
  return `
    <div class="http-row">
      <div class="field">
        <label for="${id('m')}">Método</label>
        <select id="${id('m')}" class="input" data-k="method">
          ${['GET', 'POST'].map((m) => `<option ${c.method === m ? 'selected' : ''}>${m}</option>`).join('')}
        </select>
      </div>
      <div class="field grow">
        <label for="${id('u')}">URL</label>
        <input id="${id('u')}" class="input" data-var data-k="url" value="${esc(c.url)}" placeholder="https://wttr.in/{texto}?format=3" spellcheck="false">
      </div>
    </div>
    ${c.method === 'POST' ? `
    <div class="field">
      <label for="${id('b')}">Cuerpo</label>
      <textarea id="${id('b')}" class="input area" rows="3" data-var data-k="body" spellcheck="false">${esc(c.body)}</textarea>
    </div>` : ''}
    <div class="field">
      <label for="${id('j')}">Campo del JSON (opcional)</label>
      <input id="${id('j')}" class="input" data-k="jsonPath" value="${esc(c.jsonPath)}" placeholder="current.temp" spellcheck="false" aria-describedby="${id('jh')}">
      <span id="${id('jh')}" class="hint">La respuesta queda en {resultado} para los pasos siguientes. Si es JSON, podés quedarte con un solo campo.</span>
    </div>`;
}

// renderSteps dibuja y mantiene la lista de pasos; muta steps en el lugar y llama onChange() en cada cambio.
export function renderSteps(container, steps, onChange, { hideVars = [] } = {}) {
  let lastField = null;

  const draw = () => {
    container.innerHTML = `
      <ol class="step-list">
        ${steps.map((st, i) => `
          <li class="step-card" data-i="${i}">
            <div class="step-head">
              <span class="step-icon" aria-hidden="true">${KINDS[st.Kind]?.[0] || '❔'}</span>
              <h3>Paso ${i + 1} · ${esc(KINDS[st.Kind]?.[1] || st.Kind)}</h3>
              <span class="step-tools">
                <button type="button" class="btn subtle icon-btn" data-move="-1" ${i === 0 ? 'disabled' : ''} aria-label="Subir paso ${i + 1}" title="Subir">↑</button>
                <button type="button" class="btn subtle icon-btn" data-move="1" ${i === steps.length - 1 ? 'disabled' : ''} aria-label="Bajar paso ${i + 1}" title="Bajar">↓</button>
                <button type="button" class="btn subtle icon-btn danger" data-del aria-label="Borrar paso ${i + 1}" title="Borrar paso">✕</button>
              </span>
            </div>
            ${KINDS[st.Kind] ? fieldsHTML(st, i) : '<p class="muted">Tipo de paso desconocido.</p>'}
          </li>`).join('')}
      </ol>
      ${steps.length ? '' : '<p class="muted">Todavía no hay pasos. Agregá uno para decir qué hace el comando.</p>'}
      <div class="add-step">
        <button type="button" class="btn" data-addmenu aria-haspopup="true" aria-expanded="false">+ Agregar paso</button>
        <div class="menu" role="menu" hidden>
          ${Object.entries(KINDS).map(([k, [ic, label]]) => `<button type="button" role="menuitem" class="menu-item" data-add="${k}"><span aria-hidden="true">${ic}</span>${label}</button>`).join('')}
        </div>
      </div>
      <div class="vars">
        <span class="small">Variables (se insertan donde está el cursor):</span>
        ${VARS.filter(([v]) => !hideVars.includes(v)).map(([v, d]) => `<button type="button" class="chip" data-chip="${v}" title="${esc(d)}" aria-label="Insertar ${v}: ${esc(d)}">${v}</button>`).join('')}
      </div>`;
    lastField = null;
  };

  const structural = (fn) => { fn(); draw(); onChange(); };

  container.onfocusin = (e) => { if (e.target.matches('[data-var]')) lastField = e.target; };

  container.oninput = (e) => {
    const t = e.target;
    const card = t.closest('.step-card');
    if (!card) return;
    const c = steps[+card.dataset.i].Config;
    if (t.dataset.opt !== undefined) c.options[+t.dataset.opt] = t.value;
    else if (t.dataset.k) c[t.dataset.k] = t.value;
    else return;
    onChange();
  };

  container.onchange = (e) => {
    const t = e.target;
    if (t.dataset.k === 'method') structural(() => (steps[+t.closest('.step-card').dataset.i].Config.method = t.value));
  };

  // mousedown en un chip no debe sacarle el foco al campo
  container.onmousedown = (e) => { if (e.target.closest('[data-chip]')) e.preventDefault(); };

  container.onclick = async (e) => {
    const b = e.target.closest('button');
    if (!b) return;
    const menu = container.querySelector('.menu');
    if (b.dataset.chip) {
      // el chip no roba el foco (mousedown), así que el campo activo es el destino; si no, el último enfocado
      const a = document.activeElement;
      const f = a?.matches?.('[data-var]') && container.contains(a) ? a
        : lastField && container.contains(lastField) ? lastField : container.querySelector('[data-var]');
      if (f) insertAtCaret(f, b.dataset.chip);
      return;
    }
    if (b.hasAttribute('data-addmenu')) {
      menu.hidden = !menu.hidden;
      b.setAttribute('aria-expanded', String(!menu.hidden));
      if (!menu.hidden) menu.querySelector('button').focus();
      return;
    }
    if (b.dataset.add) return structural(() => steps.push(newStep(b.dataset.add)));
    const card = b.closest('.step-card');
    if (!card) return;
    const i = +card.dataset.i;
    const st = steps[i];
    if (b.dataset.move) {
      const j = i + +b.dataset.move;
      return structural(() => ([steps[i], steps[j]] = [steps[j], steps[i]]));
    }
    if (b.hasAttribute('data-del')) return structural(() => steps.splice(i, 1));
    if (b.hasAttribute('data-addopt')) {
      structural(() => st.Config.options.push(''));
      container.querySelector(`.step-card[data-i="${i}"] [data-opt="${st.Config.options.length - 1}"]`)?.focus();
      return;
    }
    if (b.dataset.delopt) return structural(() => st.Config.options.splice(+b.dataset.delopt, 1));
    if (b.hasAttribute('data-pick')) {
      const err = card.querySelector('[data-pickerr]');
      err.textContent = '';
      b.disabled = true;
      try {
        const name = await call('PickFile');
        if (name) structural(() => (st.Config.path = name));
      } catch (ex) {
        err.textContent = errText(ex);
      } finally {
        b.disabled = false;
      }
    }
  };

  container.onkeydown = (e) => {
    if (e.key === 'Escape') {
      const menu = container.querySelector('.menu');
      if (!menu.hidden) { menu.hidden = true; container.querySelector('[data-addmenu]').focus(); }
    }
  };

  draw();
}

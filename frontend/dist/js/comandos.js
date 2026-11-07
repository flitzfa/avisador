import { call, esc, errText, openModal, confirmModal, allowHTML, readAllow } from './api.js';
import { renderSteps, newStep, insertAtCaret, VARS } from './steps.js';

const MATCH = [
  ['exact', 'Mensaje exacto'],
  ['prefix', 'Empieza con (el resto queda en {texto})'],
  ['contains', 'Contiene el disparador'],
];
const SCOPE = [
  ['both', 'Chats privados y grupos'],
  ['private', 'Solo chats privados'],
  ['groups', 'Solo grupos'],
];

let el = null;
let cmds = [];
let sys = [];
let users = [];
let draft = null;
let snap = '';

export const newCommand = () => ({
  ID: 0, Name: '', Trigger: '', Match: 'exact', Scope: 'both', Enabled: true, AllowAll: true, AllowUserIDs: [], Steps: [newStep('text')],
});

// normalize copia un comando del backend y rellena los null que manda Go (slices vacíos, Config faltante).
export function normalize(c) {
  const d = JSON.parse(JSON.stringify(c));
  d.AllowUserIDs = d.AllowUserIDs || [];
  d.Steps = (d.Steps || []).map((s) => {
    const base = newStep(s.Kind).Config || {};
    const cfg = { ...base, ...(s.Config || {}) };
    if (s.Kind === 'text' && !(cfg.options || []).length) cfg.options = [''];
    return { ...s, Config: cfg };
  });
  return d;
}

// buildPayload arma el store.Command que se manda a Go; lanza un Error con un mensaje para la UI si falta algo.
export function buildPayload(d) {
  const Steps = d.Steps.map((s, i) => {
    const c = s.Config;
    const n = i + 1;
    if (s.Kind === 'text') {
      const options = c.options.filter((o) => o.trim());
      if (!options.length) throw new Error(`El paso ${n} no tiene texto.`);
      return { ID: s.ID, Kind: s.Kind, Config: { options } };
    }
    if (s.Kind === 'file') {
      if (!c.path) throw new Error(`En el paso ${n} falta elegir el archivo.`);
      return { ID: s.ID, Kind: s.Kind, Config: { path: c.path, caption: c.caption } };
    }
    if (s.Kind === 'http') {
      const url = c.url.trim();
      if (!url) throw new Error(`En el paso ${n} falta la URL.`);
      return { ID: s.ID, Kind: s.Kind, Config: { method: c.method, url, body: c.method === 'POST' ? c.body : '', jsonPath: c.jsonPath.trim() } };
    }
    return s;
  });
  return {
    ID: d.ID, Name: d.Name.trim(), Trigger: d.Trigger.trim(), Match: d.Match, Scope: d.Scope, Enabled: d.Enabled,
    AllowAll: d.AllowAll, AllowUserIDs: d.AllowAll ? [] : d.AllowUserIDs, Steps,
  };
}

export const isDirty = () => !!draft && JSON.stringify(draft) !== snap;

const discard = () => confirmModal('¿Descartar cambios?', 'Tenés cambios sin guardar en este comando.', 'Descartar cambios');

// canLeave lo usa main.js antes de cambiar de sección.
export const canLeave = async () => !isDirty() || discard();

// Los integrados tienen ID de texto (echo, sticker, help); los de Mis comandos, numérico.
const isSys = (c) => typeof c?.ID === 'string';
const sysDef = (id) => sys.find((s) => s.ID === id);

// normalizeSys pasa el DTO de Go a un borrador editable (Texts como objeto clave → valor).
export function normalizeSys(s) {
  return {
    ID: s.ID, Enabled: s.Enabled, AllowAll: s.AllowAll, AllowUserIDs: [...(s.AllowUserIDs || [])],
    Name: s.Name, Description: s.Description, Aliases: [...(s.Aliases || [])], Scope: s.Scope || 'both',
    Texts: Object.fromEntries((s.Texts || []).map((t) => [t.Key, t.Value])),
  };
}

// buildSysPayload arma el store.SystemCommand para SaveSystemCommand.
export const buildSysPayload = (d) => ({
  ID: d.ID, Enabled: d.Enabled, AllowAll: d.AllowAll, AllowUserIDs: d.AllowAll ? [] : d.AllowUserIDs,
  Name: d.Name.trim(), Description: d.Description.trim(), Aliases: d.Aliases, Scope: d.Scope, Texts: { ...d.Texts },
});

function setDraft(c) {
  draft = !c ? null : isSys(c) ? normalizeSys(c) : normalize(c);
  snap = JSON.stringify(draft);
}

export async function mount(container) {
  el = container;
  draft = null;
  el.innerHTML = `
    <div class="page page-wide">
      <div class="page-head">
        <div><h1>Comandos</h1><p class="muted">Lo que el bot responde cuando alguien le escribe un disparador.</p></div>
        <button class="btn primary" data-new hidden>
          <svg viewBox="0 0 20 20" aria-hidden="true"><path d="M10 4v12M4 10h12"/></svg>Nuevo comando</button>
      </div>
      <div data-body><div class="empty"><div class="spinner" role="status" aria-label="Cargando"></div></div></div>
      <p class="alert" data-err hidden role="alert"></p>
    </div>`;
  el.querySelector('[data-new]').onclick = () => select(newCommand());
  try {
    [cmds, users, sys] = await Promise.all([call('ListCommands'), call('ListUsers'), call('ListSystemCommands')]);
    cmds ||= [];
    users ||= [];
    sys ||= [];
  } catch (ex) {
    const err = el.querySelector('[data-err]');
    err.hidden = false;
    err.textContent = errText(ex);
    el.querySelector('[data-body]').innerHTML = '';
    return;
  }
  setDraft(cmds[0] || null);
  draw();
}

async function select(c) {
  if (isDirty() && !(await discard())) return;
  setDraft(c);
  draw();
  el.querySelector('#c-name')?.focus();
}

function draw() {
  const body = el.querySelector('[data-body]');
  el.querySelector('[data-new]').hidden = !draft;
  body.innerHTML = `
    <div class="cmd-layout">
      <nav class="card cmd-list" aria-label="Comandos" data-list></nav>
      <div class="stack" data-editor></div>
    </div>`;
  drawList();
  if (!draft) {
    el.querySelector('[data-editor]').innerHTML = `<section class="card"><div class="empty">
      <svg viewBox="0 0 40 40" aria-hidden="true"><path d="M8 8h24a2 2 0 0 1 2 2v16a2 2 0 0 1-2 2H18l-8 6v-6H8a2 2 0 0 1-2-2V10a2 2 0 0 1 2-2Z"/><path d="M14 16h12M14 21h8"/></svg>
      <h3>Todavía no hay comandos</h3>
      <p>Creá tu primer comando: por ejemplo, que el bot conteste el clima cuando alguien escribe <b>!clima</b>.</p>
      <button class="btn primary" data-create>Crear comando</button></div></section>`;
    body.querySelector('[data-create]').onclick = () => select(newCommand());
    return;
  }
  if (isSys(draft)) drawSysEditor();
  else drawEditor();
}

const status = (on) => (on ? '<span class="badge">Activo</span>' : '<span class="badge off">Pausado</span>');

function drawList() {
  const list = el.querySelector('[data-list]');
  const cur = draft?.ID;
  list.innerHTML = `<h3 class="cmd-group">Integrados</h3>` +
    sys.map((s) => `
      <button class="cmd-item" data-sys="${esc(s.ID)}" ${s.ID === cur ? 'aria-current="true"' : ''}>
        <span class="cmd-name">${esc(s.Name)} <span class="badge sys">Integrado</span></span>
        <span class="cmd-meta"><code>${esc((s.Aliases || [])[0])}</code>${status(s.Enabled)}</span>
      </button>`).join('') +
    `<h3 class="cmd-group">Mis comandos</h3>` +
    (cur === 0 ? `<button class="cmd-item" aria-current="true"><span class="cmd-name">Comando nuevo</span><span class="small">Sin guardar</span></button>` : '') +
    cmds.map((c) => `
      <button class="cmd-item" data-id="${c.ID}" ${c.ID === cur ? 'aria-current="true"' : ''}>
        <span class="cmd-name">${esc(c.Name)}</span>
        <span class="cmd-meta"><code>${esc(c.Trigger)}</code>${status(c.Enabled)}</span>
      </button>`).join('') +
    (!cmds.length && cur !== 0 ? '<p class="small cmd-empty">Todavía no hay comandos.</p>' : '');
  list.querySelectorAll('[data-id]').forEach((b) => (b.onclick = () => {
    if (+b.dataset.id !== cur) select(cmds.find((c) => c.ID === +b.dataset.id));
  }));
  list.querySelectorAll('[data-sys]').forEach((b) => (b.onclick = () => {
    if (b.dataset.sys !== cur) select(sysDef(b.dataset.sys));
  }));
}

const SYS_VARS = VARS.filter(([v]) => v !== '{resultado}');

function drawSysEditor() {
  const d = draft;
  const def = sysDef(d.ID);
  const ed = el.querySelector('[data-editor]');
  const opts = SCOPE.map(([k, l]) => `<option value="${k}" ${k === d.Scope ? 'selected' : ''}>${esc(l)}</option>`).join('');
  ed.innerHTML = `
    <form class="card stack" data-form novalidate>
      <div class="editor-head">
        <h2>${esc(def.Name)} <span class="badge sys">Integrado</span></h2>
        <span class="small" data-dirty hidden>Cambios sin guardar</span>
        <span class="muted" id="c-en-label">Habilitado</span>
        <button type="button" class="switch" role="switch" aria-checked="${d.Enabled}" aria-labelledby="c-en-label" data-enabled></button>
      </div>
      <div class="grid-2">
        <div class="field">
          <label for="c-name">Nombre</label>
          <input id="c-name" class="input" maxlength="60" autocomplete="off" data-f="Name" value="${esc(d.Name)}" placeholder="${esc(def.DefaultName)}">
        </div>
        <div class="field">
          <label for="c-scope">Dónde responde</label>
          <select id="c-scope" class="input" data-f="Scope">${opts}</select>
        </div>
      </div>
      <div class="field">
        <label for="c-desc">Descripción</label>
        <input id="c-desc" class="input" maxlength="200" autocomplete="off" data-f="Description" value="${esc(d.Description)}" placeholder="${esc(def.DefaultDescription)}">
      </div>
      <div class="field">
        <label for="c-addalias">Disparadores</label>
        <div class="alias-row" data-aliases></div>
        <input id="c-addalias" class="input mono" maxlength="30" autocomplete="off" spellcheck="false" data-addalias placeholder="Agregar disparador" aria-describedby="c-alias-hint">
        <span id="c-alias-hint" class="hint">Escribilo y apretá Enter. El primero es el que aparece en la ayuda.</span>
      </div>
      ${allowHTML('c', d.AllowAll, d.AllowUserIDs, users)}
      <fieldset class="stack sys-texts" data-texts>
        <legend class="label">Respuestas</legend>
        ${def.Texts.map((t) => `
          <div class="field">
            <label for="t-${esc(t.Key)}">${esc(t.Label)}</label>
            <textarea id="t-${esc(t.Key)}" class="input area" rows="2" maxlength="1000" data-t="${esc(t.Key)}" placeholder="${esc(t.Default)}">${esc(d.Texts[t.Key])}</textarea>
          </div>`).join('')}
        <div class="vars">
          <span class="small">Variables (se insertan donde está el cursor):</span>
          ${SYS_VARS.map(([v, desc]) => `<button type="button" class="chip" data-chip="${v}" title="${esc(desc)}" aria-label="Insertar ${v}: ${esc(desc)}">${v}</button>`).join('')}
        </div>
      </fieldset>
      <p class="error" data-saveerr role="alert"></p>
      <div class="form-foot">
        <button type="submit" class="btn primary" data-save>Guardar</button>
        <button type="button" class="btn subtle" data-reset>Restaurar por defecto</button>
      </div>
    </form>`;

  const form = ed.querySelector('[data-form]');
  const dirtyEl = ed.querySelector('[data-dirty]');
  const changed = () => { dirtyEl.hidden = !isDirty(); };
  const box = ed.querySelector('[data-aliases]');
  const addIn = ed.querySelector('[data-addalias]');
  const drawAliases = () => {
    box.innerHTML = draft.Aliases.map((a, i) => `
      <span class="alias-chip"><code>${esc(a)}</code><button type="button" class="btn subtle icon-btn" data-rm="${i}" aria-label="Quitar ${esc(a)}" title="Quitar">✕</button></span>`).join('') ||
      '<span class="small">Sin disparadores: agregá al menos uno.</span>';
  };
  const addAlias = () => {
    const v = addIn.value.trim();
    addIn.value = '';
    if (!v || draft.Aliases.some((a) => a.toLowerCase() === v.toLowerCase())) return;
    draft.Aliases.push(v);
    drawAliases();
    changed();
  };
  drawAliases();
  box.onclick = (e) => {
    const b = e.target.closest('[data-rm]');
    if (!b) return;
    draft.Aliases.splice(+b.dataset.rm, 1);
    drawAliases();
    changed();
    addIn.focus();
  };
  addIn.onkeydown = (e) => { if (e.key === 'Enter') { e.preventDefault(); addAlias(); } };

  form.oninput = form.onchange = (e) => {
    const t = e.target;
    if (t.dataset.f) draft[t.dataset.f] = t.value;
    else if (t.dataset.t) draft.Texts[t.dataset.t] = t.value;
    else if (t.closest('[data-allow]')) Object.assign(draft, readAllow(t.closest('[data-allow]')));
    else return;
    changed();
  };
  ed.querySelector('[data-enabled]').onclick = (e) => {
    draft.Enabled = !draft.Enabled;
    e.currentTarget.setAttribute('aria-checked', String(draft.Enabled));
    changed();
  };
  // Chips de variables: van al último textarea de Respuestas enfocado (el chip no roba el foco).
  const texts = ed.querySelector('[data-texts]');
  let lastField = null;
  texts.onfocusin = (e) => { if (e.target.dataset.t) lastField = e.target; };
  texts.onmousedown = (e) => { if (e.target.closest('[data-chip]')) e.preventDefault(); };
  texts.onclick = (e) => {
    const b = e.target.closest('[data-chip]');
    if (b) insertAtCaret(lastField || texts.querySelector('[data-t]'), b.dataset.chip);
  };

  const reload = async () => {
    sys = (await call('ListSystemCommands')) || [];
    setDraft(sysDef(d.ID));
    draw();
  };
  form.onsubmit = async (e) => {
    e.preventDefault();
    if (addIn.value.trim()) addAlias(); // lo que quedó escrito sin Enter también cuenta
    const err = ed.querySelector('[data-saveerr]');
    const btn = ed.querySelector('[data-save]');
    err.textContent = '';
    btn.disabled = true;
    try {
      await call('SaveSystemCommand', buildSysPayload(draft));
      await reload();
    } catch (ex) {
      err.textContent = errText(ex);
      btn.disabled = false;
    }
  };
  ed.querySelector('[data-reset]').onclick = async () => {
    const ok = await openModal({
      title: '¿Restaurar por defecto?',
      html: `<p class="muted">El nombre, la descripción, los disparadores, dónde responde y las respuestas de <b>${esc(def.Name)}</b> vuelven a como venían. Se mantienen si está activado y quién puede usarlo.</p>`,
      ok: 'Restaurar',
      onOk: () => call('ResetSystemCommand', d.ID),
    });
    if (ok) await reload();
  };
}

function drawEditor() {
  const d = draft;
  const ed = el.querySelector('[data-editor]');
  const opts = (list, v) => list.map(([k, l]) => `<option value="${k}" ${k === v ? 'selected' : ''}>${esc(l)}</option>`).join('');
  ed.innerHTML = `
    <form class="card stack" data-form novalidate>
      <div class="editor-head">
        <h2>${d.ID ? esc(d.Name) : 'Nuevo comando'}</h2>
        <span class="small" data-dirty hidden>Cambios sin guardar</span>
        <span class="muted" id="c-en-label">Habilitado</span>
        <button type="button" class="switch" role="switch" aria-checked="${d.Enabled}" aria-labelledby="c-en-label" data-enabled></button>
      </div>
      <div class="grid-2">
        <div class="field">
          <label for="c-name">Nombre</label>
          <input id="c-name" class="input" maxlength="60" autocomplete="off" data-f="Name" value="${esc(d.Name)}" placeholder="Clima">
        </div>
        <div class="field">
          <label for="c-trigger">Disparador</label>
          <input id="c-trigger" class="input mono" maxlength="60" autocomplete="off" spellcheck="false" data-f="Trigger" value="${esc(d.Trigger)}" placeholder="!clima" aria-describedby="c-trigger-hint">
          <span id="c-trigger-hint" class="hint">Lo que tiene que escribir la persona.</span>
        </div>
        <div class="field">
          <label for="c-match">Coincidencia</label>
          <select id="c-match" class="input" data-f="Match">${opts(MATCH, d.Match)}</select>
        </div>
        <div class="field">
          <label for="c-scope">Dónde responde</label>
          <select id="c-scope" class="input" data-f="Scope">${opts(SCOPE, d.Scope)}</select>
        </div>
      </div>
      ${allowHTML('c', d.AllowAll, d.AllowUserIDs, users)}
      <div class="field">
        <span class="label">Pasos</span>
        <div data-steps></div>
      </div>
      <p class="error" data-saveerr role="alert"></p>
      <div class="form-foot">
        <button type="submit" class="btn primary" data-save>Guardar</button>
        ${d.ID ? '<button type="button" class="btn subtle danger" data-delete>Borrar comando</button>' : ''}
      </div>
    </form>
    <section class="card stack" aria-labelledby="t-title">
      <div><h3 id="t-title">Probar</h3><p class="small">Corre el comando tal como está ahora (sin guardarlo), como si lo mandaras vos. No se envía nada por WhatsApp.</p></div>
      <form class="test-row" data-testform>
        <input class="input grow" data-testin aria-label="Mensaje de prueba" autocomplete="off" placeholder="${esc(d.Trigger || '!comando')}">
        <button type="submit" class="btn">Probar</button>
      </form>
      <div class="chat" data-testout aria-live="polite" hidden></div>
    </section>`;

  const form = ed.querySelector('[data-form]');
  const dirtyEl = ed.querySelector('[data-dirty]');
  const changed = () => { dirtyEl.hidden = !isDirty(); };

  form.oninput = form.onchange = (e) => {
    const t = e.target;
    if (t.dataset.f) draft[t.dataset.f] = t.value;
    else if (t.closest('[data-allow]')) Object.assign(draft, readAllow(t.closest('[data-allow]')));
    else return;
    changed();
  };
  ed.querySelector('[data-enabled]').onclick = (e) => {
    draft.Enabled = !draft.Enabled;
    e.currentTarget.setAttribute('aria-checked', String(draft.Enabled));
    changed();
  };
  renderSteps(ed.querySelector('[data-steps]'), draft.Steps, changed);

  form.onsubmit = async (e) => {
    e.preventDefault();
    const err = ed.querySelector('[data-saveerr]');
    const btn = ed.querySelector('[data-save]');
    err.textContent = '';
    btn.disabled = true;
    try {
      const saved = await call('SaveCommand', buildPayload(draft));
      cmds = (await call('ListCommands')) || [];
      setDraft(saved);
      draw();
    } catch (ex) {
      err.textContent = errText(ex);
      btn.disabled = false;
    }
  };
  ed.querySelector('[data-delete]')?.addEventListener('click', remove);
  ed.querySelector('[data-testform]').onsubmit = (e) => { e.preventDefault(); runTest(); };
}

async function remove() {
  const ok = await openModal({
    title: '¿Borrar comando?',
    html: `<p class="muted"><b>${esc(draft.Name)}</b> (<code>${esc(draft.Trigger)}</code>) va a dejar de responder. Esto no se puede deshacer.</p>`,
    ok: 'Borrar',
    danger: true,
    onOk: () => call('DeleteCommand', draft.ID),
  });
  if (!ok) return;
  const id = draft.ID;
  cmds = cmds.filter((c) => c.ID !== id);
  setDraft(cmds[0] || null);
  draw();
}

export const fileLabel = (p) => '📎 ' + String(p || '').split(/[\\/]/).pop();

async function runTest() {
  const out = el.querySelector('[data-testout]');
  const input = el.querySelector('[data-testin]');
  const text = input.value.trim() || draft.Trigger.trim();
  out.hidden = false;
  out.innerHTML = '';
  const bubble = (cls, txt) => {
    const b = document.createElement('div');
    b.className = 'bubble ' + cls;
    b.textContent = txt;
    out.append(b);
    return b;
  };
  bubble('me', text);
  let payload;
  try {
    payload = buildPayload(draft);
  } catch (ex) {
    bubble('bad', errText(ex));
    return;
  }
  const wait = bubble('bot muted', 'Probando…');
  try {
    // Outputs ya incluye el aviso "⚠️ No pude completar…" si un paso falló; Error trae el motivo técnico.
    const res = (await call('TestCommand', payload, text)) || {};
    const outs = res.Outputs || [];
    wait.remove();
    if (!outs.length) bubble('bot muted', '(el comando no envió nada)');
    for (const o of outs) {
      if (o.Kind === 'file') {
        const b = bubble('bot', fileLabel(o.FilePath));
        if (o.Caption) b.append(Object.assign(document.createElement('span'), { className: 'caption', textContent: o.Caption }));
      } else bubble('bot', o.Text);
    }
    if (res.Error) bubble('bad', 'Motivo: ' + res.Error);
  } catch (ex) {
    wait.remove();
    bubble('bad', errText(ex));
  }
}

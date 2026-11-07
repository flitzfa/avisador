import { call, esc, errText, openModal, confirmModal } from './api.js';
import { renderSteps, newStep } from './steps.js';
import { buildPayload, normalize } from './comandos.js';

const KINDS = [
  ['once', 'Una vez'],
  ['daily', 'Todos los días'],
  ['weekly', 'Días de la semana'],
  ['every', 'Cada cierto tiempo'],
];
// Etiqueta corta, valor de Date.getDay() (0 = domingo) y nombre completo para lectores de pantalla.
const DAYS = [['L', 1, 'lunes'], ['M', 2, 'martes'], ['M', 3, 'miércoles'], ['J', 4, 'jueves'], ['V', 5, 'viernes'], ['S', 6, 'sábado'], ['D', 0, 'domingo']];

let el = null;
let items = [];
let chats = null; // null = WhatsApp no disponible
let draft = null;
let snap = '';

const pad = (n) => String(n).padStart(2, '0');
const today = () => { const d = new Date(); return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`; };

export const newSchedule = () => ({
  ID: 0, Name: '', Enabled: true, TargetJID: '', TargetName: '', NextRunAt: null, Steps: [newStep('text')],
  Spec: { Kind: 'daily', At: '09:00', Date: today(), Days: [1, 2, 3, 4, 5], EveryMinutes: 60 },
});

export function fmtNext(s) {
  if (!s.Enabled || !s.NextRunAt) return '—';
  const d = new Date(s.NextRunAt);
  return `${pad(d.getDate())}/${pad(d.getMonth() + 1)} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function norm(s) {
  const d = normalize(s);
  d.Spec = { Kind: 'daily', At: '09:00', Date: today(), Days: [], EveryMinutes: 60, ...d.Spec };
  d.Spec.Days ||= [];
  d.Spec.At ||= '09:00';
  d.Spec.Date ||= today();
  d.Spec.EveryMinutes ||= 60;
  return d;
}

function payload(d) {
  // buildPayload valida y limpia los pasos (misma lógica que Comandos).
  const Steps = buildPayload({ ...d, Trigger: '', Match: 'exact', Scope: 'both', AllowAll: true, AllowUserIDs: [] }).Steps;
  const sp = d.Spec;
  const Spec = { Kind: sp.Kind, At: '', Date: '', Days: [], EveryMinutes: 0 };
  if (sp.Kind !== 'every') Spec.At = sp.At;
  if (sp.Kind === 'once') Spec.Date = sp.Date;
  if (sp.Kind === 'weekly') Spec.Days = [...sp.Days].sort();
  if (sp.Kind === 'every') Spec.EveryMinutes = Math.floor(+sp.EveryMinutes) || 0;
  return { ID: d.ID, Name: d.Name.trim(), Enabled: d.Enabled, Spec, TargetJID: d.TargetJID, TargetName: d.TargetName, Steps, NextRunAt: null };
}

export const isDirty = () => !!draft && JSON.stringify(draft) !== snap;
const discard = () => confirmModal('¿Descartar cambios?', 'Tenés cambios sin guardar en este mensaje programado.', 'Descartar cambios');
export const canLeave = async () => !isDirty() || discard();

function setDraft(s) {
  draft = s ? norm(s) : null;
  snap = JSON.stringify(draft);
}

export async function mount(container) {
  el = container;
  draft = null;
  el.innerHTML = `
    <div class="page page-wide">
      <div class="page-head">
        <div><h1>Programados</h1><p class="muted">Mensajes que Avisador envía solo, a la hora que elijas.</p></div>
        <button class="btn primary" data-new hidden>
          <svg viewBox="0 0 20 20" aria-hidden="true"><path d="M10 4v12M4 10h12"/></svg>Nuevo programado</button>
      </div>
      <div data-body><div class="empty"><div class="spinner" role="status" aria-label="Cargando"></div></div></div>
      <p class="alert" data-err hidden role="alert"></p>
    </div>`;
  el.querySelector('[data-new]').onclick = () => select(newSchedule());
  try {
    items = (await call('ListSchedules')) || [];
  } catch (ex) {
    const err = el.querySelector('[data-err]');
    err.hidden = false;
    err.textContent = errText(ex);
    el.querySelector('[data-body]').innerHTML = '';
    return;
  }
  setDraft(items[0] || null);
  draw();
  loadChats();
}

// Los chats solo existen con WhatsApp conectado; si falla, el selector avisa y conserva el destino actual.
async function loadChats() {
  try {
    chats = (await call('ListChats')) || [];
  } catch {
    chats = null;
  }
  el?.querySelector('[data-dest]') && drawDest();
}

export function update(s) { if (s?.WA === "connected" && chats === null) loadChats(); }

async function select(s) {
  if (isDirty() && !(await discard())) return;
  setDraft(s);
  draw();
  el.querySelector('#p-name')?.focus();
  if (chats === null) loadChats();
}

function draw() {
  const body = el.querySelector('[data-body]');
  el.querySelector('[data-new]').hidden = !draft;
  if (!draft) {
    body.innerHTML = `<section class="card"><div class="empty">
      <svg viewBox="0 0 40 40" aria-hidden="true"><circle cx="20" cy="20" r="13"/><path d="M20 12v8l5 3"/></svg>
      <h3>Todavía no hay mensajes programados</h3>
      <p>Por ejemplo, un "Buen día" a un grupo todas las mañanas.</p>
      <button class="btn primary" data-create>Crear programado</button></div></section>`;
    body.querySelector('[data-create]').onclick = () => select(newSchedule());
    return;
  }
  body.innerHTML = `
    <div class="cmd-layout">
      <nav class="card cmd-list" aria-label="Mensajes programados" data-list></nav>
      <div class="stack" data-editor></div>
    </div>`;
  drawList();
  drawEditor();
}

function drawList() {
  const list = el.querySelector('[data-list]');
  list.innerHTML = (draft.ID === 0 ? `<button class="cmd-item" aria-current="true"><span class="cmd-name">Programado nuevo</span><span class="small">Sin guardar</span></button>` : '') +
    items.map((s) => `
      <button class="cmd-item" data-id="${s.ID}" ${s.ID === draft.ID ? 'aria-current="true"' : ''}>
        <span class="cmd-name">${esc(s.Name)}</span>
        <span class="small">Próximo envío: <b>${fmtNext(s)}</b></span>
        <span class="cmd-meta"><span class="small">${esc(s.TargetName || s.TargetJID)}</span>${s.Enabled ? '' : '<span class="badge off">Pausado</span>'}</span>
      </button>`).join('');
  list.querySelectorAll('[data-id]').forEach((b) => (b.onclick = () => {
    if (+b.dataset.id !== draft.ID) select(items.find((s) => s.ID === +b.dataset.id));
  }));
}

function specHTML(sp) {
  const time = `<div class="field"><label for="p-at">Hora</label><input id="p-at" type="time" class="input" data-s="At" value="${esc(sp.At)}"></div>`;
  if (sp.Kind === 'once') {
    return `<div class="field"><label for="p-date">Fecha</label><input id="p-date" type="date" class="input" data-s="Date" value="${esc(sp.Date)}"></div>${time}`;
  }
  if (sp.Kind === 'weekly') {
    return `<fieldset class="field" style="border:0;padding:0;margin:0"><legend class="label">Días</legend>
      <div class="vars" style="margin:0">${DAYS.map(([l, v, full]) => `
        <label class="check-row"><input type="checkbox" data-day="${v}" aria-label="${full}" ${sp.Days.includes(v) ? 'checked' : ''}>${l}</label>`).join('')}
      </div></fieldset>${time}`;
  }
  if (sp.Kind === 'every') {
    return `<div class="field"><label for="p-every">Cada cuántos minutos</label><input id="p-every" type="number" min="1" step="1" class="input" data-s="EveryMinutes" value="${esc(sp.EveryMinutes)}"></div>`;
  }
  return time;
}

function drawEditor() {
  const d = draft;
  const ed = el.querySelector('[data-editor]');
  ed.innerHTML = `
    <form class="card stack" data-form novalidate>
      <div class="editor-head">
        <h2>${d.ID ? esc(d.Name) : 'Nuevo programado'}</h2>
        <span class="small" data-dirty hidden>Cambios sin guardar</span>
        <span class="muted" id="p-en-label">Habilitado</span>
        <button type="button" class="switch" role="switch" aria-checked="${d.Enabled}" aria-labelledby="p-en-label" data-enabled></button>
      </div>
      <div class="field">
        <label for="p-name">Nombre</label>
        <input id="p-name" class="input" maxlength="60" autocomplete="off" data-f="Name" value="${esc(d.Name)}" placeholder="Buen día">
      </div>
      <div class="grid-2">
        <div class="field">
          <label for="p-kind">Cuándo</label>
          <select id="p-kind" class="input" data-s="Kind">${KINDS.map(([k, l]) => `<option value="${k}" ${k === d.Spec.Kind ? 'selected' : ''}>${l}</option>`).join('')}</select>
        </div>
        <div class="stack" data-spec>${specHTML(d.Spec)}</div>
      </div>
      <div class="field" data-dest></div>
      <div class="field">
        <span class="label">Pasos</span>
        <div data-steps></div>
        <p class="small">{texto} no se usa acá. {nombre} es el nombre del destino.</p>
      </div>
      <p class="error" data-saveerr role="alert"></p>
      <div class="form-foot">
        <button type="submit" class="btn primary" data-save>Guardar</button>
        ${d.ID ? '<button type="button" class="btn subtle danger" data-delete>Borrar programado</button>' : ''}
      </div>
    </form>`;

  const form = ed.querySelector('[data-form]');
  const dirtyEl = ed.querySelector('[data-dirty]');
  const changed = () => { dirtyEl.hidden = !isDirty(); };

  form.oninput = form.onchange = (e) => {
    const t = e.target;
    if (t.dataset.f) draft[t.dataset.f] = t.value;
    else if (t.dataset.day !== undefined) {
      const v = +t.dataset.day;
      draft.Spec.Days = t.checked ? [...new Set([...draft.Spec.Days, v])] : draft.Spec.Days.filter((x) => x !== v);
    } else if (t.dataset.s) {
      draft.Spec[t.dataset.s] = t.value;
      if (t.dataset.s === 'Kind') ed.querySelector('[data-spec]').innerHTML = specHTML(draft.Spec);
    } else return;
    changed();
  };
  ed.querySelector('[data-enabled]').onclick = (e) => {
    draft.Enabled = !draft.Enabled;
    e.currentTarget.setAttribute('aria-checked', String(draft.Enabled));
    changed();
  };
  renderSteps(ed.querySelector('[data-steps]'), draft.Steps, changed, { hideVars: ['{texto}'] });
  drawDest();

  form.onsubmit = async (e) => {
    e.preventDefault();
    const err = ed.querySelector('[data-saveerr]');
    const btn = ed.querySelector('[data-save]');
    err.textContent = '';
    btn.disabled = true;
    try {
      const saved = await call('SaveSchedule', payload(draft));
      items = (await call('ListSchedules')) || [];
      setDraft(saved);
      draw();
    } catch (ex) {
      err.textContent = errText(ex);
      btn.disabled = false;
    }
  };
  ed.querySelector('[data-delete]')?.addEventListener('click', remove);
}

function drawDest() {
  const box = el.querySelector('[data-dest]');
  if (!box || !draft) return;
  const cur = draft.TargetJID ? esc(draft.TargetName || draft.TargetJID) : 'Sin elegir';
  box.innerHTML = `
    <span class="label">Enviar a</span>
    <p>Destino actual: <b data-cur>${cur}</b></p>
    ${chats === null
      ? '<p class="small">Conectá WhatsApp para elegir el destino.</p>'
      : `<input class="input" data-q aria-label="Buscar chat o grupo" autocomplete="off" placeholder="Buscar chat o grupo">
         <div class="allow-users" style="padding-left:0" data-results></div>`}`;
  const q = box.querySelector('[data-q]');
  if (!q) return;
  const show = () => {
    const needle = q.value.trim().toLowerCase();
    const hits = chats.filter((c) => !needle || (c.Name || '').toLowerCase().includes(needle)).slice(0, 30);
    const res = box.querySelector('[data-results]');
    res.innerHTML = hits.length
      ? hits.map((c, i) => `<label class="radio"><input type="radio" name="p-dest" data-i="${i}" ${c.JID === draft.TargetJID ? 'checked' : ''}>${c.IsGroup ? '👥 ' : ''}${esc(c.Name || c.JID)}</label>`).join('')
      : '<p class="small">No hay resultados.</p>';
    res.onchange = (e) => {
      const c = hits[+e.target.dataset.i];
      draft.TargetJID = c.JID;
      draft.TargetName = c.Name || c.JID;
      box.querySelector('[data-cur]').textContent = draft.TargetName;
      el.querySelector('[data-dirty]').hidden = !isDirty();
    };
  };
  q.oninput = show;
  show();
}

async function remove() {
  const ok = await openModal({
    title: '¿Borrar programado?',
    html: `<p class="muted"><b>${esc(draft.Name)}</b> va a dejar de enviarse. Esto no se puede deshacer.</p>`,
    ok: 'Borrar',
    danger: true,
    onOk: () => call('DeleteSchedule', draft.ID),
  });
  if (!ok) return;
  const id = draft.ID;
  items = items.filter((s) => s.ID !== id);
  setDraft(items[0] || null);
  draw();
}

import { call, esc, errText, fmtPhone, openModal } from './api.js';

let el = null;

export async function mount(container) {
  el = container;
  el.innerHTML = `
    <div class="page">
      <div class="page-head">
        <div><h1>Usuarios</h1><p class="muted">Las personas que pueden usar los comandos del bot.</p></div>
        <button class="btn primary" data-add>
          <svg viewBox="0 0 20 20" aria-hidden="true"><path d="M10 4v12M4 10h12"/></svg>Agregar usuario</button>
      </div>
      <section class="card table-card" data-list><div class="empty"><div class="spinner" role="status" aria-label="Cargando"></div></div></section>
      <p class="alert" data-err hidden role="alert"></p>
    </div>`;
  el.querySelector('[data-add]').onclick = () => edit({ ID: 0, Name: '', Phone: '', IsOwner: false });
  await load();
}

async function load() {
  const list = el.querySelector('[data-list]');
  let users;
  try {
    users = (await call('ListUsers')) || [];
  } catch (ex) {
    const err = el.querySelector('[data-err]');
    err.hidden = false;
    err.textContent = errText(ex);
    return;
  }
  if (!users.length) {
    list.innerHTML = `<div class="empty">
      <svg viewBox="0 0 40 40" aria-hidden="true"><circle cx="20" cy="14" r="6"/><path d="M8 33c1.2-6 6-9.5 12-9.5S30.8 27 32 33"/></svg>
      <h3>Todavía no hay usuarios</h3><p>Agregá a las personas que pueden mandarle comandos al bot.</p></div>`;
    return;
  }
  list.innerHTML = `
    <table class="table">
      <thead><tr><th scope="col">Nombre</th><th scope="col">Número</th><th scope="col">Rol</th><th scope="col"><span hidden>Acciones</span></th></tr></thead>
      <tbody>${users.map((u) => `
        <tr>
          <td class="selectable">${esc(u.Name)}</td>
          <td class="selectable">${esc(fmtPhone(u.Phone))}</td>
          <td>${u.IsOwner ? '<span class="badge">Dueño</span>' : '<span class="muted">Usuario</span>'}</td>
          <td class="actions">
            <button class="btn subtle" data-edit="${u.ID}" aria-label="Editar a ${esc(u.Name)}">Editar</button>
            ${u.IsOwner ? '' : `<button class="btn subtle danger" data-del="${u.ID}" aria-label="Borrar a ${esc(u.Name)}">Borrar</button>`}
          </td>
        </tr>`).join('')}
      </tbody>
    </table>`;
  const byId = Object.fromEntries(users.map((u) => [u.ID, u]));
  list.querySelectorAll('[data-edit]').forEach((b) => (b.onclick = () => edit(byId[b.dataset.edit])));
  list.querySelectorAll('[data-del]').forEach((b) => (b.onclick = () => remove(byId[b.dataset.del])));
}

async function edit(u) {
  const saved = await openModal({
    title: u.ID ? 'Editar usuario' : 'Agregar usuario',
    ok: u.ID ? 'Guardar' : 'Agregar',
    html: `
      <div class="field">
        <label for="u-name">Nombre</label>
        <input id="u-name" class="input" maxlength="60" autocomplete="off" value="${esc(u.Name)}">
      </div>
      <div class="field">
        <label for="u-phone">Número de WhatsApp</label>
        <input id="u-phone" class="input" inputmode="tel" autocomplete="off" placeholder="+54 9 11 1234 5678" value="${esc(fmtPhone(u.Phone))}" aria-describedby="u-phone-hint">
        <span id="u-phone-hint" class="hint">Con código de país, ej. +54 9 11 1234 5678</span>
      </div>`,
    onOk: (m) => call('SaveUser', { ...u, Name: m.querySelector('#u-name').value, Phone: m.querySelector('#u-phone').value }),
  });
  if (saved) load();
}

async function remove(u) {
  const ok = await openModal({
    title: '¿Borrar usuario?',
    html: `<p class="muted"><b>${esc(u.Name)}</b> (${esc(fmtPhone(u.Phone))}) ya no va a poder usar los comandos del bot.</p>`,
    ok: 'Borrar',
    danger: true,
    onOk: () => call('DeleteUser', u.ID),
  });
  if (ok) load();
}


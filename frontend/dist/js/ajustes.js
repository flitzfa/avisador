import { call, esc, errText, allowHTML, readAllow } from './api.js';

// Fijos (ver bot.SystemAliases): el primer alias es el que se muestra.
const SYSTEM = {
  echo: ['Repetir mensaje', ['!mensaje', '!decir'], 'El bot repite lo que escribas después del comando.'],
  sticker: ['Hacer sticker', ['!sticker', '!stk'], 'Convierte una imagen o video en sticker. Mandalo como texto de la foto o respondiendo a una.'],
  help: ['Ver la ayuda', ['!ayuda', '!help'], 'Lista los comandos que puede usar quien pregunta.'],
};

let el = null;

export async function mount(container) {
  el = container;
  el.innerHTML = `
    <div class="page">
      <div class="page-head"><div><h1>Ajustes</h1></div></div>
      <h3 class="section-label">Comandos del sistema</h3>
      <div class="stack" data-sys><div class="empty"><div class="spinner" role="status" aria-label="Cargando"></div></div></div>
      <h3 class="section-label">Inicio</h3>
      <section class="card card-row">
        <div class="grow">
          <h3 id="autostart-label">Iniciar con Windows</h3>
          <span class="muted">Avisador arranca minimizado en la bandeja al iniciar sesión.</span>
          <span class="error" data-auto-err role="alert"></span>
        </div>
        <button class="switch" role="switch" aria-checked="false" aria-labelledby="autostart-label" data-auto disabled></button>
      </section>
      <h3 class="section-label">Carpeta de datos</h3>
      <section class="card card-row">
        <div class="grow">
          <span>La base, los archivos de los comandos y el registro se guardan en la carpeta <b>datos</b>, junto al programa.</span>
          <span class="error" data-folder-err role="alert"></span>
        </div>
        <button class="btn" data-folder>
          <svg viewBox="0 0 20 20" aria-hidden="true"><path d="M2.5 6V15a1 1 0 0 0 1 1h13a1 1 0 0 0 1-1V8a1 1 0 0 0-1-1H10L8.5 5h-5a1 1 0 0 0-1 1Z"/></svg>
          Abrir</button>
      </section>
      <h3 class="section-label">Bot anterior</h3>
      <section class="card stack">
        <div class="card-row">
          <div class="grow">
            <span>Trae usuarios, permisos y comandos del <b>config.json</b> del bot de Node.</span>
            <span class="error" data-imp-err role="alert"></span>
          </div>
          <button class="btn" data-imp>Importar del bot anterior…</button>
        </div>
        <div data-imp-res hidden></div>
      </section>
    </div>`;
  const impRes = el.querySelector('[data-imp-res]');
  el.querySelector('[data-imp]').onclick = async () => {
    const err = el.querySelector('[data-imp-err]');
    err.textContent = '';
    impRes.hidden = true;
    try {
      const r = await call('ImportLegacy');
      if (!r || (!r.Users && !r.Commands && !r.Skipped && !(r.Notes || []).length)) return;
      impRes.replaceChildren();
      const p = document.createElement('p');
      p.textContent = `Usuarios importados: ${r.Users} · Comandos: ${r.Commands} · Salteados: ${r.Skipped}`;
      impRes.append(p);
      if ((r.Notes || []).length) {
        const ul = document.createElement('ul');
        for (const n of r.Notes) {
          const li = document.createElement('li');
          li.textContent = n;
          ul.append(li);
        }
        impRes.append(ul);
      }
      impRes.hidden = false;
    } catch (ex) {
      err.textContent = errText(ex);
    }
  };
  el.querySelector('[data-folder]').onclick = () =>
    call('OpenDataDir').catch((ex) => (el.querySelector('[data-folder-err]').textContent = errText(ex)));

  const auto = el.querySelector('[data-auto]');
  const autoErr = el.querySelector('[data-auto-err]');
  call('GetAutostart').then((on) => {
    auto.setAttribute('aria-checked', String(on));
    auto.disabled = false;
  }).catch((ex) => (autoErr.textContent = errText(ex)));
  auto.onclick = async () => {
    const on = auto.getAttribute('aria-checked') !== 'true';
    autoErr.textContent = '';
    auto.disabled = true;
    try {
      await call('SetAutostart', on);
      auto.setAttribute('aria-checked', String(on));
    } catch (ex) {
      autoErr.textContent = errText(ex);
    }
    auto.disabled = false;
  };

  const box = el.querySelector('[data-sys]');
  let cmds, users;
  try {
    [cmds, users] = await Promise.all([call('ListSystemCommands'), call('ListUsers')]);
  } catch (ex) {
    box.innerHTML = `<p class="alert" role="alert">${esc(errText(ex))}</p>`;
    return;
  }
  users ||= [];
  box.innerHTML = (cmds || []).map((c) => {
    const [name, aliases, desc] = SYSTEM[c.ID] || [c.ID, [], ''];
    return `
      <section class="card stack sys-card" data-id="${esc(c.ID)}">
        <div class="card-row">
          <div class="grow">
            <h3 id="sys-${esc(c.ID)}">${esc(name)} <span class="cmd-meta">${aliases.map((a) => `<code>${esc(a)}</code>`).join(' ')}</span></h3>
            <span class="muted">${esc(desc)}</span>
          </div>
          <button class="switch" role="switch" aria-checked="${c.Enabled}" aria-labelledby="sys-${esc(c.ID)}" data-en></button>
        </div>
        ${allowHTML('sys-' + c.ID, c.AllowAll, c.AllowUserIDs, users)}
        <p class="error" data-err role="alert"></p>
      </section>`;
  }).join('');

  const byId = Object.fromEntries((cmds || []).map((c) => [c.ID, c]));
  box.querySelectorAll('.sys-card').forEach((card) => {
    const c = byId[card.dataset.id];
    const save = async () => {
      const err = card.querySelector('[data-err]');
      err.textContent = '';
      try {
        await call('SaveSystemCommand', c);
      } catch (ex) {
        err.textContent = errText(ex);
      }
    };
    const sw = card.querySelector('[data-en]');
    sw.onclick = () => {
      c.Enabled = !c.Enabled;
      sw.setAttribute('aria-checked', String(c.Enabled));
      save();
    };
    card.querySelector('[data-allow]').onchange = (e) => {
      Object.assign(c, readAllow(e.currentTarget));
      save();
    };
  });
}

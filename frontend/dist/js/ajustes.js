import { call, errText } from './api.js';

let el = null;

export async function mount(container) {
  el = container;
  el.innerHTML = `
    <div class="page">
      <div class="page-head"><div><h1>Ajustes</h1></div></div>
      <h3 class="section-label">Comandos integrados</h3>
      <section class="card card-row">
        <span class="grow">Los comandos integrados ahora se editan en Comandos › Integrados.</span>
        <button class="btn" data-gocmd>Ir a Comandos</button>
      </section>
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
  // Pasa por el menú para reusar la navegación de main.js.
  el.querySelector('[data-gocmd]').onclick = () => document.querySelector('.nav-item[data-route="comandos"]')?.click();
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
}

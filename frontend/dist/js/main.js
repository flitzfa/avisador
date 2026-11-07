import { call, onState, esc } from './api.js';
import * as inicio from './inicio.js';
import * as usuarios from './usuarios.js';
import * as comandos from './comandos.js';
import * as ajustes from './ajustes.js';
import * as wizard from './wizard.js';

const $ = (id) => document.getElementById(id);
const view = $('view');

const soon = (title, text) => ({
  mount(el) {
    el.innerHTML = `<div class="page"><div class="placeholder"><div>
      <svg viewBox="0 0 48 48" aria-hidden="true"><rect x="8" y="10" width="32" height="28" rx="6"/><path d="M16 22h16M16 28h10"/></svg>
      <h2>${esc(title)}</h2><p>${esc(text)}</p><p class="small">Próximamente</p></div></div></div>`;
  },
});

const routes = {
  inicio,
  usuarios,
  comandos,
  programados: soon('Programados', 'Acá vas a programar mensajes para enviar solos.'),
  ajustes,
};

let current = null;
let state = null;

// go cambia de sección; si la actual tiene cambios sin guardar, canLeave() pregunta antes.
async function go(name) {
  if (current?.canLeave && !(await current.canLeave())) return;
  current = routes[name];
  document.querySelectorAll('.nav-item').forEach((b) =>
    b.dataset.route === name ? b.setAttribute('aria-current', 'page') : b.removeAttribute('aria-current'));
  current.mount(view, state);
  view.scrollTop = 0;
}

document.querySelectorAll('.nav-item').forEach((b) => (b.onclick = () => go(b.dataset.route)));

function showFatal(msg) {
  $('fatal').innerHTML = `<div class="wizard-card">
    <h1>No se pudo iniciar Avisador</h1>
    <div class="alert" role="alert"><svg viewBox="0 0 20 20" aria-hidden="true"><circle cx="10" cy="10" r="7.5"/><path d="M10 6v5M10 14h0"/></svg><p class="selectable">${esc(msg)}</p></div>
    <p class="muted">Avisador guarda todo en la carpeta <b>datos</b>, junto al programa. Mové la carpeta de Avisador a un lugar donde puedas escribir (por ejemplo, el Escritorio o un pendrive sin protección) y volvé a abrirlo.</p>
  </div>`;
  $('fatal').hidden = false;
}

function render(s) {
  state = s;
  $('boot').hidden = true;
  if (s.FatalError) {
    $('shell').hidden = true;
    $('wizard').hidden = true;
    showFatal(s.FatalError);
    return;
  }
  if (s.NeedsSetup || wizard.active()) {
    $('shell').hidden = true;
    wizard.show($('wizard'), s, () => {
      $('wizard').hidden = true;
      $('shell').hidden = false;
      go('inicio');
    });
    return;
  }
  if ($('shell').hidden) {
    $('shell').hidden = false;
    go('inicio');
  } else {
    current?.update?.(s);
  }
}

// Un evento "state" es siempre más nuevo que la respuesta inicial de GetState: si ya llegó, se ignora GetState.
let gotEvent = false;
onState((s) => { gotEvent = true; render(s); });
call('GetState').then((s) => gotEvent || render(s));

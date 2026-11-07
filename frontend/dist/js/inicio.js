import { call, esc, errText, fmtPhone, confirmModal } from './api.js';

export const qrHelp = `
  <div>
    <h3>Cómo escanearlo</h3>
    <ol class="steps">
      <li>Abrí <b>WhatsApp</b> en el teléfono.</li>
      <li>Tocá <b>Menú</b> o <b>Configuración</b> y elegí <b>Dispositivos vinculados</b>.</li>
      <li>Tocá <b>Vincular un dispositivo</b> y apuntá la cámara a este código.</li>
    </ol>
  </div>`;

const STATUS = {
  connected: ['ok', 'Conectado'],
  qr: ['warn', 'Falta vincular WhatsApp'],
  starting: ['', 'Conectando…'],
  disconnected: ['bad', 'Sin conexión'],
  loggedout: ['warn', 'Sesión cerrada'],
};

let el = null;
let pending = false;

export function mount(container, s) {
  el = container;
  el.innerHTML = `
    <div class="page">
      <div class="page-head"><h1>Inicio</h1></div>

      <section class="card card-row" aria-live="polite">
        <span class="status-dot" data-dot></span>
        <div class="grow">
          <span class="status-title" data-title></span>
          <span class="muted" data-sub></span>
        </div>
        <button class="btn" data-logout hidden>Cerrar sesión de WhatsApp</button>
      </section>

      <section class="card qr-card" data-qrcard hidden>
        <div class="qr-frame" data-qr></div>
        ${qrHelp}
      </section>

      <section class="card card-row">
        <div class="grow">
          <h3 id="power-label">Responder mensajes</h3>
          <span class="muted" data-power-sub></span>
        </div>
        <span class="muted" data-power-text aria-hidden="true"></span>
        <button class="switch" role="switch" aria-labelledby="power-label" data-power></button>
      </section>

      <section class="alert" data-err hidden role="status">
        <svg viewBox="0 0 20 20" aria-hidden="true"><circle cx="10" cy="10" r="7.5"/><path d="M10 6v5M10 14h0"/></svg>
        <div><h3>Último error</h3><p class="selectable" data-err-text></p></div>
      </section>

      <div><button class="btn" data-folder>
        <svg viewBox="0 0 20 20" aria-hidden="true"><path d="M2.5 6V15a1 1 0 0 0 1 1h13a1 1 0 0 0 1-1V8a1 1 0 0 0-1-1H10L8.5 5h-5a1 1 0 0 0-1 1Z"/></svg>
        Abrir carpeta de datos</button></div>
    </div>`;

  el.querySelector('[data-power]').onclick = async (e) => {
    if (pending) return;
    pending = true;
    const on = e.currentTarget.getAttribute('aria-checked') !== 'true';
    try { await call('SetPower', on); } catch (ex) { showErr(errText(ex)); } finally { pending = false; }
  };
  el.querySelector('[data-logout]').onclick = async () => {
    const ok = await confirmModal('¿Cerrar sesión de WhatsApp?',
      'El bot deja de responder hasta que vuelvas a escanear un código QR. Tus usuarios y comandos no se borran.',
      'Cerrar sesión');
    if (ok) call('Logout').catch((ex) => showErr(errText(ex)));
  };
  el.querySelector('[data-folder]').onclick = () => call('OpenDataDir').catch((ex) => showErr(errText(ex)));
  if (s) update(s);
}

function showErr(msg) {
  el.querySelector('[data-err]').hidden = !msg;
  el.querySelector('[data-err-text]').textContent = msg;
}

export function update(s) {
  if (!el?.isConnected || !el.querySelector('[data-dot]')) return;
  const [cls, title] = STATUS[s.WA] || STATUS.starting;
  const q = (sel) => el.querySelector(sel);
  q('[data-dot]').className = 'status-dot ' + cls;
  q('[data-title]').textContent = title;
  q('[data-sub]').innerHTML = {
    connected: `Vinculado al número <span class="selectable">${esc(fmtPhone(s.Phone))}</span>`,
    qr: 'Escaneá el código de abajo con el teléfono que va a usar el bot.',
    starting: 'Preparando la conexión con WhatsApp.',
    disconnected: 'Se reintenta solo. Revisá la conexión a internet.',
    loggedout: 'Generando un código nuevo para vincular.',
  }[s.WA] || '';
  q('[data-logout]').hidden = s.WA !== 'connected';

  q('[data-qrcard]').hidden = s.WA !== 'qr';
  q('[data-qr]').innerHTML = s.QR ? `<img src="${s.QR}" alt="Código QR para vincular WhatsApp">` : '<div class="spinner" role="status" aria-label="Generando código"></div>';

  q('[data-power]').setAttribute('aria-checked', String(s.Power));
  q('[data-power-text]').textContent = s.Power ? 'Encendido' : 'Apagado';
  q('[data-power-sub]').textContent = s.Power
    ? 'El bot responde los comandos de los usuarios con permiso.'
    : 'El bot está apagado: no responde ningún mensaje.';

  showErr(s.LastError);
}

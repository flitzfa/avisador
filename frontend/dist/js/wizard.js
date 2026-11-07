// Asistente de primer uso: Bienvenida → nombre y número → QR → ¡Listo!
import { call, esc, errText, fmtPhone } from './api.js';
import { qrHelp } from './inicio.js';

let step = -1;
let last = null;
let el = null;
let onDone = null;

export const active = () => step >= 0;

export function show(container, s, done) {
  el = container;
  last = s;
  onDone = done;
  el.hidden = false;
  if (step < 0) return go(0);
  if (step === 2 && s.WA === 'connected') return go(3);
  if (step === 2) updateQR();
}

const dots = (n) => `<div class="dots" aria-hidden="true">${[0, 1, 2, 3].map((i) => `<span class="${i === n ? 'on' : ''}"></span>`).join('')}</div>`;

function go(n) {
  step = n;
  el.innerHTML = `<div class="wizard-card ${n === 0 || n === 3 ? 'center' : ''}">${screens[n]()}</div>`;
  wire[n]?.();
}

const screens = [
  () => `
    <img class="wizard-icon" src="data:image/svg+xml,${encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="8" fill="#1aa862"/><path d="M9 9.5h14a3 3 0 0 1 3 3v4a3 3 0 0 1-3 3h-8.5L10 23l.6-3.6A3 3 0 0 1 6 16.5v-4a3 3 0 0 1 3-3Z" fill="#fff"/></svg>')}" alt="">
    <h1>Te damos la bienvenida a Avisador</h1>
    <p class="muted">Avisador conecta tu WhatsApp a esta computadora y responde solo a los comandos que vos configures. Lleva menos de un minuto.</p>
    <button class="btn primary lg" data-next>Empezar</button>
    ${dots(0)}`,
  () => `
    <div><h1>¿Quién sos?</h1><p class="muted">Vas a ser el dueño del bot: podés usar todos los comandos y administrar a los demás.</p></div>
    <form class="stack" novalidate>
      <div class="field">
        <label for="w-name">Tu nombre</label>
        <input id="w-name" class="input" autocomplete="off" maxlength="60" required>
      </div>
      <div class="field">
        <label for="w-phone">Tu número de WhatsApp</label>
        <input id="w-phone" class="input" inputmode="tel" autocomplete="off" placeholder="+54 9 11 1234 5678" aria-describedby="w-phone-hint w-err">
        <span id="w-phone-hint" class="hint">Con código de país. Es el número desde el que vas a mandarle comandos al bot.</span>
      </div>
      <p id="w-err" class="error" role="alert"></p>
      <div class="wizard-foot">${dots(1)}<button type="submit" class="btn primary lg">Continuar</button></div>
    </form>`,
  () => `
    <div><h1>Vinculá WhatsApp</h1><p class="muted">Escaneá este código con el teléfono que va a usar el bot.</p></div>
    <div class="qr-card">
      <div class="qr-frame" data-qr></div>
      ${qrHelp}
    </div>
    <div class="wizard-foot">${dots(2)}<span class="small" data-qr-state></span></div>`,
  () => `
    <div class="check"><svg viewBox="0 0 32 32" aria-hidden="true"><path d="M8 16.5l5.5 5.5L24 11"/></svg></div>
    <h1>¡Listo!</h1>
    <p class="muted">Avisador ya está conectado${last?.Phone ? ` al número <b class="selectable">${esc(fmtPhone(last.Phone))}</b>` : ''}. Probá mandarle <b>!ayuda</b> desde tu teléfono.</p>
    <button class="btn primary lg" data-next>Ir al inicio</button>
    ${dots(3)}`,
];

const wire = [
  () => { el.querySelector('[data-next]').onclick = () => go(1); },
  () => {
    const form = el.querySelector('form');
    const name = el.querySelector('#w-name');
    const phone = el.querySelector('#w-phone');
    const err = el.querySelector('#w-err');
    const btn = form.querySelector('[type=submit]');
    name.focus();
    form.onsubmit = async (e) => {
      e.preventDefault();
      err.textContent = '';
      name.removeAttribute('aria-invalid');
      phone.removeAttribute('aria-invalid');
      if (!name.value.trim()) {
        err.textContent = 'Escribí tu nombre.';
        name.setAttribute('aria-invalid', 'true');
        return name.focus();
      }
      btn.disabled = true;
      try {
        await call('CompleteSetup', name.value.trim(), phone.value);
        go(last?.WA === 'connected' ? 3 : 2);
      } catch (ex) {
        err.textContent = errText(ex);
        phone.setAttribute('aria-invalid', 'true');
        phone.focus();
      } finally {
        btn.disabled = false;
      }
    };
  },
  () => updateQR(),
  () => {
    const b = el.querySelector('[data-next]');
    b.onclick = () => { step = -1; el.hidden = true; onDone(); };
  },
];

function updateQR() {
  const frame = el.querySelector('[data-qr]');
  const label = el.querySelector('[data-qr-state]');
  if (!frame) return;
  frame.innerHTML = last?.QR ? `<img src="${last.QR}" alt="Código QR para vincular WhatsApp">` : '<div class="spinner" role="status" aria-label="Generando código"></div>';
  label.textContent = last?.QR ? 'El código se renueva solo cada pocos segundos.' : 'Generando código…';
}

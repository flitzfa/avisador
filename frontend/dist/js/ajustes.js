import { call, errText, esc } from './api.js';

let el = null;
let chats = null; // null = WhatsApp no disponible
let bridge = null; // BridgeDTO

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
      <h3 class="section-label">Stickers desde X (Twitter)</h3>
      <section class="card stack" data-bridge>
        <div class="card-row">
          <div class="grow">
            <h3 id="bridge-label">Recibir stickers del navegador</h3>
            <span class="muted">Con el script de Tampermonkey, el botón que aparece en cada tweet con foto o video lo manda como sticker al chat que elijas acá.</span>
            <span class="error" data-br-err role="alert"></span>
          </div>
          <button class="switch" role="switch" aria-checked="false" aria-labelledby="bridge-label" data-br-switch disabled></button>
        </div>
        <div class="stack" data-br-body hidden></div>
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

  mountBridge();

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

export function update(s) { if (s?.WA === 'connected' && chats === null) loadChats(); }

// --- Stickers desde X (Twitter) ---

function mountBridge() {
  const sw = el.querySelector('[data-br-switch]');
  const err = el.querySelector('[data-br-err]');
  call('GetBridge').then((b) => {
    bridge = b;
    sw.disabled = false;
    drawBridge();
  }).catch((ex) => (err.textContent = errText(ex)));
  sw.onclick = async () => {
    const on = sw.getAttribute('aria-checked') !== 'true';
    err.textContent = '';
    sw.disabled = true;
    try {
      bridge = await call('SetBridge', on);
    } catch (ex) {
      err.textContent = errText(ex);
      bridge = await call('GetBridge').catch(() => bridge);
    }
    sw.disabled = false;
    drawBridge();
  };
  loadChats();
}

async function loadChats() {
  try {
    chats = (await call('ListChats')) || [];
  } catch {
    chats = null;
  }
  drawTarget();
}

function drawBridge() {
  if (!el || !bridge) return;
  el.querySelector('[data-br-switch]').setAttribute('aria-checked', String(bridge.On));
  const body = el.querySelector('[data-br-body]');
  body.hidden = !bridge.On;
  if (!bridge.On) return;
  const status = bridge.Running
    ? `<span class="muted">Escuchando en <b>${esc(bridge.Addr)}</b> (solo esta PC).</span>`
    : `<span class="error">No está escuchando${bridge.Error ? ': ' + esc(bridge.Error) : ''}</span>`;
  body.innerHTML = `
    ${status}
    <div class="field">
      <label class="label" for="br-token">Token (pegalo en el script la primera vez que toques el botón)</label>
      <div class="card-row" style="gap:8px">
        <input class="input selectable" id="br-token" readonly value="${esc(bridge.Token)}" style="flex:1;min-width:0;font-family:'Cascadia Mono',Consolas,monospace">
        <button class="btn" data-br-copy>Copiar</button>
        <button class="btn" data-br-rotate>Cambiar token</button>
      </div>
    </div>
    <div data-br-dest style="display:grid;gap:6px"></div>`;
  body.querySelector('[data-br-copy]').onclick = async (e) => {
    const input = body.querySelector('#br-token');
    let ok = false;
    try { ok = await window.runtime.ClipboardSetText(input.value); } catch { ok = false; }
    if (!ok) { input.select(); ok = document.execCommand('copy'); }
    e.target.textContent = ok ? '¡Copiado!' : 'Copialo a mano';
    setTimeout(() => (e.target.textContent = 'Copiar'), 1500);
  };
  body.querySelector('[data-br-rotate]').onclick = async () => {
    const errEl = el.querySelector('[data-br-err]');
    errEl.textContent = '';
    try {
      bridge = await call('NewBridgeToken');
      drawBridge();
    } catch (ex) {
      errEl.textContent = errText(ex);
    }
  };
  drawTarget();
}

function drawTarget() {
  const box = el?.querySelector('[data-br-dest]');
  if (!box || !bridge) return;
  const cur = bridge.TargetJID ? esc(bridge.TargetName || bridge.TargetJID) : 'Sin elegir';
  box.innerHTML = `
    <span class="label" style="font-weight:600">Mandar los stickers a</span>
    <p>Chat actual: <b data-cur>${cur}</b></p>
    ${chats === null
      ? '<p class="small">Conectá WhatsApp para elegir el chat.</p>'
      : `<input class="input" data-q aria-label="Buscar chat o grupo" autocomplete="off" placeholder="Buscar chat o grupo (ej. tu grupo personal)">
         <div class="allow-users" style="padding-left:0" data-results></div>`}`;
  const q = box.querySelector('[data-q]');
  if (!q) return;
  const show = () => {
    const needle = q.value.trim().toLowerCase();
    const hits = chats.filter((c) => !needle || (c.Name || '').toLowerCase().includes(needle)).slice(0, 30);
    const res = box.querySelector('[data-results]');
    res.innerHTML = hits.length
      ? hits.map((c, i) => `<label class="radio"><input type="radio" name="br-dest" data-i="${i}" ${c.JID === bridge.TargetJID ? 'checked' : ''}>${c.IsGroup ? '👥 ' : ''}${esc(c.Name || c.JID)}</label>`).join('')
      : '<p class="small">No hay resultados.</p>';
    res.onchange = async (e) => {
      const c = hits[+e.target.dataset.i];
      const errEl = el.querySelector('[data-br-err]');
      errEl.textContent = '';
      try {
        await call('SetBridgeTarget', c.JID, c.Name || c.JID);
        bridge.TargetJID = c.JID;
        bridge.TargetName = c.Name || c.JID;
        box.querySelector('[data-cur]').textContent = bridge.TargetName;
      } catch (ex) {
        errEl.textContent = errText(ex);
      }
    };
  };
  q.oninput = show;
  show();
}

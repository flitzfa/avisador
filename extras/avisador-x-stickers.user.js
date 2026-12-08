// ==UserScript==
// @name         Avisador · Stickers desde X
// @namespace    https://flitzfa.com.ar/avisador
// @version      1.2.1
// @description  Agrega un botón en cada tweet con foto, GIF o video para mandarlo como sticker de WhatsApp (con sonido en videos) por medio de Avisador.
// @author       flitzfa
// @match        https://x.com/*
// @match        https://twitter.com/*
// @match        https://mobile.x.com/*
// @match        https://mobile.twitter.com/*
// @grant        GM_xmlhttpRequest
// @grant        GM_getValue
// @grant        GM_setValue
// @grant        GM_addStyle
// @grant        GM_registerMenuCommand
// @connect      127.0.0.1
// @connect      api.fxtwitter.com
// @run-at       document-idle
// @noframes
// ==/UserScript==

(() => {
  'use strict';

  const BRIDGE = 'http://127.0.0.1:47321'; // tiene que coincidir con bridge.Addr de Avisador
  const TOKEN_KEY = 'avisadorToken';
  const SOUND_KEY = 'avisadorSound';
  const SVG_NS = 'http://www.w3.org/2000/svg';
  // Sirve para la versión vieja de X (data-testid) y para la nueva (noviembre 2026, sin data-testid).
  const MEDIA_SEL = '[data-engagement-action="media"], [data-testid="tweetPhoto"], [data-testid="videoPlayer"], [data-testid="videoComponent"], video';
  const PHOTO_SEL = '[data-engagement-action="media"] img, [data-testid="tweetPhoto"] img';
  // "Más opciones" (los tres puntitos) en varios idiomas; si no coincide, el primer botón de menú del encabezado.
  const MORE_LABEL = /^(más opciones|more|mais opções|plus d.options|weitere optionen|altre opzioni)$/i;

  // ---------- estilos ----------
  GM_addStyle(`
    .avs-btn { all: unset; box-sizing: border-box; display: inline-flex; align-items: center; justify-content: center;
      width: 34px; height: 34px; border-radius: 999px; cursor: pointer; color: rgb(113,118,123); flex: none;
      transition: background-color .15s, color .15s; position: relative; }
    .avs-btn:hover { background: rgba(29,155,240,.1); color: rgb(29,155,240); }
    .avs-btn:focus-visible { outline: 2px solid rgb(29,155,240); }
    .avs-btn svg { width: 18px; height: 18px; fill: none; stroke: currentColor; stroke-width: 1.8; stroke-linecap: round; stroke-linejoin: round; }
    .avs-btn.avs-busy { pointer-events: none; color: rgb(29,155,240); }
    .avs-btn.avs-busy svg { animation: avs-spin .9s linear infinite; }
    .avs-btn.avs-ok { color: rgb(0,186,124); }
    .avs-btn.avs-err { color: rgb(244,33,46); }
    @keyframes avs-spin { to { transform: rotate(360deg); } }

    .avs-toast { position: fixed; left: 50%; bottom: 28px; transform: translateX(-50%); z-index: 2147483647;
      max-width: min(420px, calc(100vw - 32px)); padding: 10px 16px; border-radius: 8px; font: 15px/20px system-ui, -apple-system, "Segoe UI", sans-serif;
      background: rgb(29,155,240); color: #fff; box-shadow: 0 4px 16px rgba(0,0,0,.25); pointer-events: none; }
    .avs-toast.avs-bad { background: rgb(244,33,46); }

    .avs-pick { position: fixed; z-index: 2147483647; padding: 12px; border-radius: 12px; display: grid; gap: 10px;
      background: rgb(21,32,43); color: #e7e9ea; box-shadow: 0 8px 28px rgba(0,0,0,.45); font: 14px/18px system-ui, -apple-system, "Segoe UI", sans-serif; }
    .avs-pick-title { font-weight: 700; }
    .avs-pick-grid { display: flex; gap: 8px; flex-wrap: wrap; max-width: 300px; }
    .avs-pick-item { all: unset; position: relative; width: 66px; height: 66px; border-radius: 8px; overflow: hidden; cursor: pointer;
      background: rgb(39,51,64); outline: 2px solid transparent; }
    .avs-pick-item:hover, .avs-pick-item:focus-visible { outline-color: rgb(29,155,240); }
    .avs-pick-item img { width: 100%; height: 100%; object-fit: cover; display: block; }
    .avs-pick-badge { position: absolute; left: 4px; bottom: 4px; padding: 0 5px; border-radius: 4px; font-size: 11px; line-height: 16px;
      background: rgba(0,0,0,.75); color: #fff; }
    .avs-pick-row { display: flex; gap: 8px; }
    .avs-pick-row button { all: unset; cursor: pointer; padding: 6px 14px; border-radius: 999px; font-weight: 700; }
    .avs-pick-row .avs-pick-all { background: rgb(29,155,240); color: #fff; }
    .avs-pick-row .avs-pick-cancel { border: 1px solid rgb(83,100,113); }
    .avs-pick-sound { display: flex; align-items: center; gap: 6px; font-size: 13px; color: #b6c2cf; cursor: pointer; user-select: none; }
    .avs-pick-sound input { accent-color: rgb(29,155,240); width: 15px; height: 15px; margin: 0; cursor: pointer; }
  `);

  // ---------- utilidades ----------
  function h(tag, attrs = {}, ...kids) {
    const n = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) {
      if (k === 'class') n.className = v;
      else if (k === 'text') n.textContent = v;
      else if (k.startsWith('on')) n.addEventListener(k.slice(2), v);
      else n.setAttribute(k, v);
    }
    n.append(...kids);
    return n;
  }

  function stickerIcon() {
    const svg = document.createElementNS(SVG_NS, 'svg');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('aria-hidden', 'true');
    // Hoja con la punta doblada: el ícono clásico de sticker.
    for (const d of ['M20 12.5V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h6.5', 'M20 12.5 12.5 20', 'M12.5 20v-4.5a3 3 0 0 1 3-3H20']) {
      const p = document.createElementNS(SVG_NS, 'path');
      p.setAttribute('d', d);
      svg.append(p);
    }
    return svg;
  }

  let toastTimer = 0;
  function toast(msg, bad = false) {
    document.querySelector('.avs-toast')?.remove();
    clearTimeout(toastTimer);
    const t = h('div', { class: 'avs-toast' + (bad ? ' avs-bad' : ''), role: 'status', text: msg });
    document.body.append(t);
    toastTimer = setTimeout(() => t.remove(), bad ? 6000 : 3500);
  }

  function gm(opts) {
    return new Promise((resolve, reject) => {
      GM_xmlhttpRequest({
        ...opts,
        onload: (r) => {
          let json = null;
          try { json = JSON.parse(r.responseText); } catch { /* no era JSON */ }
          resolve({ status: r.status, json });
        },
        onerror: () => reject(new Error('sin conexión')),
        ontimeout: () => reject(new Error('tardó demasiado')),
      });
    });
  }

  // ---------- token y Avisador ----------
  const soundEnabled = () => GM_getValue(SOUND_KEY, true) !== false;

  function getToken(force) {
    let t = GM_getValue(TOKEN_KEY, '');
    if (!t || force) {
      const v = prompt('Pegá el token de Avisador\n(Avisador › Ajustes › Stickers desde X › Copiar):', t);
      if (v === null) return '';
      t = v.trim();
      GM_setValue(TOKEN_KEY, t);
    }
    return t;
  }

  async function avisador(path, method, body) {
    const token = getToken(false);
    if (!token) throw new Error('Falta el token de Avisador.');
    let r;
    try {
      r = await gm({
        method,
        url: BRIDGE + path,
        headers: { 'Content-Type': 'application/json', 'X-Avisador-Token': token },
        data: body ? JSON.stringify(body) : undefined,
        timeout: 5 * 60 * 1000, // los videos tardan: descarga + conversión
      });
    } catch (err) {
      if (err.message === 'sin conexión') throw new Error('Avisador no responde. ¿Está abierto y con "Stickers desde X" activado en Ajustes?');
      throw new Error('Avisador ' + err.message + '.');
    }
    if (r.status === 0) throw new Error('Avisador no responde. ¿Está abierto y con "Stickers desde X" activado en Ajustes?');
    if (r.status === 401) {
      GM_setValue(TOKEN_KEY, '');
      throw new Error('El token no coincide. Tocá el botón de nuevo y pegá el que figura en Ajustes.');
    }
    if (r.status !== 200) throw new Error(r.json?.error ? capitalize(r.json.error) + '.' : `Avisador respondió ${r.status}.`);
    return r.json;
  }

  const capitalize = (s) => s.charAt(0).toUpperCase() + s.slice(1);

  // ---------- tweets y media ----------
  // ¿El elemento es de este tweet y no de un tweet citado adentro (otro <article> anidado)?
  const own = (article, el) => el.closest('article') === article;

  function tweetId(article) {
    // X vieja: el link con la hora es el del tweet.
    const old = article.querySelector('a[href*="/status/"] time')?.closest('a')?.getAttribute('href') || '';
    let m = old.match(/\/status\/(\d+)/);
    if (m) return m[1];
    // X nueva: el primer link propio a /usuario/status/ID (también sirve /photo/1 o /analytics).
    for (const a of article.querySelectorAll('a[href*="/status/"]')) {
      if (!own(article, a)) continue;
      m = (a.getAttribute('href') || '').match(/^\/[^/]+\/status\/(\d+)/);
      if (m) return m[1];
    }
    // Tweet abierto (la página del tweet).
    const here = location.pathname.match(/\/status\/(\d+)/);
    return here ? here[1] : null;
  }

  function photoUrl(u, size) {
    try {
      const x = new URL(u);
      if (x.hostname !== 'pbs.twimg.com') return u;
      x.searchParams.set('name', size);
      return x.toString();
    } catch {
      return u;
    }
  }

  // Elige un mp4 liviano pero con calidad suficiente para 512 px (el sticker es chico igual).
  function pickVideo(m) {
    const all = (Array.isArray(m.variants) ? m.variants : [])
      .filter((v) => v && v.url && /mp4/.test(v.content_type || v.container || v.url));
    const vs = all.filter((v) => typeof v.bitrate === 'number').sort((a, b) => a.bitrate - b.bitrate);
    if (vs.length) return (vs.find((v) => v.bitrate >= 600000) || vs[vs.length - 1]).url;
    if (all.length) return all[all.length - 1].url;
    return m.url;
  }

  function fromFx(m) {
    if (!m || !m.url) return null;
    if (m.type === 'photo') return { kind: 'image', url: photoUrl(m.url, 'large'), thumb: photoUrl(m.url, 'small') };
    if (m.type === 'video' || m.type === 'gif' || m.type === 'animated_gif') {
      return { kind: m.type === 'video' ? 'video' : 'gif', url: pickVideo(m), thumb: m.thumbnail_url || '' };
    }
    return null;
  }

  // Si FxTwitter falla: fotos y GIFs salen directo de la página; los videos comunes no (vienen troceados).
  function fromDom(article) {
    const out = [];
    article.querySelectorAll(PHOTO_SEL).forEach((img) => {
      if (img.src.includes('pbs.twimg.com/media/')) out.push({ kind: 'image', url: photoUrl(img.src, 'large'), thumb: photoUrl(img.src, 'small') });
    });
    article.querySelectorAll('video').forEach((v) => {
      const s = v.currentSrc || v.src || v.querySelector('source')?.src || '';
      if (s.startsWith('https://video.twimg.com/')) out.push({ kind: s.includes('/tweet_video/') ? 'gif' : 'video', url: s, thumb: v.poster || '' });
    });
    return out;
  }

  async function resolveMedia(article, id) {
    if (id) {
      try {
        const r = await gm({ method: 'GET', url: `https://api.fxtwitter.com/status/${id}`, timeout: 15000 });
        const t = r.json?.tweet;
        if (r.status === 200 && t) {
          const list = [...(t.media?.all || []), ...(t.quote?.media?.all || [])].map(fromFx).filter(Boolean);
          if (list.length) return list;
        }
      } catch { /* sigue con la página */ }
    }
    const dom = fromDom(article);
    if (!dom.length && article.querySelector('video')) {
      throw new Error('No pude encontrar el archivo del video (FxTwitter no respondió). Probá en un rato.');
    }
    return dom;
  }

  // ---------- selector cuando hay varias ----------
  function choose(anchor, media, defaultSound) {
    return new Promise((resolve) => {
      document.querySelector('.avs-pick')?.remove();
      let done = false;
      let sound = defaultSound;
      const finish = (items) => {
        if (done) return;
        done = true;
        box.remove();
        document.removeEventListener('mousedown', outside, true);
        document.removeEventListener('keydown', onKey, true);
        resolve(items ? { items, sound } : null);
      };
      const grid = h('div', { class: 'avs-pick-grid' });
      media.forEach((m, i) => {
        const label = m.kind === 'image' ? `Foto ${i + 1}` : m.kind === 'gif' ? `GIF ${i + 1}` : `Video ${i + 1}`;
        const item = h('button', { class: 'avs-pick-item', type: 'button', title: label, 'aria-label': label, onclick: (e) => { e.stopPropagation(); finish([m]); } });
        if (m.thumb) item.append(h('img', { src: m.thumb, alt: '' }));
        if (m.kind !== 'image') item.append(h('span', { class: 'avs-pick-badge', text: m.kind === 'gif' ? 'GIF' : '▶ video' }));
        grid.append(item);
      });
      const kids = [h('div', { class: 'avs-pick-title', text: '¿Cuál mandás como sticker?' }), grid];
      if (media.some((m) => m.kind === 'video')) {
        const cb = h('input', { type: 'checkbox', onchange: (e) => { sound = e.target.checked; } });
        cb.checked = sound;
        kids.push(h('label', { class: 'avs-pick-sound' }, cb, 'Con sonido (videos)'));
      }
      kids.push(h('div', { class: 'avs-pick-row' },
        h('button', { class: 'avs-pick-all', type: 'button', text: `Todas (${media.length})`, onclick: (e) => { e.stopPropagation(); finish(media); } }),
        h('button', { class: 'avs-pick-cancel', type: 'button', text: 'Cancelar', onclick: (e) => { e.stopPropagation(); finish(null); } })));
      const box = h('div', { class: 'avs-pick', role: 'dialog', 'aria-label': 'Elegí qué mandar como sticker' }, ...kids);
      box.addEventListener('click', (e) => e.stopPropagation());
      document.body.append(box);
      const r = anchor.getBoundingClientRect();
      const bw = box.offsetWidth, bh = box.offsetHeight;
      box.style.left = Math.max(8, Math.min(r.right - bw, innerWidth - bw - 8)) + 'px';
      box.style.top = (r.bottom + 6 + bh < innerHeight ? r.bottom + 6 : Math.max(8, r.top - bh - 6)) + 'px';
      box.querySelector('button')?.focus();
      const outside = (e) => { if (!box.contains(e.target)) finish(null); };
      const onKey = (e) => { if (e.key === 'Escape') finish(null); };
      document.addEventListener('mousedown', outside, true);
      document.addEventListener('keydown', onKey, true);
    });
  }

  // ---------- botón ----------
  const idleTitle = () => soundEnabled()
    ? 'Mandar como sticker a WhatsApp (videos con sonido; Shift+clic sin sonido)'
    : 'Mandar como sticker a WhatsApp (Shift+clic con sonido en videos)';

  function setState(btn, state, msg = '') {
    clearTimeout(btn._avsTimer);
    btn.classList.remove('avs-busy', 'avs-ok', 'avs-err');
    if (state !== 'idle') btn.classList.add('avs-' + state);
    btn.title = msg || idleTitle();
    btn.setAttribute('aria-busy', String(state === 'busy'));
    if (state === 'ok' || state === 'err') btn._avsTimer = setTimeout(() => setState(btn, 'idle'), state === 'ok' ? 2500 : 5000);
  }

  async function onClick(e) {
    e.preventDefault();
    e.stopPropagation(); // si no, X abre el tweet
    const btn = e.currentTarget;
    if (btn.classList.contains('avs-busy')) return;
    const article = btn.closest('article');
    if (!article) return;
    let sound = e.shiftKey ? !soundEnabled() : soundEnabled();
    try {
      if (!getToken(false)) throw new Error('Falta el token de Avisador.');
      setState(btn, 'busy', 'Buscando la foto o el video…');
      const media = await resolveMedia(article, tweetId(article));
      if (!media.length) throw new Error('No encontré fotos ni videos en este tweet.');
      let chosen = media;
      if (media.length > 1) {
        setState(btn, 'idle');
        const picked = await choose(btn, media, sound);
        if (!picked) return;
        chosen = picked.items;
        sound = picked.sound;
      }
      const animated = chosen.some((m) => m.kind !== 'image');
      let withSound = 0;
      for (let i = 0; i < chosen.length; i++) {
        const step = chosen.length > 1 ? ` (${i + 1}/${chosen.length})` : '';
        setState(btn, 'busy', (animated ? 'Haciendo el sticker, los videos tardan un poco…' : 'Mandando…') + step);
        const r = await avisador('/sticker', 'POST', {
          url: chosen[i].url,
          kind: chosen[i].kind,
          sound: chosen[i].kind === 'video' && sound,
        });
        if (r?.sound) withSound++;
      }
      setState(btn, 'ok', 'Enviado');
      if (chosen.length > 1) {
        toast(`✓ ${chosen.length} stickers enviados` + (withSound ? ` (${withSound} con sonido)` : ''));
      } else {
        toast(withSound ? '✓ Sticker con sonido enviado' : '✓ Sticker enviado');
      }
    } catch (err) {
      setState(btn, 'err', err.message);
      toast(err.message, true);
    }
  }

  function makeButton() {
    const btn = h('button', { class: 'avs-btn', type: 'button', 'aria-label': 'Mandar como sticker a WhatsApp', title: idleTitle() }, stickerIcon());
    btn.addEventListener('click', onClick);
    return btn;
  }

  function moreButton(article) {
    const old = article.querySelector('[data-testid="caret"]');
    if (old) return old;
    const menus = [...article.querySelectorAll('button[aria-haspopup="menu"]')].filter((b) => own(article, b));
    return menus.find((b) => MORE_LABEL.test((b.getAttribute('aria-label') || '').trim()))
      // Sin coincidencia de idioma: el primero que no sea repostear/compartir (esos traen números o acción).
      || menus.find((b) => !/\d/.test(b.getAttribute('aria-label') || '') && !b.hasAttribute('data-engagement-action'))
      || null;
  }

  function decorate(article) {
    if (article.querySelector('.avs-btn') || !article.querySelector(MEDIA_SEL)) return;
    const caret = moreButton(article);
    const host = caret?.parentElement;
    if (!host) return;
    const btn = makeButton();
    host.insertBefore(btn, caret);
    // Si quedó encima de los tres puntitos en vez de al lado, se pone la fila en horizontal.
    if (Math.abs(btn.getBoundingClientRect().top - caret.getBoundingClientRect().top) > 8) {
      host.style.display = 'flex';
      host.style.flexDirection = 'row';
      host.style.alignItems = 'center';
    }
  }

  let queued = false;
  function scan() {
    queued = false;
    // Solo los tweets "de afuera": los citados son un <article> dentro de otro.
    document.querySelectorAll('article').forEach((a) => {
      if (!a.parentElement?.closest('article')) decorate(a);
    });
  }
  new MutationObserver(() => {
    if (!queued) {
      queued = true;
      requestAnimationFrame(scan);
    }
  }).observe(document.body, { childList: true, subtree: true });
  scan();

  // ---------- menú de Tampermonkey ----------
  GM_registerMenuCommand('Cambiar token de Avisador', () => {
    if (getToken(true)) toast('Token guardado');
  });
  GM_registerMenuCommand('Alternar sonido en stickers de video', () => {
    const next = !soundEnabled();
    GM_setValue(SOUND_KEY, next);
    document.querySelectorAll('.avs-btn').forEach((b) => { if (!b.classList.contains('avs-busy')) b.title = idleTitle(); });
    toast(next ? '🔊 Sonido en videos: ACTIVADO' : '🔇 Sonido en videos: DESACTIVADO');
  });
  GM_registerMenuCommand('Probar conexión con Avisador', async () => {
    try {
      const r = await avisador('/ping', 'GET');
      toast(`Conectado a Avisador · WhatsApp ${r.connected ? 'conectado' : 'desconectado'} · Chat: ${r.target || 'sin elegir'}`, !r.connected || !r.target);
    } catch (err) {
      toast(err.message, true);
    }
  });
})();

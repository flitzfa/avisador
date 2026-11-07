# Avisador (Go) — diseño

Fecha: 2026-11-07 · Estado: aprobado en conversación, pendiente de revisión escrita.

## Objetivo

Reescribir el bot de WhatsApp "Avisador" (hoy Node.js + whatsapp-web.js + Chrome, ~900 MB entre dependencias y Chrome) como **una aplicación de escritorio Windows de un solo `.exe` (~30 MB)** que:

1. Es **portable**: corre desde un pendrive en cualquier Windows 10/11 x64 sin instalar nada.
2. Puede **regalarse**: copiar solo el `.exe` da una instalación limpia (sin sesión ni datos del dueño).
3. Tiene **primer uso guiado**: nombre + número del dueño → QR → listo.
4. Es una **aplicación**, no una página web: ventana propia, ícono, bandeja del sistema.
5. Permite **armar comandos** desde la app: texto con variables, archivos, consultas a URL, y **mensajes programados**.

### Lo que dijo el usuario
- Escenario: usarlo él mismo portable **y** regalar copias limpias.
- Prefiere algo liviano sin Node ni Chrome → eligió reescritura en Go.
- UI: opción A (Wails + WebView2).
- Funciones del día 1: stickers imagen+video, usuarios y permisos, comandos personalizados, inicio automático.
- Constructor de comandos: texto con variables, responder con archivo, mensajes programados, llamar a una URL.

### Supuestos (corregibles)
- Solo Windows 10/11 x64 (WebView2 viene con Windows 11; en Windows 10 suele estar por Edge).
- Fuera de alcance por ahora: métricas, registro de eventos detallado, diagnóstico, backups cifrados, Tailscale, panel web remoto, Linux/Mac.
- El proyecto Node actual (`Desktop\bot-whatsapp`) queda intacto como respaldo hasta que este lo reemplace.

## Tecnología

| Necesidad | Elección | Por qué |
|---|---|---|
| Lenguaje | Go 1.23+ | Un solo binario estático. |
| WhatsApp | `go.mau.fi/whatsmeow` | Protocolo multi-dispositivo nativo, sin navegador. |
| Base de datos | SQLite vía `modernc.org/sqlite` (Go puro, sin CGO) | Sesión de whatsmeow + datos de la app en un archivo. |
| Ventana | Wails v2 + WebView2 | Ventana nativa con UI en HTML/JS embebida en el `.exe`; sin CGO en Windows. |
| Frontend | HTML + CSS + JS sin framework ni build con npm | Cero toolchain extra; los assets se embeben con `embed`. |
| Sticker imagen y animado | `github.com/gen2brain/webp` (libwebp en WASM, sin CGO) + `golang.org/x/image` | WebP con pérdida (q80) y animado; reemplaza a img2webp. |
| Sticker video | `ffmpeg.exe` descargado bajo demanda a `datos\bin\` | No inflar el `.exe`; solo se baja si alguien pide un sticker de video. |
| Horarios | Función propia `NextRun` + chequeo cada 30 s | cron no soporta "una vez"; es poco código y testeable. |
| Autostart | Registro `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` (`golang.org/x/sys/windows/registry`) | Sin permisos de administrador. |
| Bandeja | `github.com/energye/systray` | Wails v2 no trae bandeja. Cerrar ventana ≠ apagar bot. |

## Estructura de carpetas

```
Avisador.exe
datos\                 ← se crea al lado del .exe en el primer arranque
  avisador.db          ← sesión WhatsApp + usuarios + comandos + programados + ajustes
  archivos\            ← archivos adjuntos a comandos (copiados, viajan con el pendrive)
  bin\ffmpeg.exe       ← solo si se pidió un sticker de video
  avisador.log         ← log rotativo (máx. 5 MB × 3)
```

Regla: **todas las rutas se resuelven relativas al `.exe`** (`os.Executable()`), nunca al directorio de usuario. Si `datos\` no es escribible (pendrive protegido), la app lo avisa y no arranca el bot.

## Componentes (paquetes Go)

Cada paquete tiene una sola responsabilidad y se prueba solo.

- `internal/store` — abre `avisador.db`, migraciones, CRUD de usuarios/comandos/programados/ajustes. Expone tipos de dominio, no SQL.
- `internal/wa` — envoltorio de whatsmeow: `Start()`, `Stop()`, `Logout()`, eventos (`QR`, `Connected`, `Disconnected`, `LoggedOut`, `Message`), `SendText`, `SendFile`, `SendSticker`, `ListChats`. Define una interfaz `Client` para poder usar un cliente falso en tests.
- `internal/bot` — recibe `Message`, decide qué comando corre, verifica permisos, ejecuta. Depende de `store` y de la interfaz `Client`.
- `internal/actions` — ejecuta una lista de pasos (`text`, `file`, `http`) con un contexto de variables. Puro, sin WhatsApp: devuelve "salidas" que `bot` envía.
- `internal/sticker` — imagen → WebP 512×512; video → WebP animado vía ffmpeg (máx. 10 s, acelerado si es más largo, mismo criterio que el bot actual); descarga de ffmpeg con verificación SHA-256.
- `internal/schedule` — carga programados desde `store`, los agenda con cron, al disparar ejecuta `actions` y envía al destino.
- `internal/autostart` — habilitar/deshabilitar/estado de la entrada `Run`; corrige la ruta si el `.exe` se movió.
- `internal/importer` — lee `data/config.json` del bot Node y crea usuarios y comandos personalizados (texto). La sesión no se migra.
- `app.go` + `frontend/` — capa Wails: métodos expuestos al JS y eventos hacia la UI. Sin lógica de negocio.

## Modelo de datos

```
users(id, name, phone, is_owner, created_at)
commands(id, name, trigger, match: exact|prefix|contains, enabled,
         scope: private|groups|both, allow_all, created_at)
command_allow(command_id, user_id)
steps(id, owner_kind: command|schedule, owner_id, position,
      kind: text|file|http, config_json)
schedules(id, name, enabled, spec, target_jid, target_name, created_at)
settings(key, value)   -- p.ej. power=on, autostart=on, system_commands=...
```

- Los comandos del sistema (`!sticker`/`!stk`, `!ayuda`/`!help`, `!mensaje`/`!decir`) son fijos en código; en `settings` solo se guarda si están habilitados y quién puede usarlos (mismo modelo "todos / usuarios marcados").
- Un disparador personalizado no puede chocar con uno del sistema (validación al guardar).
- El dueño (`is_owner`) siempre puede usar todo.

## Pasos de acción

Variables disponibles en todo texto/URL: `{nombre}` (nombre del usuario o el que muestra WhatsApp), `{texto}` (lo que sigue al disparador), `{fecha}`, `{hora}`, `{resultado}` (salida del último paso `http`).

| Paso | Config | Comportamiento |
|---|---|---|
| `text` | `options: [string]` | Elige una al azar (si hay una sola, esa), reemplaza variables, responde. |
| `file` | `path` (relativo a `datos\archivos\`), `caption` opcional | Envía como imagen/audio/video/documento según extensión. |
| `http` | `method: GET|POST`, `url`, `body` opcional, `json_path` opcional | Timeout 10 s, máx. 1 MB, solo http/https. Si es JSON y hay `json_path` (`a.b.0.c`), toma ese campo; si no, el cuerpo como texto (recortado a 2000 caracteres). Guarda en `{resultado}`; no responde solo. |

Si un paso falla: se detienen los siguientes, se responde "⚠️ No pude completar el comando." y se anota el error en el log y en la pestaña Inicio ("último error").

## Flujo de un mensaje

1. `wa` emite `Message` (ignora mensajes propios, de estado y de antes de conectar).
2. `bot` normaliza el texto (NFC, minúsculas, trim).
3. Si el bot está "apagado" (`power=off`), no hace nada.
4. Busca comando del sistema; si no, personalizado (orden: exacto > prefijo > contiene; empate → el más antiguo).
5. Verifica alcance (privado/grupo) y permisos; si no tiene permiso, no responde (silencio, igual que hoy).
6. Ejecuta y envía, citando el mensaje original.

## Interfaz (Wails)

Secciones en barra lateral:

- **Inicio**: estado (Conectado / Esperando QR / Desconectado), QR grande cuando hace falta, interruptor **Bot encendido/apagado**, número conectado, botón "Cerrar sesión de WhatsApp", último error.
- **Usuarios**: lista, agregar/editar/borrar (nombre + número con código de país).
- **Comandos**: lista a la izquierda, editor a la derecha (disparador, coincidencia, alcance, quién, pasos con "+ Agregar paso", reordenar, borrar), recuadro **Probar** que simula un mensaje y muestra las salidas sin tocar WhatsApp (los pasos `http` sí se ejecutan de verdad en la prueba; los `file` se muestran como "📎 archivo").
- **Programados**: lista, editor (nombre, horario con selector simple: una vez / diario / días de semana / cada N minutos, destino elegido de los chats de WhatsApp, pasos).
- **Ajustes**: inicio automático con Windows, comandos del sistema (habilitar y permisos), "Importar del bot anterior…", carpeta de datos (abrir), versión.

**Primer uso** (si no hay dueño en la base): asistente de 3 pantallas — bienvenida → nombre y número → QR → "¡Listo!".

**Bandeja**: cerrar la ventana la oculta; menú de bandeja con Abrir, Encender/Apagar bot, Salir. Una sola instancia: abrir el `.exe` de nuevo trae la ventana existente al frente (mutex con nombre + mensaje a la instancia activa).

**Inicio automático**: arranca con `--minimized` (directo a bandeja).

## Errores y resiliencia

- Desconexión: whatsmeow reconecta solo; la UI muestra el estado. `LoggedOut` → se borra la sesión y se vuelve a mostrar el QR.
- Panic dentro del manejo de un mensaje o de un programado: se recupera, se loguea, el bot sigue.
- ffmpeg: si falla la descarga o el hash no coincide, el sticker de video responde "⚠️ No pude preparar el conversor de video, probá más tarde."
- Base de datos: modo WAL; escrituras desde la UI y el bot serializadas por el paquete `store`.
- Exe movido con autostart activo: al arrancar, si la entrada `Run` apunta a otra ruta, se actualiza.

## Seguridad

- Paso `http`: solo `http`/`https`, timeout y tamaño máximos, sin seguir más de 3 redirecciones. Lo configura únicamente el dueño desde la app (no hay forma de crear comandos desde WhatsApp).
- Archivos de comandos: se copian a `datos\archivos\`; los nombres se sanean y nunca se aceptan rutas fuera de esa carpeta.
- ffmpeg descargado solo desde una URL fija con SHA-256 fijo en el código.
- Los números se guardan en la base local; no se envían a ningún servicio.

## Pruebas

- Unitarias Go (`go test ./...`): coincidencia de disparadores y prioridad, permisos y alcance, reemplazo de variables, pasos `text`/`file`/`http` (con `httptest`), `json_path`, cálculo de horarios, store con base temporal, autostart con una clave de registro de prueba, importador con un `config.json` de ejemplo, sticker de imagen (dimensiones y formato del WebP).
- `bot` con un `wa.Client` falso: flujo completo mensaje → respuesta.
- Prueba manual final (el usuario, con un número de prueba): QR, `!ayuda`, sticker imagen y video, un comando con cada tipo de paso, un programado, autostart, copia limpia en otra PC/pendrive.

## Orden de construcción

1. Esqueleto: Wails abre ventana, whatsmeow conecta por QR, responde `!ayuda`.
2. Store, usuarios, permisos, asistente de primer uso.
3. Stickers imagen + video (ffmpeg bajo demanda).
4. Constructor de comandos (pasos + probador).
5. Programados.
6. Autostart, bandeja, una sola instancia, importador, compilación final.

## Requisitos de desarrollo

- Instalar Go (winget `GoLang.Go`) y Wails CLI (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`). Solo para compilar; el usuario final no necesita nada.

## Riesgos

- whatsmeow, como toda integración no oficial, puede romperse con cambios de WhatsApp y existe riesgo de bloqueo del número. Recomendado probar primero con un número secundario.
- `gen2brain/webp` (WASM) puede ser lento en videos largos; los perfiles de compresión limitan los cuadros (máx. 10 s × 10 fps).
- Windows 10 sin WebView2: la app muestra un mensaje con el enlace de instalación del runtime oficial de Microsoft.

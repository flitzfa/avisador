# Avisador

## Qué es

Avisador es un bot de WhatsApp para Windows. Lo abrís con doble clic, escaneás un QR con tu teléfono y listo: tus contactos pueden mandarte comandos como `!sticker` y el bot responde solo. No hay que instalar nada: es un único archivo, `Avisador.exe` (unos 28 MB).

## Cómo empezar

1. Hacé doble clic en `Avisador.exe`.
2. Seguí el asistente: te pide tu nombre y tu número de WhatsApp (sos el dueño del bot) y te muestra un QR.
3. En el teléfono: WhatsApp > Dispositivos vinculados > Vincular un dispositivo, y escaneá el QR.

Si cerrás la ventana, el bot sigue funcionando en la bandeja del sistema (junto al reloj). El menú de ese ícono tiene Abrir, Encender bot / Apagar bot y Salir; para cerrarlo del todo usá "Salir". Si abrís el .exe de nuevo, te muestra la ventana que ya estaba abierta.

## Usarlo desde un pendrive

Todo se guarda al lado del `.exe`, en la carpeta `datos\`. Copiá la carpeta completa (el `.exe` y `datos\`) a un pendrive u otra PC y se abre ya conectado a WhatsApp, con tus usuarios y comandos. Si la carpeta no se puede escribir (pendrive protegido, carpeta de solo lectura), el bot te muestra un error. El componente de la ventana (WebView2) guarda una pequeña caché en la carpeta de usuario de Windows de cada PC.

## Regalarlo

Copiá **solo** `Avisador.exe`, sin `datos\`. La otra persona lo abre y arranca limpio: sin tu sesión de WhatsApp, usuarios ni comandos.

## Comandos integrados

Vienen con el bot y se editan en **Comandos › Integrados**: nombre, descripción, disparadores, si está activado, quién lo puede usar, dónde responde (privados, grupos o ambos) y los textos que contesta (con `{nombre}`, `{texto}`, `{fecha}`, `{hora}`). No se pueden borrar ni cambiar lo que hacen; "Restaurar por defecto" los deja como venían (sin tocar activado ni permisos). Los disparadores por defecto son:

| Comando | Qué hace |
|---|---|
| `!sticker` o `!stk` | Convierte en sticker una imagen o video (mandado junto al comando o citado). Los videos usan hasta 10 s; si son más largos se aceleran. Máximo 64 MB. |
| `!ayuda` o `!help` | Lista los comandos que esa persona puede usar. |
| `!mensaje` o `!decir` | Repite lo que escribas después. Ej: `!mensaje Hola`. |

Para los stickers de video el bot descarga una vez `ffmpeg.exe` (y verifica su hash) en `datos\bin\`; hace falta internet esa primera vez.

## Armar tus comandos

Cada comando tiene un disparador (por ejemplo `!clima`) y una lista de pasos que se ejecutan en orden:

- **Texto**: una o más opciones; se elige una al azar.
- **Archivo**: manda un archivo de la carpeta `datos\archivos\`, con un texto opcional.
- **URL**: consulta una página (GET o POST). Con una ruta JSON podés quedarte solo con un dato; si no, usa la respuesta completa.

Variables que podés usar dentro de los textos, URLs y cuerpos:

| Variable | Qué es | Ejemplo |
|---|---|---|
| `{nombre}` | Nombre de quien escribe | `Hola {nombre}!` |
| `{texto}` | Lo que escribió después del comando | `!clima Rosario` y la URL `https://wttr.in/{texto}?format=3` |
| `{fecha}` | Fecha de hoy (dd/mm/aaaa) | `Hoy es {fecha}` |
| `{hora}` | Hora actual (hh:mm) | `Son las {hora}` |
| `{resultado}` | Lo que devolvió el paso URL anterior | `El clima: {resultado}` |

Ejemplo completo, `!clima`: paso 1 URL `https://wttr.in/{texto}?format=3`; paso 2 texto `{resultado}`. Cada comando decide quién puede usarlo: todos o ciertos usuarios (el dueño siempre puede).

## Stickers desde X (Twitter)

Con el script de Tampermonkey `extras/avisador-x-stickers.user.js`, cada tweet con foto, GIF o video muestra un botoncito al lado de los tres puntitos. Al tocarlo, Avisador baja ese archivo, lo convierte en sticker y lo manda al chat que elijas (por ejemplo, tu grupo personal).

1. En Avisador: **Ajustes › Stickers desde X (Twitter)**, activalo y elegí el chat.
2. En el navegador: instalá Tampermonkey, creá un script nuevo y pegá el contenido de `extras/avisador-x-stickers.user.js`.
3. La primera vez que toques el botón te pide el token: copialo desde Ajustes y pegalo.

Si un tweet tiene varias fotos o videos, te muestra una mini lista para elegir uno o mandar todos. Para los videos usa la API pública de FxTwitter (api.fxtwitter.com) para encontrar el archivo mp4.

Cómo está armado: Avisador escucha solo en `127.0.0.1:47321` (nada de afuera de la PC puede entrar), pide el token en el header `X-Avisador-Token` y solo baja archivos de `pbs.twimg.com` y `video.twimg.com`. Si cambiás el token, el script te lo vuelve a pedir.

## Mensajes programados

Mandan los pasos que armes a un chat elegido: una sola vez (fecha y hora), todos los días, ciertos días de la semana, o cada tantos minutos.

## Inicio con Windows y bandeja

En Ajustes, activá "Iniciar con Windows". Arranca minimizado en la bandeja, sin abrir la ventana. Si movés el `.exe` de lugar, la ruta se corrige sola la próxima vez que lo abras.

## Importar del bot anterior

Si venías usando el bot viejo (Node): en Ajustes › Bot anterior, tocá "Importar del bot anterior…" y elegí su `data\config.json`. Trae usuarios y comandos.

## Dónde están tus datos

Todo dentro de `datos\`, al lado del `.exe`:

- `datos\avisador.db`: usuarios, comandos, programados y la sesión de WhatsApp.
- `datos\archivos\`: los archivos que mandan tus comandos.
- `datos\bin\ffmpeg.exe`: conversor de video, se descarga solo.
- `datos\avisador.log`: registro de lo que pasó (se rota solo, tope de unos 15 MB).

Para hacer una copia de seguridad, copiá la carpeta `datos\`.

## Riesgos

Avisador usa una integración **no oficial** de WhatsApp (whatsmeow). WhatsApp puede bloquear números que usen bots. Probalo primero con un número secundario, no con el que más usás.

## Para desarrolladores

- Requisitos: Go 1.27.3 (la versión que pide `go.mod`) y la CLI de Wails v2. No hace falta npm: el frontend es HTML/JS plano en `frontend/dist`.
- Tests: `go test ./...` (y `go vet ./...`).
- Compilar: `wails build -clean -trimpath -webview2 browser -ldflags "-s -w"` genera `build\bin\Avisador.exe` (29.677.568 bytes, unos 28 MB). Con `-webview2 browser`, si falta WebView2 en la PC abre la página de descarga de Microsoft.
- `AVISADOR_ROOT`: carpeta de datos alternativa (útil con `wails dev` y en tests).
- `AVISADOR_FFMPEG`: ruta a un `ffmpeg.exe` para correr el test de video; sin esa variable el test se saltea.
- Versión y datos del producto: bloque `info` de `wails.json` (alimenta `build/windows/info.json`).

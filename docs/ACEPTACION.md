# Verificación manual de aceptación

Hacela con un número de prueba.

- [ ] Copiar solo `Avisador.exe` a un pendrive, abrirlo en otra PC sin Go/Node: aparece el asistente, el QR, y `!ayuda` responde.
- [ ] Copiar la carpeta con `datos\` a otra PC: abre ya conectado, con usuarios y comandos.
- [ ] Sticker de imagen y sticker de video funcionan.
- [ ] Un comando con cada tipo de paso (texto, archivo, URL) funciona.
- [ ] Un mensaje programado se envía.
- [ ] El inicio con Windows (autostart) funciona: arranca en la bandeja.
- [ ] Abrir desde un pendrive con protección contra escritura (o carpeta de solo lectura): muestra el error de `datos\` no escribible.
- [ ] Apagá la PC con mensajes pendientes (ej. un `!ayuda`) y al prender: el bot no responde mensajes viejos.
- [ ] Sticker de video con una conexión lenta (la primera vez descarga ~92 MB).
- [ ] Abrir `Avisador.exe` por segunda vez trae al frente la ventana que ya estaba abierta.
- [ ] Cambiar el disparador de !sticker a !s en Comandos › Integrados y comprobar que !s funciona y el viejo no
- [ ] Stickers desde X: con el puente activado y un chat elegido, el botón del userscript manda como sticker una foto, un GIF y un video; un tweet con varias fotos muestra la lista; con el token mal, el script avisa y lo vuelve a pedir.

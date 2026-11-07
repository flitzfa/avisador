# Avisador (Go) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Un `Avisador.exe` portable (Wails + whatsmeow) que conecta WhatsApp por QR, responde comandos del sistema y comandos armados en la app, hace stickers, manda mensajes programados y se inicia con Windows.

**Architecture:** Paquetes Go chicos bajo `internal/` (store, wa, actions, bot, sticker, schedule, autostart, importer, paths) con la lógica; `package main` (`main.go`, `app.go`) solo une piezas y expone métodos a la UI. La UI es HTML/CSS/JS con módulos ES, sin npm, embebida con `embed` y servida por Wails v2 en una ventana WebView2.

**Tech Stack:** Go ≥ 1.24, Wails v2, go.mau.fi/whatsmeow, modernc.org/sqlite, github.com/gen2brain/webp, golang.org/x/image, github.com/skip2/go-qrcode, github.com/energye/systray, golang.org/x/sys/windows/registry, ffmpeg.exe (descargado bajo demanda).

**Spec:** `docs/superpowers/specs/2026-11-07-avisador-go-design.md`

## Global Constraints

- Solo Windows 10/11 x64. Sin CGO (`CGO_ENABLED=0` debe compilar).
- Todas las rutas de datos relativas al `.exe`: `datos\avisador.db`, `datos\archivos\`, `datos\bin\ffmpeg.exe`, `datos\avisador.log` (máx. 5 MB × 3).
- Una sola base: `datos\avisador.db` comparte tablas de whatsmeow (`whatsmeow_*`) y de la app. DSN: `file:<ruta>?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)`, driver `"sqlite"`.
- Textos de UI y respuestas del bot en español rioplatense neutro (vos).
- Comandos del sistema fijos: `echo` = `!mensaje`/`!decir`, `sticker` = `!sticker`/`!stk`, `help` = `!ayuda`/`!help`.
- Paso `http`: solo http/https, timeout 10 s, máx. 1 MB de respuesta, máx. 3 redirecciones, texto recortado a 2000 caracteres.
- Error en un paso: se envían las salidas ya producidas y luego exactamente `⚠️ No pude completar el comando.`
- Stickers: lienzo 512×512 transparente; imagen WebP con pérdida q80; video máx. 10 s, acelerado `d/10` solo si `d > 10.5`, máx. 500 KB, perfiles de compresión copiados del bot Node (Task 7).
- Sin permiso → silencio (no se responde nada).
- Bot apagado (`power=off`, persistido en settings) → no se procesa ningún mensaje ni programado.
- Commits frecuentes; cada commit termina con `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **Remitente llega como LID (`@lid`) y no como teléfono** — los permisos deben seguir funcionando: se resuelve el teléfono con `SenderAlt` o con el almacén de LIDs de whatsmeow. Test en Task 3.
2. **Número argentino o mexicano cargado sin el 9 / 1 móvil** (`+54 11…` vs JID `54911…`, `+52 55…` vs `52155…`) — tiene que coincidir igual. Test en Task 2.
3. **Las respuestas del propio bot no deben volver a disparar comandos** (`!mensaje !mensaje hola` no puede entrar en bucle cuando el dueño usa la misma cuenta). Tests en Task 3 y Task 5.
4. **Pendrive en otra letra de unidad o carpeta movida** — el autostart se corrige solo al arrancar; si `datos\` no es escribible se muestra un error claro en vez de fallar en silencio. Tests en Task 1 y Task 10.
5. **`!sticker` sin adjunto, con audio/documento, o con video enorme** — respuesta amable, nunca un crash ni un bloqueo del bot. Tests en Task 7.

---

## File Structure

```
avisador/
  go.mod
  main.go                  wails.Run, opciones de ventana, single instance, --minimized
  app.go                   type App: métodos expuestos a JS, arma todas las piezas
  tray.go                  bandeja del sistema
  wails.json               sin comandos de frontend (no npm)
  build/appicon.png        ícono 1024×1024
  frontend/dist/
    index.html
    css/app.css
    js/api.js              envoltorio de window.go.main.App y window.runtime
    js/main.js             barra lateral, router de vistas, eventos "state"
    js/wizard.js  js/inicio.js  js/usuarios.js  js/comandos.js
    js/programados.js  js/ajustes.js  js/steps.js (editor de pasos, compartido)
  internal/paths/          DataDir, FilesDir, BinDir, Writable
  internal/store/          store.go, users.go, commands.go, schedules.go, settings.go, phone.go
  internal/wa/             service.go, incoming.go, sentids.go, fake.go
  internal/actions/        actions.go, vars.go, jsonpath.go
  internal/bot/            bot.go, match.go, system.go
  internal/sticker/        image.go, video.go, ffmpeg.go
  internal/schedule/       next.go, runner.go
  internal/autostart/      autostart.go
  internal/importer/       importer.go
```

---

### Task 1: Toolchain, scaffold, paths y base de datos

**Files:**
- Create: `go.mod`, `internal/paths/paths.go`, `internal/store/store.go`, `internal/store/settings.go`
- Test: `internal/paths/paths_test.go`, `internal/store/store_test.go`

**Interfaces:**
- Produces:
  - `paths.Root() string` (carpeta del `.exe` vía `os.Executable()` + `filepath.EvalSymlinks`; si `AVISADOR_ROOT` está definida, se usa esa — solo para tests y `wails dev`)
  - `paths.DataDir(root string) string`, `paths.FilesDir(root) string`, `paths.BinDir(root) string`
  - `paths.EnsureWritable(dir string) error` — crea la carpeta y prueba escribir/borrar un archivo `.probe`; error en español: `no se puede escribir en <dir>: <causa>`
  - `store.Open(path string) (*Store, error)` — abre con el DSN global, corre migraciones idempotentes (tabla `schema_version`)
  - `(*Store).DB() *sql.DB`, `(*Store).Close() error`
  - `(*Store).GetSetting(key string) (value string, ok bool, err error)`, `(*Store).SetSetting(key, value string) error`

- [ ] **Step 1: Instalar Go y Wails**

Run: `winget install --id GoLang.Go -e --silent` y luego (nueva terminal) `go install github.com/wailsapp/wails/v2/cmd/wails@latest`, `wails doctor`
Expected: `go version` ≥ 1.24; `wails doctor` reporta WebView2 instalado. (Si `wails doctor` se queja de npm, ignorarlo: no se usa.)

- [ ] **Step 2: `go mod init avisador` y agregar `modernc.org/sqlite`**

- [ ] **Step 3: Tests que fallan**

```go
func TestEnsureWritable_CreatesDir(t *testing.T) {
    dir := filepath.Join(t.TempDir(), "datos")
    if err := paths.EnsureWritable(dir); err != nil { t.Fatal(err) }
    if _, err := os.Stat(dir); err != nil { t.Fatal(err) }
    entries, _ := os.ReadDir(dir); if len(entries) != 0 { t.Fatal("dejó el archivo .probe") }
}
func TestEnsureWritable_ReadOnlyFails(t *testing.T) {
    dir := t.TempDir(); f := filepath.Join(dir, "archivo")
    os.WriteFile(f, nil, 0o600)
    err := paths.EnsureWritable(filepath.Join(f, "datos")) // padre es un archivo → no se puede crear
    if err == nil || !strings.Contains(err.Error(), "no se puede escribir") { t.Fatalf("got %v", err) }
}
func TestRoot_EnvOverride(t *testing.T) { t.Setenv("AVISADOR_ROOT", `C:\x`); if paths.Root() != `C:\x` { t.Fatal() } }

func TestOpen_MigratesTwiceAndSettings(t *testing.T) {
    p := filepath.Join(t.TempDir(), "a.db")
    s, err := store.Open(p); if err != nil { t.Fatal(err) }
    if err := s.SetSetting("power", "on"); err != nil { t.Fatal(err) }
    s.Close()
    s, err = store.Open(p); if err != nil { t.Fatal(err) } // migración idempotente
    v, ok, _ := s.GetSetting("power"); if !ok || v != "on" { t.Fatal(v) }
    _, ok, _ = s.GetSetting("nada"); if ok { t.Fatal("clave inexistente") }
}
```

- [ ] **Step 4: Run** `go test ./internal/...` — Expected: FAIL (paquetes no existen)

- [ ] **Step 5: Implementar** `paths` y `store.Open` + `settings`. Migración v1 crea todas las tablas de la app de una vez:

```sql
CREATE TABLE settings(key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE users(id INTEGER PRIMARY KEY, name TEXT NOT NULL, phone TEXT NOT NULL UNIQUE, is_owner INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL);
CREATE TABLE commands(id INTEGER PRIMARY KEY, name TEXT NOT NULL, trigger TEXT NOT NULL UNIQUE, match TEXT NOT NULL, enabled INTEGER NOT NULL, scope TEXT NOT NULL, allow_all INTEGER NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE command_allow(command_id INTEGER NOT NULL REFERENCES commands(id) ON DELETE CASCADE, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, PRIMARY KEY(command_id, user_id));
CREATE TABLE schedules(id INTEGER PRIMARY KEY, name TEXT NOT NULL, enabled INTEGER NOT NULL, spec TEXT NOT NULL, target_jid TEXT NOT NULL, target_name TEXT NOT NULL, next_run_at TEXT, created_at TEXT NOT NULL);
CREATE TABLE steps(id INTEGER PRIMARY KEY, owner_kind TEXT NOT NULL, owner_id INTEGER NOT NULL, position INTEGER NOT NULL, kind TEXT NOT NULL, config TEXT NOT NULL);
```

- [ ] **Step 6: Run** `go test ./internal/...` — Expected: PASS

- [ ] **Step 7: Commit** `feat: paths portables y base SQLite con migraciones`

---

### Task 2: Store — usuarios, comandos, programados, comandos del sistema, teléfonos

**Files:**
- Create: `internal/store/phone.go`, `internal/store/users.go`, `internal/store/commands.go`, `internal/store/schedules.go`
- Modify: `internal/store/settings.go`
- Test: `internal/store/phone_test.go`, `internal/store/crud_test.go`

**Interfaces:**
- Consumes: `store.Open`, `GetSetting/SetSetting` (Task 1)
- Produces:

```go
type User struct { ID int64; Name, Phone string; IsOwner bool }
type Step struct { ID int64; Kind string /* "text"|"file"|"http" */; Config json.RawMessage }
type Command struct {
    ID int64; Name, Trigger string
    Match string   // "exact"|"prefix"|"contains"
    Enabled bool
    Scope string   // "private"|"groups"|"both"
    AllowAll bool; AllowUserIDs []int64; Steps []Step
}
type ScheduleSpec struct {
    Kind string        // "once"|"daily"|"weekly"|"every"
    At string          // "HH:MM" (once, daily, weekly)
    Date string        // "YYYY-MM-DD" (once)
    Days []int         // 0=domingo … 6=sábado (weekly)
    EveryMinutes int   // every
}
type Schedule struct {
    ID int64; Name string; Enabled bool; Spec ScheduleSpec
    TargetJID, TargetName string; Steps []Step; NextRunAt *time.Time
}
type SystemCommand struct { ID string; Enabled, AllowAll bool; AllowUserIDs []int64 }

func NormalizePhone(s string) (string, error)   // solo dígitos; 8–15 dígitos o error "número inválido: usá código de país, ej. +54 9 11 1234 5678"
func PhonesMatch(a, b string) bool              // iguales, o equivalentes AR (54X ↔ 549X) / MX (52X ↔ 521X)

(*Store).ListUsers() ([]User, error); SaveUser(u *User) error; DeleteUser(id int64) error; Owner() (*User, error) // nil,nil si no hay
(*Store).ListCommands() ([]Command, error); SaveCommand(c *Command) error; DeleteCommand(id int64) error
(*Store).ListSchedules() ([]Schedule, error); SaveSchedule(s *Schedule) error; DeleteSchedule(id int64) error; SetNextRun(id int64, t *time.Time) error
(*Store).GetSystemCommand(id string) (SystemCommand, error); SaveSystemCommand(c SystemCommand) error
```

- `Save*` con `ID == 0` inserta y completa `ID`; si no, actualiza. Guardar comando/programado reemplaza todos sus pasos y permisos en una transacción.
- `SaveUser` normaliza `Phone`. Si `IsOwner`, desmarca a cualquier otro dueño. `Trigger` se guarda tal como llega (la normalización la hace `bot`).
- Sistema guardado como JSON en settings `syscmd.<id>`. Valores por defecto si no existe: `help` y `sticker` → `Enabled:true, AllowAll:true`; `echo` → `Enabled:true, AllowAll:false` (solo dueño).

- [ ] **Step 1: Tests que fallan**

```go
func TestNormalizePhone(t *testing.T) {
    got, err := store.NormalizePhone("+54 9 11 1234-5678"); if err != nil || got != "5491112345678" { t.Fatal(got, err) }
    if _, err := store.NormalizePhone("123"); err == nil { t.Fatal("corto") }
}
func TestPhonesMatch(t *testing.T) {
    cases := []struct{ a, b string; want bool }{
        {"5491112345678", "5491112345678", true},
        {"541112345678", "5491112345678", true},  // AR sin 9
        {"5215512345678", "525512345678", true},  // MX con/sin 1
        {"5491112345678", "5491112345679", false},
        {"14155550100", "14155550100", true},
    }
    for _, c := range cases { if store.PhonesMatch(c.a, c.b) != c.want { t.Errorf("%v", c) } }
}
func TestCommandRoundTripWithStepsAndAllow(t *testing.T) {
    // usuario u, comando con 2 pasos y AllowUserIDs [u.ID]; ListCommands lo devuelve igual;
    // guardar de nuevo con 1 paso → ListCommands tiene 1 paso; DeleteUser(u) → AllowUserIDs vacío
}
func TestSingleOwner(t *testing.T) { /* SaveUser(a, owner) y SaveUser(b, owner) → Owner() es b y a.IsOwner false */ }
func TestDuplicateTriggerFails(t *testing.T) { /* dos comandos "!hola" → el segundo SaveCommand devuelve error */ }
func TestSystemCommandDefaults(t *testing.T) {
    // GetSystemCommand("echo") → Enabled true, AllowAll false; "sticker" AllowAll true; guardar y releer
}
func TestScheduleSpecRoundTrip(t *testing.T) { /* weekly Days [1,3,5] At "09:00" sobrevive Save/List; SetNextRun nil y no-nil */ }
```

- [ ] **Step 2: Run** `go test ./internal/store/` — Expected: FAIL
- [ ] **Step 3: Implementar** los archivos listados.
- [ ] **Step 4: Run** `go test ./internal/store/` — Expected: PASS
- [ ] **Step 5: Commit** `feat: store de usuarios, comandos y programados`

---

### Task 3: Cliente de WhatsApp (whatsmeow)

**Files:**
- Create: `internal/wa/incoming.go`, `internal/wa/sentids.go`, `internal/wa/service.go`, `internal/wa/fake.go`
- Test: `internal/wa/incoming_test.go`, `internal/wa/sentids_test.go`

**Interfaces:**
- Consumes: `(*store.Store).DB()` (Task 1)
- Produces:

```go
type MediaKind string // "image"|"video"|"gif"|"other"|""
type Incoming struct {
    ID, ChatJID string
    SenderPhone string // dígitos; "" si no se pudo resolver
    SenderName string  // PushName
    IsGroup, FromMe bool
    Text string        // conversation / extendedText / caption
    Media MediaKind     // del mensaje, o del citado si el mensaje no trae media
}
type Chat struct { JID, Name string; IsGroup bool }
type Client interface {
    SendText(ctx context.Context, chatJID, text string, quote *Incoming) error
    SendFile(ctx context.Context, chatJID, path, caption string, quote *Incoming) error
    SendSticker(ctx context.Context, chatJID string, webp []byte, animated bool, quote *Incoming) error
    DownloadMedia(ctx context.Context, m *Incoming) ([]byte, error)
    ListChats(ctx context.Context) ([]Chat, error)
}
type State string // "starting"|"qr"|"connected"|"disconnected"|"loggedout"
type Event struct { State State; QR string; Phone string; Message *Incoming }
func NewService(db *sql.DB, onEvent func(Event)) (*Service, error) // sqlstore.NewWithDB(db, "sqlite", log) + Upgrade
func (s *Service) Start(ctx context.Context) error   // si no hay sesión: GetQRChannel → Event{State:"qr", QR:code}
func (s *Service) Stop()
func (s *Service) Logout(ctx context.Context) error   // cierra sesión y vuelve a Start (nuevo QR)
func (s *Service) State() (State, string /*phone propio*/)
// *Service implementa Client.

func ResolvePhone(sender, senderAlt types.JID, lookup func(types.JID) (types.JID, error)) string
type SentIDs struct{...}; func NewSentIDs(max int) *SentIDs; Add(id string); Has(id string) bool

type Fake struct { Sent []FakeSent; Media []byte; Chats []Chat } // implementa Client, registra cada envío
type FakeSent struct { Kind, ChatJID, Text, Path string; Sticker []byte; QuoteID string }
```

- Para cada `events.Message`: ignorar `broadcast`/estado y mensajes cuyo ID esté en `SentIDs` (cada `Send*` agrega el ID devuelto por `SendMessage`; `SentIDs` de tamaño 500). `FromMe` se entrega igual (el dueño puede usar su propia cuenta).
- `ResolvePhone`: si `sender.Server == types.DefaultUserServer` → `sender.User`; si es `types.HiddenUserServer` (LID) → `senderAlt.User` si `senderAlt` es PN, si no `lookup(sender)` (en el servicio: `client.Store.LIDs.GetPNForLID`); si falla → `""`. Quitar sufijo de dispositivo (usar `ToNonAD()`).
- Respuestas citan el original (`ContextInfo{StanzaID, Participant, QuotedMessage}`). `SendFile` elige Image/Audio/Video/Document por extensión (`.jpg .jpeg .png .webp` / `.mp3 .ogg .m4a .opus` / `.mp4 .mov` / resto) con `client.Upload`.
- `ListChats`: grupos de `GetJoinedGroups` + contactos de `Store.Contacts.GetAllContacts`, ordenados por nombre.
- `events.LoggedOut` (sesión cerrada desde el teléfono): borrar el dispositivo del store y volver a `Start` → nuevo QR. `events.Disconnected`: estado `disconnected`; whatsmeow reconecta solo (`EnableAutoReconnect = true`).
- Verificar firmas exactas de whatsmeow en pkg.go.dev al implementar (las últimas versiones reciben `context.Context` en `sqlstore` y `Upload`).

- [ ] **Step 1: Tests que fallan**

```go
func TestResolvePhone(t *testing.T) {
    pn := types.NewJID("5491112345678", types.DefaultUserServer)
    lid := types.NewJID("123456789", types.HiddenUserServer)
    noLookup := func(types.JID) (types.JID, error) { return types.EmptyJID, errors.New("x") }
    if got := wa.ResolvePhone(pn, types.EmptyJID, noLookup); got != "5491112345678" { t.Fatal(got) }
    if got := wa.ResolvePhone(lid, pn, noLookup); got != "5491112345678" { t.Fatal(got) }       // SenderAlt
    found := func(types.JID) (types.JID, error) { return pn, nil }
    if got := wa.ResolvePhone(lid, types.EmptyJID, found); got != "5491112345678" { t.Fatal(got) } // almacén LID
    if got := wa.ResolvePhone(lid, types.EmptyJID, noLookup); got != "" { t.Fatal(got) }
    dev := types.JID{User: "5491112345678", Server: types.DefaultUserServer, Device: 3}
    if got := wa.ResolvePhone(dev, types.EmptyJID, noLookup); got != "5491112345678" { t.Fatal(got) }
}
func TestSentIDsEvictsOldest(t *testing.T) {
    s := wa.NewSentIDs(2); s.Add("a"); s.Add("b"); s.Add("c")
    if s.Has("a") || !s.Has("b") || !s.Has("c") { t.Fatal() }
}
```

- [ ] **Step 2: Run** `go test ./internal/wa/` — Expected: FAIL
- [ ] **Step 3: Implementar** `incoming.go` (ResolvePhone + conversión `events.Message → Incoming`), `sentids.go`, `service.go`, `fake.go`.
- [ ] **Step 4: Run** `go test ./internal/wa/ && go vet ./...` — Expected: PASS
- [ ] **Step 5: Commit** `feat: cliente whatsmeow con resolución de LID y anti-bucle`

---

### Task 4: Motor de pasos (actions)

**Files:**
- Create: `internal/actions/vars.go`, `internal/actions/jsonpath.go`, `internal/actions/actions.go`
- Test: `internal/actions/actions_test.go`

**Interfaces:**
- Consumes: `store.Step` (Task 2)
- Produces:

```go
type Vars map[string]string // claves: nombre, texto, fecha (02/01/2006), hora (15:04), resultado
type Output struct { Kind string /* "text"|"file" */; Text, FilePath, Caption string } // FilePath absoluto
type TextConfig struct { Options []string `json:"options"` }
type FileConfig struct { Path string `json:"path"`; Caption string `json:"caption"` } // Path relativo a FilesDir
type HTTPConfig struct { Method, URL, Body, JSONPath string } // tags json: method,url,body,jsonPath
type Runner struct { HTTP *http.Client; FilesDir string; Rand func(n int) int }
func NewRunner(filesDir string) *Runner           // http.Client con Timeout 10s y CheckRedirect máx. 3
func Expand(tpl string, v Vars) string            // reemplaza {clave}; claves desconocidas quedan tal cual
func JSONPath(body []byte, path string) (string, error) // "a.b.0.c"; strings sin comillas, resto json.Marshal
func BaseVars(name, text string, now time.Time) Vars
func (r *Runner) Run(ctx context.Context, steps []store.Step, v Vars) ([]Output, error)
```

- `file`: rechazar `Path` absoluto o con `..` tras `filepath.Clean` (error `archivo fuera de la carpeta de archivos`); error si no existe. `Caption` pasa por `Expand`.
- `http`: URL pasa por `Expand` con valores escapados con `url.QueryEscape`; esquema distinto de http/https → error; leer con `io.LimitReader(1<<20 + 1)` y fallar si supera 1 MB; status ≥ 400 → error; sin `JSONPath` → cuerpo como texto recortado a 2000 caracteres (runas). Guarda en `v["resultado"]`, no produce Output.
- En error: devuelve las salidas producidas hasta ese paso **y** el error.

- [ ] **Step 1: Tests que fallan**

```go
func TestExpand(t *testing.T) {
    v := actions.Vars{"nombre": "Ana", "texto": "hola"}
    if got := actions.Expand("Hola {nombre}, dijiste {texto} {otro}", v); got != "Hola Ana, dijiste hola {otro}" { t.Fatal(got) }
}
func TestJSONPath(t *testing.T) {
    b := []byte(`{"main":{"temp":21.5},"list":[{"n":"x"}]}`)
    if s, _ := actions.JSONPath(b, "main.temp"); s != "21.5" { t.Fatal(s) }
    if s, _ := actions.JSONPath(b, "list.0.n"); s != "x" { t.Fatal(s) }
    if _, err := actions.JSONPath(b, "main.nada"); err == nil { t.Fatal() }
}
func TestRunTextRandomOption(t *testing.T) { /* Rand fijo → elige Options[1]; Output.Text con variables expandidas */ }
func TestRunHTTPThenText(t *testing.T) {
    // httptest server devuelve {"v":"42"}; pasos: http GET {srv}/x?q={texto} jsonPath "v", luego text "es {resultado}"
    // texto="a b" → el server recibe q=a+b; salida "es 42"
}
func TestRunHTTPErrors(t *testing.T) {
    // 500 → error; respuesta de 1 MB + 1 byte → error; URL "file:///c:/x" → error; text antes del http se devuelve en outputs
}
func TestRunHTTPTimeout(t *testing.T) { /* Runner.HTTP con Timeout 50ms y server que duerme 200ms → error */ }
func TestRunFileRejectsEscape(t *testing.T) { /* Path "..\\x.txt" y `C:\x.txt` → error; archivo válido → FilePath absoluto dentro de FilesDir */ }
```

- [ ] **Step 2: Run** `go test ./internal/actions/` — Expected: FAIL
- [ ] **Step 3: Implementar**
- [ ] **Step 4: Run** `go test ./internal/actions/` — Expected: PASS
- [ ] **Step 5: Commit** `feat: motor de pasos texto/archivo/url con variables`

---

### Task 5: Bot — coincidencias, permisos, comandos del sistema, simulación

**Files:**
- Create: `internal/bot/match.go`, `internal/bot/system.go`, `internal/bot/bot.go`
- Test: `internal/bot/bot_test.go`, `internal/bot/match_test.go`

**Interfaces:**
- Consumes: `store.*` (Task 2), `wa.Client`, `wa.Incoming`, `wa.Fake` (Task 3), `actions.Runner`, `actions.BaseVars`, `actions.Output` (Task 4)
- Produces:

```go
var SystemAliases = map[string][]string{"echo": {"!mensaje", "!decir"}, "sticker": {"!sticker", "!stk"}, "help": {"!ayuda", "!help"}}
type StickerMaker interface {
    FromImage(data []byte) ([]byte, error)
    FromVideo(ctx context.Context, data []byte) ([]byte, error)
}
func Normalize(s string) string // NFC (golang.org/x/text/unicode/norm) + TrimSpace + ToLower
func MatchTrigger(text string, c store.Command) (rest string, ok bool)
func ValidateTrigger(trigger string, existing []store.Command, selfID int64) error
func New(st *store.Store, client wa.Client, runner *actions.Runner, stk StickerMaker, log *slog.Logger) *Bot
func (b *Bot) Handle(ctx context.Context, m *wa.Incoming)                 // nunca entra en pánico hacia afuera (recover + log)
func (b *Bot) Power() bool; func (b *Bot) SetPower(on bool) error         // persiste settings "power" = "on"/"off"; por defecto on
func (b *Bot) LastError() string
func (b *Bot) Simulate(ctx context.Context, c store.Command, text, senderName string) ([]actions.Output, error) // ignora permisos/alcance/enabled
func (b *Bot) HelpText(phone string) string
```

Reglas (`MatchTrigger`): sobre textos normalizados; `exact` → igual, o igual + espacio + resto (`rest` = lo que sigue, sin normalizar, trim); `prefix` → empieza con el trigger (`rest` = sufijo trim); `contains` → contiene (`rest` = texto completo). `Handle`:
1. `!Power()` → nada. Texto vacío y sin media → nada.
2. Sistema primero (exacto o alias + espacio). Luego personalizados habilitados: primero todos los `exact` que coincidan, luego `prefix`, luego `contains`; empate → menor ID.
3. Alcance: `private` no corre en grupos, `groups` no corre en privados.
4. Permiso: dueño (por `PhonesMatch` con `Owner()`) siempre; `AllowAll`; o usuario que coincide por `PhonesMatch` en `AllowUserIDs`. `SenderPhone == ""` → solo `AllowAll`. Sin permiso → silencio.
5. `echo` responde `rest` (si vacío: `Escribí algo después del comando, ej: !mensaje Hola`). `help` responde `HelpText`: lista de sistema + personalizados habilitados que ese teléfono puede usar, una línea por comando `• <trigger> — <nombre>`. `sticker` → `handleSticker` (Task 7 lo completa; acá responde `Mandá o citá una imagen o video con !sticker` si `Media == ""`).
6. Personalizado: `runner.Run(steps, BaseVars(nombre, rest, now))`, `nombre` = nombre del usuario registrado o `SenderName`. Envía cada Output (texto → `SendText`, archivo → `SendFile`), citando. Si hubo error: envía `⚠️ No pude completar el comando.`, guarda `LastError` (`"<trigger>: <err>"`) y loguea.

`ValidateTrigger`: vacío → `el disparador no puede estar vacío`; normalizado coincide con alias del sistema → `ese disparador lo usa un comando del sistema`; coincide con otro comando (distinto `selfID`) → `ya existe un comando con ese disparador`.

- [ ] **Step 1: Tests que fallan** (todos con `store.Open` en `t.TempDir()` y `wa.Fake`)

```go
func TestMatchTrigger(t *testing.T) {
    c := store.Command{Trigger: "!hola", Match: "exact"}
    if r, ok := bot.MatchTrigger("!HOLA  mundo", c); !ok || r != "mundo" { t.Fatal(r, ok) }
    if _, ok := bot.MatchTrigger("!holaa", c); ok { t.Fatal() }
    if _, ok := bot.MatchTrigger("che hola ¿todo bien?", store.Command{Trigger: "hola", Match: "contains"}); !ok { t.Fatal() }
}
func TestPriorityExactBeatsContains(t *testing.T) { /* "!clima" exact y "clima" contains; mensaje "!clima" → corre el exact */ }
func TestPermissions(t *testing.T) {
    // comando AllowAll=false, AllowUserIDs=[ana]; mensaje de ana (teléfono 541112345678 vs guardado 5491112345678) → responde
    // mensaje de desconocido → Fake.Sent vacío; SenderPhone "" con AllowAll=true → responde; dueño sin estar en la lista → responde
}
func TestScope(t *testing.T) { /* Scope "private" + IsGroup → silencio; "groups" + privado → silencio */ }
func TestPowerOff(t *testing.T) { /* SetPower(false) → nada; reabrir store → sigue apagado */ }
func TestEchoDoesNotLoop(t *testing.T) {
    // dueño con FromMe=true manda "!mensaje !mensaje hola" → 1 envío "!mensaje hola";
    // (el anti-bucle real lo hace wa.SentIDs; acá se comprueba que Handle procesa FromMe una sola vez por mensaje)
}
func TestStepFailureSendsPartialAndWarning(t *testing.T) {
    // pasos: text "a", http a server 500 → envíos: "a", "⚠️ No pude completar el comando."; LastError contiene el trigger
}
func TestHelpListsOnlyAllowed(t *testing.T) { /* comando solo para ana no aparece en HelpText de otro teléfono */ }
func TestValidateTrigger(t *testing.T) { /* "", "!STK", trigger duplicado → errores con los textos exactos; mismo comando (selfID) → nil */ }
func TestHandleRecoversPanic(t *testing.T) { /* StickerMaker que entra en pánico → Handle no propaga */ }
```

- [ ] **Step 2: Run** `go test ./internal/bot/` — Expected: FAIL
- [ ] **Step 3: Implementar**
- [ ] **Step 4: Run** `go test ./internal/bot/` — Expected: PASS
- [ ] **Step 5: Commit** `feat: bot con permisos, prioridades y comandos del sistema`

---

### Task 6: Esqueleto de la app — ventana, primer uso, Inicio y Usuarios

**Files:**
- Create: `internal/paths/logfile.go` (+ test en `internal/paths/paths_test.go`), `main.go`, `app.go`, `wails.json`, `build/appicon.png`, `frontend/dist/index.html`, `frontend/dist/css/app.css`, `frontend/dist/js/{api,main,wizard,inicio,usuarios}.js`

**Interfaces:**
- Consumes: `paths.*` (Task 1), `store.*` (Task 2), `wa.NewService/Event/State` (Task 3), `actions.NewRunner` (Task 4), `bot.New/Power/SetPower/LastError` (Task 5)
- Produces (métodos de `*App`, llamados desde JS como `window.go.main.App.<Método>`):

```go
type StateDTO struct { WA string; QR string /* data:image/png;base64 o "" */; Phone string; Power bool; LastError string; NeedsSetup bool; FatalError string }
GetState() StateDTO
CompleteSetup(name, phone string) error  // crea el dueño; error de NormalizePhone tal cual
SetPower(on bool) error; Logout() error
ListUsers() ([]store.User, error); SaveUser(u store.User) (store.User, error); DeleteUser(id int64) error // no permite borrar al dueño
OpenDataDir() error                     // explorer.exe <datos>
// Evento Go→JS: "state" con StateDTO, emitido en cada wa.Event y en cada cambio de power
```

- `main.go`: `//go:embed all:frontend/dist`; `wails.Run(&options.App{Title: "Avisador", Width: 1000, Height: 680, MinWidth: 820, MinHeight: 560, AssetServer: &assetserver.Options{Assets: assets}, OnStartup: app.startup, OnShutdown: app.shutdown, Bind: []interface{}{app}})`.
- `startup`: `paths.EnsureWritable(DataDir)` — si falla, `FatalError` y no arranca el bot (la UI muestra solo ese error). Si no, `store.Open`, `wa.NewService` (onEvent → `bot.Handle` en goroutine para mensajes; estado → emitir `"state"`), `Start`. QR → PNG 256 px con `go-qrcode`, base64.
- Log: `paths.OpenLog(path string, maxBytes int64, keep int) (io.WriteCloser, error)` — al superar `maxBytes` renombra `avisador.log` → `.1` → `.2` (descarta más allá de `keep`) y sigue escribiendo; se usa con `slog.NewTextHandler` para `datosvisador.log`, 5 MB × 3. Test `TestOpenLogRotates`: maxBytes 100, keep 2, escribir 350 bytes en líneas de 50 → existen `avisador.log`, `.1`, `.2` y no `.3`.
- `wails.json`: `{"name":"avisador","outputfilename":"Avisador","frontend:install":"","frontend:build":"","wailsjsdir":""}`.
- UI: barra lateral fija (Inicio, Usuarios, Comandos, Programados, Ajustes; las tres últimas muestran "Próximamente" hasta sus tareas). `main.js` escucha `window.runtime.EventsOn("state", …)` y si `NeedsSetup` muestra el asistente a pantalla completa: Bienvenida → nombre + número (error en línea) → QR → "¡Listo!". Inicio: estado con color, QR grande si `WA=="qr"`, interruptor encender/apagar, número conectado, "Cerrar sesión de WhatsApp" (confirmación en un modal propio, no `confirm()`), último error. Usuarios: tabla + formulario agregar/editar, borrar con modal.
- Diseño: tokens de color en `:root` con modo oscuro por `prefers-color-scheme`; tipografía del sistema (`Segoe UI Variable`, `Segoe UI`); foco visible en todos los controles; etiquetas `<label for>` en todos los campos.

- [ ] **Step 1: Implementar** los archivos listados.
- [ ] **Step 2: Run** `go vet ./... && go test ./...` — Expected: PASS
- [ ] **Step 3: Run** `wails build -clean` — Expected: `build\bin\Avisador.exe` creado, sin errores.
- [ ] **Step 4: Verificación manual** (con `build\bin\Avisador.exe` copiado a una carpeta vacía): aparece el asistente → cargar nombre/número → se ve el QR → escanear con un número de prueba → Inicio dice Conectado → desde otro teléfono registrado como usuario, `!ayuda` responde la lista; apagar el bot → `!ayuda` no responde; cerrar y abrir la app → no pide QR de nuevo, sigue apagado. Existe `datos\avisador.db` junto al `.exe`.
- [ ] **Step 5: Commit** `feat: app Wails con primer uso, inicio y usuarios`

---

### Task 7: Stickers de imagen y video

**Files:**
- Create: `internal/sticker/image.go`, `internal/sticker/video.go`, `internal/sticker/ffmpeg.go`
- Modify: `internal/bot/system.go` (completar `handleSticker`), `app.go` (pasar `sticker.New`)
- Test: `internal/sticker/sticker_test.go`, `internal/bot/bot_test.go`

**Interfaces:**
- Consumes: `bot.StickerMaker` (Task 5), `wa.Client.DownloadMedia/SendSticker`, `wa.Incoming.Media` (Task 3)
- Produces:

```go
const CanvasSize = 512; const MaxVideoSize = 500 * 1024; const MaxDurationSec = 10.0
const FFmpegURL = "https://github.com/GyanD/codexffmpeg/releases/download/7.1/ffmpeg-7.1-essentials_build.zip"
const FFmpegSHA256 = "<calcular en Step 1>"
type Profile struct { FPS, Quality, Size int }
var Profiles = []Profile{{10,85,512},{10,80,512},{8,80,512},{8,75,512},{8,70,512},{8,75,448},{8,70,448},{6,70,512},{6,60,448},{5,60,384},{5,50,384},{4,50,320}}
type Maker struct { BinDir string; HTTP *http.Client; Download func(ctx context.Context) (string, error) /* nil → descarga real */ }
func New(binDir string) *Maker
func SpeedFactor(durationSec float64) float64 // durationSec > 10.5 → durationSec/10; si no 1
func (m *Maker) FromImage(data []byte) ([]byte, error)   // decodifica jpeg/png/webp/gif(primer cuadro); encaja en 512×512 (x/image/draw CatmullRom) centrado sobre transparente; webp q80
func (m *Maker) FromVideo(ctx context.Context, data []byte) ([]byte, error)
func ParseDuration(ffmpegStderr string) (float64, bool) // "Duration: HH:MM:SS.ss"
```

- `FromVideo`: `ensureFFmpeg` (si no existe `BinDir\ffmpeg.exe`: descargar zip a temporal, verificar SHA-256, extraer solo `*/bin/ffmpeg.exe`; un `sync.Mutex` evita descargas dobles). Duración con `ffmpeg -i` (stderr). Por cada perfil: extraer PNGs con el filtro `setpts=PTS/<speed>,fps=<fps>,scale=<size>:<size>:force_original_aspect_ratio=decrease:flags=lanczos,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=0x00000000` y `-t 10`, codificar animado con `gen2brain/webp` (delay `1000/fps` ms, loop infinito; revisar la API exacta de `EncodeAll` en pkg.go.dev), primer resultado ≤ 500 KB gana; si ninguno, error `el video no entra en 500 KB`. Carpeta temporal por pedido, siempre borrada. Timeout total 120 s vía `ctx`.
- `handleSticker` en bot: `Media == ""` → `Mandá o citá una imagen o video con !sticker`; `"other"` → `Solo puedo hacer stickers de imágenes o videos`; descarga mayor a 64 MB → `El archivo es muy grande (máx. 64 MB)`; `image` → `FromImage`; `video`/`gif` → primero responde `⏳ Haciendo el sticker…`, luego `FromVideo`. Error de ffmpeg al descargar → `⚠️ No pude preparar el conversor de video, probá más tarde.`; otro error → `⚠️ No pude hacer el sticker.` Máximo 2 conversiones de video a la vez (semáforo); la tercera espera.

- [ ] **Step 1: Fijar el hash de ffmpeg**

Run: `curl -L -o %TEMP%\ff.zip <FFmpegURL>` y `certutil -hashfile %TEMP%\ff.zip SHA256`; pegar el valor en `FFmpegSHA256`. Extraer y comprobar `ffmpeg -hide_banner -version` → Expected: muestra versión 7.1.

- [ ] **Step 2: Tests que fallan**

```go
func TestSpeedFactor(t *testing.T) {
    if sticker.SpeedFactor(10.4) != 1 || sticker.SpeedFactor(0) != 1 { t.Fatal() }
    if f := sticker.SpeedFactor(20); f != 2 { t.Fatal(f) }
}
func TestParseDuration(t *testing.T) {
    d, ok := sticker.ParseDuration("  Duration: 00:01:02.50, start: 0") ; if !ok || d != 62.5 { t.Fatal(d) }
    if _, ok := sticker.ParseDuration("nada"); ok { t.Fatal() }
}
func TestFromImage512(t *testing.T) {
    // PNG 300×100 generado en memoria → FromImage → webp.Decode: 512×512, píxel (0,0) transparente
}
func TestFromImageRejectsGarbage(t *testing.T) { /* []byte("hola") → error */ }
func TestFromVideo(t *testing.T) {
    // requiere ffmpeg: si no hay datos\bin\ffmpeg.exe en AVISADOR_FFMPEG, t.Skip.
    // video de prueba generado con ffmpeg -f lavfi -i testsrc=duration=15:size=640x360:rate=30 → resultado ≤ 500 KB y animado
}
func TestFFmpegHashMismatch(t *testing.T) { /* Download que devuelve un zip con otro contenido → error y no queda ffmpeg.exe */ }
// en bot_test.go:
func TestStickerReplies(t *testing.T) {
    // Media "" → texto de ayuda; "other" → "Solo puedo hacer stickers…"; image con Fake.Media PNG → 1 SendSticker animated=false
}
```

- [ ] **Step 3: Run** `go test ./internal/sticker/ ./internal/bot/` — Expected: FAIL
- [ ] **Step 4: Implementar**
- [ ] **Step 5: Run** `go test ./internal/sticker/ ./internal/bot/` — Expected: PASS (TestFromVideo puede quedar SKIP en CI; correrlo localmente con `AVISADOR_FFMPEG` apuntando al ffmpeg del Step 1 y debe dar PASS)
- [ ] **Step 6: Verificación manual**: `!sticker` con foto, con video de 5 s y de 25 s (acelerado), y citando una imagen → los tres stickers llegan; la primera vez aparece `datos\bin\ffmpeg.exe`.
- [ ] **Step 7: Commit** `feat: stickers de imagen y video con ffmpeg bajo demanda`

---

### Task 8: Constructor de comandos y comandos del sistema en la UI

**Files:**
- Create: `frontend/dist/js/steps.js`, `frontend/dist/js/comandos.js`, `frontend/dist/js/ajustes.js`
- Modify: `app.go`, `frontend/dist/js/main.js`, `frontend/dist/css/app.css`

**Interfaces:**
- Consumes: `store.Command/Step/SystemCommand` (Task 2), `actions.*Config` (Task 4), `bot.ValidateTrigger/Simulate` (Task 5)
- Produces (métodos de `*App`):

```go
ListCommands() ([]store.Command, error)
SaveCommand(c store.Command) (store.Command, error)   // ValidateTrigger primero; mensaje de error tal cual a la UI
DeleteCommand(id int64) error
TestCommand(c store.Command, text string) ([]actions.Output, error) // Simulate con el borrador, sin guardar
PickFile() (string, error)   // runtime.OpenFileDialog; copia a FilesDir con nombre saneado (sin rutas, sin caracteres <>:"/\|?*; si existe, sufijo -2, -3…); devuelve el nombre relativo
ListSystemCommands() ([]store.SystemCommand, error); SaveSystemCommand(c store.SystemCommand) error
```

- `steps.js` exporta `renderSteps(container, steps, onChange)`: lista de tarjetas por paso con icono (💬 / 📎 / 🌐), campos según tipo (texto: varias opciones, botón "+ opción"; archivo: botón "Elegir archivo…" + leyenda; URL: método, URL, cuerpo si POST, campo JSON opcional), botones subir/bajar/borrar, menú "+ Agregar paso". Debajo: chips con las variables disponibles que se insertan en el campo enfocado. Se reutiliza en Programados (Task 9).
- `comandos.js`: lista a la izquierda (nombre, disparador, estado), editor a la derecha (nombre, disparador, coincidencia, alcance, habilitado, "Todos" o casillas de usuarios, pasos), Guardar / Borrar (modal), y panel **Probar**: campo de mensaje → muestra las salidas como burbujas (archivo como `📎 nombre`) o el error en rojo.
- `ajustes.js`: sección "Comandos del sistema" (habilitar + permisos por cada uno de los 3) y "Carpeta de datos → Abrir". (Autostart e importar se agregan en Tasks 10 y 11.)

- [ ] **Step 1: Implementar**
- [ ] **Step 2: Run** `go vet ./... && go test ./... && wails build -clean` — Expected: PASS y build OK
- [ ] **Step 3: Verificación manual**: crear `!clima` con paso URL `https://wttr.in/{texto}?format=3` + texto `🌤️ {resultado}`; Probar con `!clima Cordoba` muestra la respuesta; guardar; desde WhatsApp responde igual. Crear `!foto` con un archivo → llega la imagen. Intentar guardar `!stk` → error "ese disparador lo usa un comando del sistema". Deshabilitar `!ayuda` en Ajustes → deja de responder.
- [ ] **Step 4: Commit** `feat: constructor de comandos con probador`

---

### Task 9: Mensajes programados

**Files:**
- Create: `internal/schedule/next.go`, `internal/schedule/runner.go`, `frontend/dist/js/programados.js`
- Modify: `app.go`, `frontend/dist/js/main.js`
- Test: `internal/schedule/schedule_test.go`

**Interfaces:**
- Consumes: `store.Schedule/ScheduleSpec/SetNextRun` (Task 2), `wa.Client.ListChats/SendText/SendFile` (Task 3), `actions.Runner/BaseVars` (Task 4), `bot.Power` (Task 5), `steps.js` (Task 8)
- Produces:

```go
func NextRun(spec store.ScheduleSpec, after time.Time) (time.Time, bool) // hora local; estrictamente > after; once en el pasado → false
func Validate(spec store.ScheduleSpec) error // At "HH:MM" válido, Date válida, Days 0–6 no vacío, EveryMinutes ≥ 1
type Runner struct{...}
func NewRunner(st *store.Store, client wa.Client, runner *actions.Runner, powered func() bool, log *slog.Logger) *Runner
func (r *Runner) Start(ctx context.Context) // tick cada 30 s
func (r *Runner) Tick(ctx context.Context, now time.Time) // exportado para tests
// App: ListSchedules, SaveSchedule(s) (store.Schedule, error) /* Validate + NextRun */, DeleteSchedule(id), ListChats() ([]wa.Chat, error)
```

- `Tick`: para cada programado habilitado con `NextRunAt <= now`: si `powered()` y WhatsApp conectado, ejecuta pasos con `BaseVars(TargetName, "", now)` y envía al `TargetJID` (sin citar); luego `SetNextRun(NextRun(spec, now))` (o nil si `once` terminó, y queda deshabilitado). **Ejecuciones perdidas** (PC apagada): al arrancar, cualquier `NextRunAt` atrasado más de 5 minutos no se envía; se recalcula desde ahora.
- `Tick` recupera pánicos por programado (recover + log) y sigue con el resto.
- `every`: siguiente = `after` + N minutos, redondeado al minuto.
- UI: lista con nombre, próximo envío y destino; editor: nombre, habilitado, tipo de horario (una vez: fecha + hora; diario: hora; días de semana: casillas L–D + hora; cada N minutos), destino con buscador sobre `ListChats`, pasos (`renderSteps`, mismas variables salvo `{texto}` vacío).

- [ ] **Step 1: Tests que fallan**

```go
func TestNextRun(t *testing.T) {
    loc := time.Local; base := time.Date(2026, 11, 7, 10, 0, 0, 0, loc) // sábado
    n, _ := schedule.NextRun(store.ScheduleSpec{Kind: "daily", At: "09:00"}, base)
    if !n.Equal(time.Date(2026, 11, 8, 9, 0, 0, 0, loc)) { t.Fatal(n) }
    n, _ = schedule.NextRun(store.ScheduleSpec{Kind: "daily", At: "11:00"}, base)
    if !n.Equal(time.Date(2026, 11, 7, 11, 0, 0, 0, loc)) { t.Fatal(n) }
    n, _ = schedule.NextRun(store.ScheduleSpec{Kind: "weekly", At: "08:30", Days: []int{1}}, base) // lunes
    if !n.Equal(time.Date(2026, 11, 9, 8, 30, 0, 0, loc)) { t.Fatal(n) }
    if _, ok := schedule.NextRun(store.ScheduleSpec{Kind: "once", Date: "2026-11-06", At: "09:00"}, base); ok { t.Fatal() }
    n, _ = schedule.NextRun(store.ScheduleSpec{Kind: "every", EveryMinutes: 15}, base)
    if !n.Equal(base.Add(15 * time.Minute)) { t.Fatal(n) }
}
func TestValidate(t *testing.T) { /* At "25:00", Days vacío en weekly, EveryMinutes 0 → error */ }
func TestTickSendsAndAdvances(t *testing.T) { /* daily vencido hace 1 min → 1 envío al TargetJID, NextRunAt = mañana */ }
func TestTickSkipsMissedRuns(t *testing.T) { /* vencido hace 3 h → 0 envíos, NextRunAt recalculado al futuro */ }
func TestTickPoweredOff(t *testing.T) { /* powered()=false → 0 envíos, NextRunAt avanza igual */ }
func TestOnceDisablesAfterRun(t *testing.T) { /* once vencido → 1 envío, Enabled=false, NextRunAt nil */ }
```

- [ ] **Step 2: Run** `go test ./internal/schedule/` — Expected: FAIL
- [ ] **Step 3: Implementar**
- [ ] **Step 4: Run** `go test ./... && wails build -clean` — Expected: PASS
- [ ] **Step 5: Verificación manual**: programado "cada 1 minuto" a un chat de prueba llega 2 veces; desactivarlo y no llega más.
- [ ] **Step 6: Commit** `feat: mensajes programados`

---

### Task 10: Inicio automático, bandeja y una sola instancia

**Files:**
- Create: `internal/autostart/autostart.go`, `tray.go`
- Modify: `main.go`, `app.go`, `frontend/dist/js/ajustes.js`
- Test: `internal/autostart/autostart_test.go`

**Interfaces:**
- Consumes: `bot.Power/SetPower` (Task 5)
- Produces:

```go
const ValueName = "Avisador"
type Autostart struct { KeyPath string /* default `Software\Microsoft\Windows\CurrentVersion\Run` bajo HKCU */; ExePath string }
func (a Autostart) Enabled() (bool, error)
func (a Autostart) Enable() error   // valor: `"<ExePath>" --minimized`
func (a Autostart) Disable() error  // ausente → nil
func (a Autostart) FixPath() (changed bool, err error) // si está habilitado y apunta a otra ruta, la reescribe
// App: GetAutostart() (bool, error), SetAutostart(on bool) error
```

- `main.go`: `SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "avisador-6f1c2e", OnSecondInstanceLaunch: func(...) { runtime.WindowUnminimise; runtime.Show }}`; `HideWindowOnClose: true`; si `os.Args` contiene `--minimized`, `StartHidden: true`. `startup` llama `FixPath()`.
- `tray.go`: `energye/systray` en su propia goroutine (`systray.Run(onReady, nil)`); ícono = `build/appicon.png` convertido a `.ico` embebido; menú: Abrir, Encender/Apagar bot (texto según estado), Salir (`runtime.Quit`). Clic en el ícono → abrir. Si systray y Wails chocan en la verificación manual, alternativa documentada en el commit: `HideWindowOnClose: false` y minimizar a la barra de tareas.
- Ajustes: interruptor "Iniciar con Windows".

- [ ] **Step 1: Tests que fallan** (usan `KeyPath: "Software\\AvisadorTest\\" + t.Name()` y lo borran en `t.Cleanup`)

```go
func TestEnableDisable(t *testing.T) {
    a := autostart.Autostart{KeyPath: testKey(t), ExePath: `E:\Avisador\Avisador.exe`}
    if on, _ := a.Enabled(); on { t.Fatal() }
    a.Enable(); if on, _ := a.Enabled(); !on { t.Fatal() }
    // valor exacto: "\"E:\\Avisador\\Avisador.exe\" --minimized"
    a.Disable(); if on, _ := a.Enabled(); on { t.Fatal() }
    if err := a.Disable(); err != nil { t.Fatal(err) } // idempotente
}
func TestFixPathAfterMove(t *testing.T) {
    old := autostart.Autostart{KeyPath: testKey(t), ExePath: `E:\Avisador.exe`}; old.Enable()
    moved := autostart.Autostart{KeyPath: old.KeyPath, ExePath: `F:\Avisador.exe`}
    if ch, _ := moved.FixPath(); !ch { t.Fatal() }
    if ch, _ := moved.FixPath(); ch { t.Fatal("segunda vez no cambia") }
}
func TestFixPathWhenDisabled(t *testing.T) { /* deshabilitado → changed false y sigue deshabilitado */ }
```

- [ ] **Step 2: Run** `go test ./internal/autostart/` — Expected: FAIL
- [ ] **Step 3: Implementar**
- [ ] **Step 4: Run** `go test ./... && wails build -clean` — Expected: PASS
- [ ] **Step 5: Verificación manual**: activar "Iniciar con Windows", cerrar sesión de Windows y entrar → aparece solo en la bandeja y responde; cerrar la ventana → sigue en la bandeja; abrir el `.exe` otra vez → se muestra la ventana existente (no hay dos íconos); mover la carpeta a otra ubicación, abrir → en `regedit` la entrada apunta a la nueva ruta.
- [ ] **Step 6: Commit** `feat: inicio automático, bandeja y una sola instancia`

---

### Task 11: Importar del bot anterior

**Files:**
- Create: `internal/importer/importer.go`, `internal/importer/testdata/config.json`
- Modify: `app.go`, `frontend/dist/js/ajustes.js`
- Test: `internal/importer/importer_test.go`

**Interfaces:**
- Consumes: `store.*` (Task 2), `bot.Normalize/ValidateTrigger` (Task 5)
- Produces:

```go
type Result struct { Users, Commands, Skipped int; Notes []string }
func Import(st *store.Store, configJSON []byte) (Result, error)
// App: ImportLegacy() (importer.Result, error) — OpenFileDialog filtrado a config.json
```

Formato de entrada (bot Node, `data/config.json` v2): `users[] {id, name, phone, waLid, pendingId}`, `commands {echo|sticker|help: {enabled, allow[]}}` (`allow` con ids de usuario o `"*"`), `customCommands[] {id, trigger, name, response, enabled, allow[]}`.
- Usuarios con `phone` válido → `SaveUser` (si ya existe ese teléfono por `PhonesMatch`, se reutiliza). Sin `phone` (solo LID/pending) → `Skipped++` y nota `"<name>: sin teléfono, agregalo a mano"`.
- Sistema: `enabled` y `allow` (`"*"` → `AllowAll`; ids → los usuarios importados).
- Personalizados → `Command{Match:"exact", Scope:"both", Steps:[text{Options:[response]}]}`; trigger que choca (`ValidateTrigger`) → `Skipped++` con nota.
- El dueño existente no se toca. Importar dos veces no duplica (teléfonos y triggers ya existentes se saltean con nota).

- [ ] **Step 1: Tests que fallan** — `testdata/config.json` con 3 usuarios (uno sin phone), `commands` como el de producción (`echo.allow:["u2"]`, `sticker.allow:["*"]`, `help.enabled:false`) y 1 custom `!hola`/`awoo`:

```go
func TestImport(t *testing.T) {
    r, err := importer.Import(st, data)
    // r.Users == 2, r.Commands == 1, r.Skipped == 1
    // GetSystemCommand("echo").AllowUserIDs == [id de u2]; "sticker".AllowAll; "help".Enabled == false
    // comando "!hola" con un paso text Options ["awoo"], Enabled false
}
func TestImportTwiceNoDuplicates(t *testing.T) { /* segunda vez: Users 0, Commands 0, ListUsers sigue con 2 (+ dueño) */ }
func TestImportBadJSON(t *testing.T) { /* "{" → error "no es un config.json válido" */ }
```

- [ ] **Step 2: Run** `go test ./internal/importer/` — Expected: FAIL
- [ ] **Step 3: Implementar** + botón "Importar del bot anterior…" en Ajustes que muestra el `Result` (números y notas).
- [ ] **Step 4: Run** `go test ./... && wails build -clean` — Expected: PASS
- [ ] **Step 5: Verificación manual**: importar `C:\Users\flitzfa\OneDrive\Desktop\bot-whatsapp\data\config.json` → aparecen los usuarios con teléfono y `!hola`.
- [ ] **Step 6: Commit** `feat: importar usuarios y comandos del bot Node`

---

### Task 12: Build final, README y prueba portable

**Files:**
- Create: `README.md`, `build/windows/info.json` (versión 1.0.0, nombre de producto "Avisador")

- [ ] **Step 1: Run** `go test ./... && go vet ./...` — Expected: PASS
- [ ] **Step 2: Run** `wails build -clean -trimpath -webview2 browser -ldflags "-s -w"` (si falta WebView2, Wails abre la página oficial de descarga de Microsoft) — Expected: `build\bin\Avisador.exe` ≤ 40 MB (anotar tamaño real en el README).
- [ ] **Step 3: README** en español: qué es, cómo usar (doble clic, asistente, QR), portable (copiar la carpeta con `datos\`), regalar (copiar solo `Avisador.exe`), variables de los comandos, dónde están los datos, cómo compilar (Go + Wails), riesgo de integración no oficial.
- [ ] **Step 4: Verificación manual de aceptación** (con número de prueba):
  - Copiar solo `Avisador.exe` a un pendrive → abrir en otra PC sin Go/Node → asistente, QR, `!ayuda` responde.
  - Copiar la carpeta con `datos\` a otra PC → abre ya conectado, con usuarios y comandos.
  - Sticker de imagen y de video, un comando con cada tipo de paso, un programado, autostart.
  - Abrir desde un pendrive con protección contra escritura (o carpeta de solo lectura) → muestra el error de `datos\` no escribible.
- [ ] **Step 5: Commit** `docs: README y build de release`

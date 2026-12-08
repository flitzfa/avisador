package wa

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

type State string

const (
	StateStarting     State = "starting"
	StateQR           State = "qr"
	StateConnected    State = "connected"
	StateDisconnected State = "disconnected"
	StateLoggedOut    State = "loggedout"
)

// StickerAudio es la pista de sonido opcional (OGG/Opus) de un sticker con audio.
type StickerAudio struct {
	Data    []byte
	Seconds uint32
}

type Client interface {
	SendText(ctx context.Context, chatJID, text string, quote *Incoming) error
	SendFile(ctx context.Context, chatJID, path, caption string, quote *Incoming) error
	SendSticker(ctx context.Context, chatJID string, webp []byte, animated bool, audio *StickerAudio, quote *Incoming) error
	DownloadMedia(ctx context.Context, m *Incoming) ([]byte, error)
	ListChats(ctx context.Context) ([]Chat, error)
}

type Event struct {
	State   State
	QR      string
	Phone   string
	Message *Incoming
}

type Service struct {
	container *sqlstore.Container
	onEvent   func(Event)
	sent      *SentIDs

	mu      sync.Mutex
	client  *whatsmeow.Client
	state   State
	phone   string
	stopped bool

	connectedAt time.Time // último events.Connected; filtra mensajes viejos
}

var _ Client = (*Service)(nil)

// NewService prepara el almacén y el cliente; no conecta (eso lo hace Start).
func NewService(db *sql.DB, onEvent func(Event)) (*Service, error) {
	// "sqlite3" es solo el dialecto SQL de whatsmeow; el driver real es modernc.
	c := sqlstore.NewWithDB(db, "sqlite3", waLog.Noop)
	if err := c.Upgrade(context.Background()); err != nil {
		return nil, fmt.Errorf("wa: migrar almacén: %w", err)
	}
	s := &Service{container: c, onEvent: onEvent, sent: NewSentIDs(500), state: StateStarting}
	if err := s.newClient(context.Background()); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Service) newClient(ctx context.Context) error {
	dev, err := s.container.GetFirstDevice(ctx)
	if err != nil {
		return fmt.Errorf("wa: dispositivo: %w", err)
	}
	cl := whatsmeow.NewClient(dev, waLog.Noop)
	cl.EnableAutoReconnect = true
	cl.InitialAutoReconnect = true // sin red al arrancar (p. ej. inicio de Windows) sigue reintentando
	cl.AddEventHandler(func(e any) { s.handle(cl, e) })
	s.mu.Lock()
	s.client = cl
	s.mu.Unlock()
	return nil
}

func (s *Service) cl() *whatsmeow.Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.client
}

func (s *Service) emit(st State, qr string) {
	s.mu.Lock()
	s.state = st
	s.phone = ""
	if st == StateConnected && s.client.Store.ID != nil {
		s.phone = s.client.Store.ID.User
	}
	phone := s.phone
	s.mu.Unlock()
	if s.onEvent != nil {
		s.onEvent(Event{State: st, QR: qr, Phone: phone})
	}
}

func (s *Service) State() (State, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, s.phone
}

// Start conecta; sin sesión guardada emite los QR hasta que se empareje.
func (s *Service) Start(ctx context.Context) error {
	s.mu.Lock()
	s.stopped = false
	s.mu.Unlock()
	return s.start(ctx)
}

func (s *Service) start(ctx context.Context) error {
	cl := s.cl()
	s.emit(StateStarting, "")
	if cl.Store.ID != nil {
		return cl.Connect()
	}
	qrc, err := cl.GetQRChannel(ctx) // antes de Connect
	if err != nil {
		return err
	}
	if err := cl.Connect(); err != nil {
		return err
	}
	go func() {
		if runQR(qrc, func(code string) { s.emit(StateQR, code) }) {
			s.retryQR(ctx)
		}
	}()
	return nil
}

// runQR consume el canal de QR; devuelve true si hay que reiniciar (timeout, error o canal cerrado sin emparejar).
func runQR(qrc <-chan whatsmeow.QRChannelItem, onCode func(string)) (restart bool) {
	for item := range qrc {
		switch item.Event {
		case "code":
			onCode(item.Code)
		case "success":
			return false // Connected llega aparte
		default:
			return true
		}
	}
	return true
}

// retryQR obtiene un cliente y QR nuevos, con espera creciente (5 s .. 60 s) si falla; termina con Stop o ctx cancelado.
func (s *Service) retryQR(ctx context.Context) {
	delay := time.Duration(0)
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		s.mu.Lock()
		stopped := s.stopped
		s.mu.Unlock()
		if stopped {
			return
		}
		err := s.newClient(ctx)
		if err == nil {
			err = s.start(ctx)
		}
		if err == nil {
			return
		}
		delay = min(max(delay*2, 5*time.Second), 60*time.Second)
	}
}

func (s *Service) Stop() {
	s.mu.Lock()
	s.stopped = true
	s.mu.Unlock()
	s.cl().Disconnect()
}

// Logout cierra la sesión y vuelve a Start (nuevo QR).
func (s *Service) Logout(ctx context.Context) error {
	cl := s.cl()
	if err := cl.Logout(ctx); err != nil {
		cl.Disconnect()
		if derr := cl.Store.Delete(ctx); derr != nil {
			return errors.Join(err, derr)
		}
	}
	return s.restart(ctx)
}

func (s *Service) restart(ctx context.Context) error {
	s.emit(StateLoggedOut, "")
	if err := s.newClient(ctx); err != nil {
		return err
	}
	return s.Start(ctx)
}

func (s *Service) handle(cl *whatsmeow.Client, e any) {
	if cl != s.cl() {
		return // evento de un cliente ya reemplazado
	}
	switch ev := e.(type) {
	case *events.Connected:
		s.mu.Lock()
		s.connectedAt = time.Now()
		s.mu.Unlock()
		s.emit(StateConnected, "")
	case *events.Disconnected:
		s.emit(StateDisconnected, "")
	case *events.LoggedOut:
		go func() {
			ctx := context.Background()
			cl.Disconnect()
			_ = cl.Store.Delete(ctx)
			_ = s.restart(ctx)
		}()
	case *events.Message:
		s.mu.Lock()
		since := s.connectedAt
		s.mu.Unlock()
		if ev.Info.Chat.Server == types.BroadcastServer || s.sent.Has(ev.Info.ID) || isStale(ev.Info.Timestamp, since) {
			return
		}
		in := newIncoming(ev, func(j types.JID) (types.JID, error) {
			return cl.Store.LIDs.GetPNForLID(context.Background(), j)
		})
		if in.Text == "" && in.Media == MediaNone {
			return // reacciones, protocolo, etc.
		}
		if s.onEvent != nil {
			s.onEvent(Event{State: StateConnected, Phone: s.phoneNow(), Message: in})
		}
	}
}

// isStale: el mensaje es de antes de conectar (con 10 s de margen por relojes desfasados),
// o todavía no hubo Connected. Así no se responden mensajes acumulados mientras estaba apagado.
func isStale(ts, connectedAt time.Time) bool {
	return connectedAt.IsZero() || ts.Before(connectedAt.Add(-10*time.Second))
}

func (s *Service) phoneNow() string {
	_, p := s.State()
	return p
}

func (s *Service) send(ctx context.Context, chat string, msg *waE2E.Message) error {
	jid, err := types.ParseJID(chat)
	if err != nil {
		return err
	}
	cl := s.cl()
	id := cl.GenerateMessageID()
	s.sent.Add(id) // antes de enviar: el eco puede llegar antes de que vuelva SendMessage
	_, err = cl.SendMessage(ctx, jid, msg, whatsmeow.SendRequestExtra{ID: id})
	return err
}

func (s *Service) SendText(ctx context.Context, chat, text string, quote *Incoming) error {
	m := &waE2E.Message{Conversation: proto.String(text)}
	if ci := quoteInfo(quote); ci != nil {
		m = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String(text), ContextInfo: ci}}
	}
	return s.send(ctx, chat, m)
}

var mimes = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp",
	".mp3": "audio/mpeg", ".ogg": "audio/ogg; codecs=opus", ".opus": "audio/ogg; codecs=opus", ".m4a": "audio/mp4",
	".mp4": "video/mp4", ".mov": "video/quicktime",
}

func (s *Service) SendFile(ctx context.Context, chat, path, caption string, quote *Incoming) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	ext := strings.ToLower(filepath.Ext(path))
	mt := mimes[ext]
	kind := whatsmeow.MediaDocument
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp":
		kind = whatsmeow.MediaImage
	case ".mp3", ".ogg", ".m4a", ".opus":
		kind = whatsmeow.MediaAudio
	case ".mp4", ".mov":
		kind = whatsmeow.MediaVideo
	default:
		mt = "application/octet-stream"
	}
	up, err := s.cl().Upload(ctx, data, kind)
	if err != nil {
		return err
	}
	ci := quoteInfo(quote)
	var m *waE2E.Message
	switch kind {
	case whatsmeow.MediaImage:
		m = &waE2E.Message{ImageMessage: &waE2E.ImageMessage{Mimetype: &mt, Caption: &caption, URL: &up.URL, DirectPath: &up.DirectPath,
			MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: &up.FileLength, ContextInfo: ci}}
	case whatsmeow.MediaAudio:
		m = &waE2E.Message{AudioMessage: &waE2E.AudioMessage{Mimetype: &mt, URL: &up.URL, DirectPath: &up.DirectPath,
			MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: &up.FileLength, ContextInfo: ci}}
	case whatsmeow.MediaVideo:
		m = &waE2E.Message{VideoMessage: &waE2E.VideoMessage{Mimetype: &mt, Caption: &caption, URL: &up.URL, DirectPath: &up.DirectPath,
			MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: &up.FileLength, ContextInfo: ci}}
	default:
		name := filepath.Base(path)
		m = &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{Mimetype: &mt, Caption: &caption, FileName: &name, URL: &up.URL, DirectPath: &up.DirectPath,
			MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: &up.FileLength, ContextInfo: ci}}
	}
	return s.send(ctx, chat, m)
}

func (s *Service) SendSticker(ctx context.Context, chat string, webp []byte, animated bool, audio *StickerAudio, quote *Incoming) error {
	cl := s.cl()
	up, err := cl.Upload(ctx, webp, whatsmeow.MediaImage)
	if err != nil {
		return err
	}
	now := time.Now()
	nowSec := now.Unix()
	sm := &waE2E.StickerMessage{
		Mimetype:          proto.String("image/webp"),
		Height:            proto.Uint32(512),
		Width:             proto.Uint32(512),
		IsAnimated:        &animated,
		URL:               &up.URL,
		DirectPath:        &up.DirectPath,
		MediaKey:          up.MediaKey,
		MediaKeyTimestamp: proto.Int64(nowSec),
		FileEncSHA256:     up.FileEncSHA256,
		FileSHA256:        up.FileSHA256,
		FileLength:        &up.FileLength,
		StickerSentTS:     proto.Int64(now.UnixMilli()),
		ContextInfo:       quoteInfo(quote),
	}
	if audio != nil && len(audio.Data) > 0 {
		aup, err := cl.Upload(ctx, audio.Data, whatsmeow.MediaAudio)
		if err != nil {
			return err
		}
		secs := max(audio.Seconds, 1)
		sm.Audio = &waE2E.StickerMessage_AudioMessage{
			AudioMessage: &waE2E.AudioMessage{
				Mimetype:          proto.String("audio/ogg; codecs=opus"),
				URL:               &aup.URL,
				DirectPath:        &aup.DirectPath,
				MediaKey:          aup.MediaKey,
				MediaKeyTimestamp: proto.Int64(nowSec),
				FileEncSHA256:     aup.FileEncSHA256,
				FileSHA256:        aup.FileSHA256,
				FileLength:        &aup.FileLength,
				Seconds:           proto.Uint32(secs),
				PTT:               proto.Bool(false),
			},
		}
	}
	return s.send(ctx, chat, &waE2E.Message{StickerMessage: sm})
}

func (s *Service) DownloadMedia(ctx context.Context, m *Incoming) ([]byte, error) {
	if m == nil || m.dl == nil {
		return nil, errors.New("wa: el mensaje no tiene media")
	}
	return s.cl().Download(ctx, m.dl)
}

func (s *Service) ListChats(ctx context.Context) ([]Chat, error) {
	cl := s.cl()
	groups, err := cl.GetJoinedGroups(ctx)
	if err != nil {
		return nil, err
	}
	var out []Chat
	for _, g := range groups {
		out = append(out, Chat{JID: g.JID.String(), Name: g.Name, IsGroup: true})
	}
	contacts, err := cl.Store.Contacts.GetAllContacts(ctx)
	if err != nil {
		return nil, err
	}
	for jid, c := range contacts {
		name := firstNonEmpty(c.FullName, c.PushName, c.BusinessName, c.FirstName)
		label, ok := contactLabel(name, jid.User, jid.Server == types.DefaultUserServer)
		if !ok {
			continue // LID sin nombre: no hay forma de reconocerlo en la lista
		}
		out = append(out, Chat{JID: jid.String(), Name: label})
	}
	sortChats(out)
	return out, nil
}

// contactLabel arma el nombre visible de un contacto. Si el nombre no tiene letras ni números
// (mucha gente se pone "." o un emoji), se le suma el teléfono para poder distinguirlo.
// Los contactos que no son de teléfono (LID) y no tienen nombre útil se descartan (ok=false).
func contactLabel(name, user string, isPhone bool) (label string, ok bool) {
	if hasAlnum(name) {
		return name, true
	}
	if !isPhone || user == "" {
		return "", false
	}
	if name == "" {
		return "+" + user, true
	}
	return name + " (+" + user + ")", true
}

// sortChats: grupos primero, después los nombres que empiezan con letra o número, y al final
// los que empiezan con un signo (".", emoji, "+teléfono"); dentro de cada parte, alfabético.
func sortChats(cs []Chat) {
	sort.SliceStable(cs, func(i, j int) bool {
		a, b := cs[i], cs[j]
		if a.IsGroup != b.IsGroup {
			return a.IsGroup
		}
		if ha, hb := startsAlnum(a.Name), startsAlnum(b.Name); ha != hb {
			return ha
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
}

func startsAlnum(s string) bool {
	for _, r := range s {
		return unicode.IsLetter(r) || unicode.IsDigit(r)
	}
	return false
}

func hasAlnum(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

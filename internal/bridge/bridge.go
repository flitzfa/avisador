// Package bridge es un servidor HTTP chiquito, solo en 127.0.0.1, que recibe pedidos del
// userscript de X/Twitter ("hacé sticker esta imagen/video") y los manda como sticker al
// chat elegido en Ajustes. Solo depende de la librería estándar: lo de WhatsApp y la
// conversión entran como funciones en Config.
package bridge

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	// Addr es donde escucha el puente; el userscript apunta acá.
	Addr = "127.0.0.1:47321"
	// TokenHeader lleva el token. Al ser un header propio, una página cualquiera no puede
	// mandarlo con fetch sin preflight CORS (que el puente nunca aprueba).
	TokenHeader = "X-Avisador-Token"

	MaxMediaBytes   = 64 << 20
	maxBodyBytes    = 8 << 10
	downloadTimeout = 90 * time.Second
	stickerTimeout  = 4 * time.Minute // descarga + conversión de video + envío
)

// AllowedHosts son los únicos hosts de donde el puente baja archivos (también tras redirecciones).
var AllowedHosts = map[string]bool{"pbs.twimg.com": true, "video.twimg.com": true}

var (
	ErrNoTarget     = errors.New("no hay chat destino elegido en Ajustes")
	ErrDisconnected = errors.New("WhatsApp no está conectado")
)

// Media es el resultado de convertir una imagen o video en sticker.
type Media struct {
	WebP         []byte
	Audio        []byte
	AudioSeconds uint32
}

// Config conecta el puente con el resto de la app. Todas las funciones son obligatorias salvo HTTP y Log.
type Config struct {
	Token     func() string                                                   // "" → el puente rechaza todo
	Target    func() (jid, name string)                                       // jid "" → sin destino
	Connected func() bool                                                     // WhatsApp conectado
	Image     func(data []byte) ([]byte, error)                               // imagen → webp
	Video     func(ctx context.Context, data []byte, withAudio bool) (Media, error) // video/gif → webp animado (+ audio opcional)
	Send      func(ctx context.Context, jid string, m Media, animated bool) error
	HTTP      *http.Client // nil → cliente propio que solo sigue redirecciones a AllowedHosts
	Log       *slog.Logger
}

type Server struct {
	cfg Config

	mu  sync.Mutex
	srv *http.Server
}

func New(cfg Config) *Server {
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{
			Timeout: downloadTimeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return errors.New("demasiadas redirecciones")
				}
				if !allowedURL(req.URL) {
					return fmt.Errorf("redirección a un host no permitido: %s", req.URL.Host)
				}
				return nil
			},
		}
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	return &Server{cfg: cfg}
}

// NewToken genera un token aleatorio de 32 caracteres hex.
func NewToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Running dice si el puente está escuchando.
func (s *Server) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.srv != nil
}

// Start empieza a escuchar en addr. Si ya estaba andando no hace nada.
func (s *Server) Start(addr string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.srv != nil {
		return nil
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("no se pudo abrir el puerto %s (¿otro programa lo está usando?): %w", addr, err)
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	s.srv = srv
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.cfg.Log.Error("puente: serve", "err", err)
		}
	}()
	s.cfg.Log.Info("puente: escuchando", "addr", addr)
	return nil
}

// Stop cierra el puente esperando (hasta 5 s) a los pedidos en curso.
func (s *Server) Stop() {
	s.mu.Lock()
	srv := s.srv
	s.srv = nil
	s.mu.Unlock()
	if srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		srv.Close()
	}
	s.cfg.Log.Info("puente: cerrado")
}

// Handler expone /ping y /sticker.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", s.auth(s.ping))
	mux.HandleFunc("/sticker", s.auth(s.sticker))
	return mux
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		want := s.cfg.Token()
		got := r.Header.Get(TokenHeader)
		if want == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			writeErr(w, http.StatusUnauthorized, "token incorrecto: copialo de nuevo desde Avisador › Ajustes")
			return
		}
		next(w, r)
	}
}

type pingResp struct {
	OK        bool   `json:"ok"`
	Connected bool   `json:"connected"`
	Target    string `json:"target"`
}

func (s *Server) ping(w http.ResponseWriter, r *http.Request) {
	_, name := s.cfg.Target()
	writeJSON(w, http.StatusOK, pingResp{OK: true, Connected: s.cfg.Connected(), Target: name})
}

// StickerReq es lo que manda el userscript.
type StickerReq struct {
	URL   string `json:"url"`
	Kind  string `json:"kind"`  // "image", "video" o "gif"
	Sound bool   `json:"sound"` // solo aplica a "video": incluir pista de audio
}

func (s *Server) sticker(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "usá POST")
		return
	}
	var req StickerReq
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "pedido inválido")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), stickerTimeout)
	defer cancel()
	hasSound, err := s.Do(ctx, req)
	if err != nil {
		s.cfg.Log.Warn("puente: sticker", "url", req.URL, "err", err)
		writeErr(w, statusFor(err), err.Error())
		return
	}
	s.cfg.Log.Info("puente: sticker enviado", "kind", req.Kind, "sound", hasSound)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true, "sound": hasSound})
}

type badReq struct{ msg string }

func (e badReq) Error() string { return e.msg }

func statusFor(err error) int {
	var br badReq
	switch {
	case errors.As(err, &br):
		return http.StatusBadRequest
	case errors.Is(err, ErrNoTarget), errors.Is(err, ErrDisconnected):
		return http.StatusServiceUnavailable
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout
	default:
		return http.StatusBadGateway
	}
}

// Do valida, descarga, convierte y manda el sticker. Devuelve si el sticker salió con sonido.
func (s *Server) Do(ctx context.Context, req StickerReq) (bool, error) {
	u, err := url.Parse(req.URL)
	if err != nil || !allowedURL(u) {
		return false, badReq{"solo se aceptan archivos de pbs.twimg.com o video.twimg.com"}
	}
	animated := false
	switch req.Kind {
	case "image":
	case "video", "gif":
		animated = true
	default:
		return false, badReq{"tipo desconocido: " + req.Kind}
	}
	jid, _ := s.cfg.Target()
	if jid == "" {
		return false, ErrNoTarget
	}
	if !s.cfg.Connected() {
		return false, ErrDisconnected
	}
	data, err := s.download(ctx, u.String())
	if err != nil {
		return false, fmt.Errorf("no pude bajar el archivo: %w", err)
	}
	var media Media
	if animated {
		media, err = s.cfg.Video(ctx, data, req.Kind == "video" && req.Sound)
	} else {
		media.WebP, err = s.cfg.Image(data)
	}
	if err != nil {
		return false, fmt.Errorf("no pude hacer el sticker: %w", err)
	}
	if err := s.cfg.Send(ctx, jid, media, animated); err != nil {
		return false, fmt.Errorf("no pude mandar el sticker: %w", err)
	}
	return len(media.Audio) > 0, nil
}

func (s *Server) download(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Avisador/1.0")
	resp, err := s.cfg.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("respuesta %d", resp.StatusCode)
	}
	if resp.ContentLength > MaxMediaBytes {
		return nil, errors.New("el archivo es muy grande (máx. 64 MB)")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxMediaBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxMediaBytes {
		return nil, errors.New("el archivo es muy grande (máx. 64 MB)")
	}
	return data, nil
}

func allowedURL(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && u.User == nil && u.Port() == "" && AllowedHosts[strings.ToLower(u.Hostname())]
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

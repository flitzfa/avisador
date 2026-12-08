package wa

import (
	"context"
	"errors"
	"sync"
)

type FakeSent struct {
	Kind, ChatJID, Text, Path string
	Sticker                   []byte
	Audio                     []byte
	AudioSeconds              uint32
	QuoteID                   string
}

// Fake implementa Client registrando cada envío; seguro para uso concurrente.
type Fake struct {
	mu    sync.Mutex
	Sent  []FakeSent
	Media []byte
	Chats []Chat

	Downloads int // llamadas a DownloadMedia
}

func (f *Fake) record(s FakeSent, q *Incoming) {
	if q != nil {
		s.QuoteID = q.ID
	}
	f.mu.Lock()
	f.Sent = append(f.Sent, s)
	f.mu.Unlock()
}

// SentSnapshot devuelve una copia de los envíos registrados.
func (f *Fake) SentSnapshot() []FakeSent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]FakeSent(nil), f.Sent...)
}

func (f *Fake) SendText(_ context.Context, chat, text string, q *Incoming) error {
	f.record(FakeSent{Kind: "text", ChatJID: chat, Text: text}, q)
	return nil
}

func (f *Fake) SendFile(_ context.Context, chat, path, caption string, q *Incoming) error {
	f.record(FakeSent{Kind: "file", ChatJID: chat, Path: path, Text: caption}, q)
	return nil
}

func (f *Fake) SendSticker(_ context.Context, chat string, webp []byte, animated bool, audio *StickerAudio, q *Incoming) error {
	kind := "sticker"
	if animated {
		kind = "sticker-animated"
	}
	s := FakeSent{Kind: kind, ChatJID: chat, Sticker: webp}
	if audio != nil {
		s.Audio = audio.Data
		s.AudioSeconds = audio.Seconds
	}
	f.record(s, q)
	return nil
}

func (f *Fake) DownloadMedia(_ context.Context, _ *Incoming) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Downloads++
	if f.Media == nil {
		return nil, errors.New("fake: sin media")
	}
	return f.Media, nil
}

func (f *Fake) ListChats(_ context.Context) ([]Chat, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Chat(nil), f.Chats...), nil
}

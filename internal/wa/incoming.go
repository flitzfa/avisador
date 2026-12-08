package wa

import (
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

type MediaKind string

const (
	MediaNone  MediaKind = ""
	MediaImage MediaKind = "image"
	MediaVideo MediaKind = "video"
	MediaGif   MediaKind = "gif"
	MediaOther MediaKind = "other"
)

type Incoming struct {
	ID, ChatJID string
	SenderPhone string // dígitos; "" si no se pudo resolver
	SenderName  string // PushName
	IsGroup     bool
	FromMe      bool
	Text        string    // conversation / extendedText / caption
	Media       MediaKind // del mensaje, o del citado si el mensaje no trae media
	Size        int64     // bytes del media según WhatsApp (FileLength); 0 si no se sabe

	raw *events.Message
	dl  whatsmeow.DownloadableMessage // media a descargar (propia o citada)
}

type Chat struct {
	JID, Name string
	IsGroup   bool
}

// ResolvePhone devuelve los dígitos del teléfono del remitente, o "" si no se puede resolver (LID sin mapeo).
func ResolvePhone(sender, senderAlt types.JID, lookup func(types.JID) (types.JID, error)) string {
	sender = sender.ToNonAD()
	switch sender.Server {
	case types.DefaultUserServer:
		return sender.User
	case types.HiddenUserServer:
		if senderAlt.Server == types.DefaultUserServer {
			return senderAlt.ToNonAD().User
		}
		if lookup != nil {
			if pn, err := lookup(sender); err == nil && pn.Server == types.DefaultUserServer {
				return pn.ToNonAD().User
			}
		}
	}
	return ""
}

// mediaOf clasifica el media de m (nil si no trae).
func mediaOf(m *waE2E.Message) (MediaKind, whatsmeow.DownloadableMessage) {
	switch {
	case m == nil:
	case m.ImageMessage != nil:
		return MediaImage, m.ImageMessage
	case m.VideoMessage != nil:
		if m.VideoMessage.GetGifPlayback() {
			return MediaGif, m.VideoMessage
		}
		return MediaVideo, m.VideoMessage
	case m.AudioMessage != nil:
		return MediaOther, m.AudioMessage
	case m.DocumentMessage != nil:
		return MediaOther, m.DocumentMessage
	case m.StickerMessage != nil:
		return MediaOther, m.StickerMessage
	case m.AudioStickerMessage != nil && m.AudioStickerMessage.GetMessage().GetStickerMessage() != nil:
		return MediaOther, m.AudioStickerMessage.GetMessage().GetStickerMessage()
	}
	return MediaNone, nil
}

func textOf(m *waE2E.Message) string {
	switch {
	case m == nil:
	case m.Conversation != nil:
		return *m.Conversation
	case m.ExtendedTextMessage != nil:
		return m.ExtendedTextMessage.GetText()
	case m.ImageMessage != nil:
		return m.ImageMessage.GetCaption()
	case m.VideoMessage != nil:
		return m.VideoMessage.GetCaption()
	case m.DocumentMessage != nil:
		return m.DocumentMessage.GetCaption()
	}
	return ""
}

func contextOf(m *waE2E.Message) *waE2E.ContextInfo {
	switch {
	case m == nil:
	case m.ExtendedTextMessage != nil:
		return m.ExtendedTextMessage.ContextInfo
	case m.ImageMessage != nil:
		return m.ImageMessage.ContextInfo
	case m.VideoMessage != nil:
		return m.VideoMessage.ContextInfo
	case m.AudioMessage != nil:
		return m.AudioMessage.ContextInfo
	case m.DocumentMessage != nil:
		return m.DocumentMessage.ContextInfo
	case m.StickerMessage != nil:
		return m.StickerMessage.ContextInfo
	}
	return nil
}

func newIncoming(ev *events.Message, lookup func(types.JID) (types.JID, error)) *Incoming {
	in := &Incoming{
		ID:          ev.Info.ID,
		ChatJID:     ev.Info.Chat.String(),
		SenderPhone: ResolvePhone(ev.Info.Sender, ev.Info.SenderAlt, lookup),
		SenderName:  ev.Info.PushName,
		IsGroup:     ev.Info.IsGroup,
		FromMe:      ev.Info.IsFromMe,
		Text:        textOf(ev.Message),
		raw:         ev,
	}
	in.Media, in.dl = mediaOf(ev.Message)
	if in.Media == MediaNone {
		if ci := contextOf(ev.Message); ci != nil {
			in.Media, in.dl = mediaOf(ci.QuotedMessage)
		}
	}
	if fl, ok := in.dl.(interface{ GetFileLength() uint64 }); ok {
		in.Size = int64(fl.GetFileLength())
	}
	return in
}

// quoteInfo arma el ContextInfo para responder citando q (nil si no hay).
func quoteInfo(q *Incoming) *waE2E.ContextInfo {
	if q == nil || q.raw == nil {
		return nil
	}
	id, part := q.raw.Info.ID, q.raw.Info.Sender.ToNonAD().String()
	return &waE2E.ContextInfo{StanzaID: &id, Participant: &part, QuotedMessage: q.raw.Message}
}

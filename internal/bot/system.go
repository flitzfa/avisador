package bot

import (
	"context"
	"fmt"
	"strings"

	"avisador/internal/store"
	"avisador/internal/wa"
)

var systemOrder = []string{"echo", "sticker", "help"}

var systemNames = map[string]string{"echo": "Repetir mensaje", "sticker": "Hacer sticker", "help": "Ver esta ayuda"}

func (b *Bot) handleSystem(ctx context.Context, id, rest string, m *wa.Incoming) {
	switch id {
	case "echo":
		if rest == "" {
			rest = "Escribí algo después del comando, ej: !mensaje Hola"
		}
		b.reply(ctx, m, rest)
	case "help":
		b.reply(ctx, m, b.HelpText(m.SenderPhone))
	case "sticker":
		b.handleSticker(ctx, m)
	}
}

func (b *Bot) handleSticker(ctx context.Context, m *wa.Incoming) {
	if m.Media == "" {
		b.reply(ctx, m, "Mandá o citá una imagen o video con !sticker")
		return
	}
	fail := func() { b.reply(ctx, m, "⚠️ No pude hacer el sticker.") }
	if b.stk == nil || (m.Media != wa.MediaImage && m.Media != wa.MediaVideo && m.Media != wa.MediaGif) {
		fail()
		return
	}
	data, err := b.client.DownloadMedia(ctx, m)
	if err != nil {
		b.log.Warn("sticker: descarga", "err", err)
		fail()
		return
	}
	var webp []byte
	animated := m.Media != wa.MediaImage
	if animated {
		webp, err = b.stk.FromVideo(ctx, data)
	} else {
		webp, err = b.stk.FromImage(data)
	}
	if err != nil {
		b.log.Warn("sticker: conversión", "err", err)
		fail()
		return
	}
	if err := b.client.SendSticker(ctx, m.ChatJID, webp, animated, m); err != nil {
		b.log.Warn("sticker: envío", "err", err)
	}
}

// HelpText lista los comandos que el teléfono puede usar.
func (b *Bot) HelpText(phone string) string {
	users, _ := b.st.ListUsers()
	var lines []string
	for _, id := range systemOrder {
		sc, err := b.st.GetSystemCommand(id)
		if err == nil && sc.Enabled && allowed(users, phone, sc.AllowAll, sc.AllowUserIDs) {
			lines = append(lines, fmt.Sprintf("• %s — %s", SystemAliases[id][0], systemNames[id]))
		}
	}
	cmds, _ := b.st.ListCommands()
	for _, c := range cmds {
		if c.Enabled && allowed(users, phone, c.AllowAll, c.AllowUserIDs) {
			lines = append(lines, fmt.Sprintf("• %s — %s", c.Trigger, c.Name))
		}
	}
	if len(lines) == 0 {
		return "No tenés comandos disponibles."
	}
	return "📋 Comandos disponibles:\n" + strings.Join(lines, "\n")
}

// allowed: dueño siempre; AllowAll; o usuario en ids. Teléfono vacío → solo AllowAll.
func allowed(users []store.User, phone string, all bool, ids []int64) bool {
	if all {
		return true
	}
	if phone == "" {
		return false
	}
	for _, u := range users {
		if store.PhonesMatch(u.Phone, phone) {
			if u.IsOwner {
				return true
			}
			for _, id := range ids {
				if id == u.ID {
					return true
				}
			}
		}
	}
	return false
}

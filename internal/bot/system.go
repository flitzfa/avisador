package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"avisador/internal/sticker"
	"avisador/internal/store"
	"avisador/internal/wa"
)

const maxMediaBytes = 64 << 20

var SystemOrder = []string{"echo", "sticker", "help"}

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
	if m.Media != wa.MediaImage && m.Media != wa.MediaVideo && m.Media != wa.MediaGif {
		b.reply(ctx, m, "Solo puedo hacer stickers de imágenes o videos")
		return
	}
	fail := func() { b.reply(ctx, m, "⚠️ No pude hacer el sticker.") }
	if b.stk == nil {
		fail()
		return
	}
	if m.Size > maxMediaBytes { // antes de descargar; el chequeo de abajo cubre Size desconocido (0)
		b.reply(ctx, m, "El archivo es muy grande (máx. 64 MB)")
		return
	}
	data, err := b.client.DownloadMedia(ctx, m)
	if err != nil {
		b.log.Warn("sticker: descarga", "err", err)
		fail()
		return
	}
	if len(data) > maxMediaBytes {
		b.reply(ctx, m, "El archivo es muy grande (máx. 64 MB)")
		return
	}
	var webp []byte
	animated := m.Media != wa.MediaImage
	if animated {
		b.reply(ctx, m, "⏳ Haciendo el sticker…")
		webp, err = b.stk.FromVideo(ctx, data) // FromVideo aplica su propio plazo de conversión

	} else {
		webp, err = b.stk.FromImage(data)
	}
	if err != nil {
		b.log.Warn("sticker: conversión", "err", err)
		if errors.Is(err, sticker.ErrSetup) {
			b.reply(ctx, m, "⚠️ No pude preparar el conversor de video, probá más tarde.")
		} else {
			fail()
		}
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
	for _, id := range SystemOrder {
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

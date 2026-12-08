package bot

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"avisador/internal/actions"
	"avisador/internal/sticker"
	"avisador/internal/store"
	"avisador/internal/wa"
)

const maxMediaBytes = 64 << 20

type TextDef struct{ Key, Label, Default string }

// SystemDef son los valores por defecto de un integrado; el orden de SystemDefs es el de la lista y la ayuda.
type SystemDef struct {
	ID                string
	Aliases           []string
	Name, Description string
	Texts             []TextDef
}

var SystemDefs = []SystemDef{
	{ID: "echo", Name: "Repetir mensaje", Description: "Responde con el texto que escribís después del comando.",
		Aliases: []string{"!mensaje", "!decir"},
		Texts:   []TextDef{{"empty", "Si no escriben nada después", "Escribí algo después del comando, ej: !mensaje Hola"}}},
	{ID: "sticker", Name: "Hacer sticker", Description: "Convierte la imagen o el video que mandás o citás en un sticker.",
		Aliases: []string{"!sticker", "!stk"},
		Texts: []TextDef{
			{"no_media", "Cuando no mandan imagen ni video", "Mandá o citá una imagen o video con !sticker"},
			{"wrong_media", "Si mandan otro tipo de archivo", "Solo puedo hacer stickers de imágenes o videos"},
			{"too_big", "Si el archivo es muy grande", "El archivo es muy grande (máx. 64 MB)"},
			{"working", "Mientras hace un sticker de video", "⏳ Haciendo el sticker…"},
			{"failed", "Si falla", "⚠️ No pude hacer el sticker."},
			{"no_converter", "Si falta el conversor de video", "⚠️ No pude preparar el conversor de video, probá más tarde."},
		}},
	{ID: "help", Name: "Ver esta ayuda", Description: "Lista los comandos que podés usar.",
		Aliases: []string{"!ayuda", "!help"},
		Texts: []TextDef{
			{"header", "Encabezado de la lista", "📋 Comandos disponibles:"},
			{"empty", "Si no tiene comandos", "No tenés comandos disponibles."},
		}},
}

// EffectiveSystem es un SystemCommand con Name/Description/Aliases/Scope/Texts ya resueltos contra los defaults.
type EffectiveSystem = store.SystemCommand

func SystemDefFor(id string) (SystemDef, bool) {
	for _, d := range SystemDefs {
		if d.ID == id {
			return d, true
		}
	}
	return SystemDef{}, false
}

func Effective(c store.SystemCommand) EffectiveSystem {
	d, _ := SystemDefFor(c.ID)
	e := c
	if e.Name == "" {
		e.Name = d.Name
	}
	if e.Description == "" {
		e.Description = d.Description
	}
	if len(e.Aliases) == 0 {
		e.Aliases = slices.Clone(d.Aliases)
	}
	if e.Scope == "" {
		e.Scope = "both"
	}
	e.Texts = map[string]string{}
	for _, t := range d.Texts {
		e.Texts[t.Key] = t.Default
		if v := c.Texts[t.Key]; v != "" {
			e.Texts[t.Key] = v
		}
	}
	return e
}

// LoadSystems devuelve los integrados efectivos en el orden de SystemDefs.
func LoadSystems(st *store.Store) ([]EffectiveSystem, error) {
	out := make([]EffectiveSystem, 0, len(SystemDefs))
	for _, d := range SystemDefs {
		c, err := st.GetSystemCommand(d.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, Effective(c))
	}
	return out, nil
}

func outOfScope(scope string, isGroup bool) bool {
	return (scope == "private" && isGroup) || (scope == "groups" && !isGroup)
}

func (b *Bot) handleSystem(ctx context.Context, sc EffectiveSystem, rest string, m *wa.Incoming, v actions.Vars) {
	say := func(key string) { b.reply(ctx, m, actions.Expand(sc.Texts[key], v)) }
	switch sc.ID {
	case "echo":
		if rest == "" {
			say("empty")
			return
		}
		b.reply(ctx, m, rest)
	case "help":
		b.reply(ctx, m, b.helpText(m.SenderPhone, v))
	case "sticker":
		b.handleSticker(ctx, m, say)
	}
}

func (b *Bot) handleSticker(ctx context.Context, m *wa.Incoming, say func(key string)) {
	if m.Media == "" {
		say("no_media")
		return
	}
	if m.Media != wa.MediaImage && m.Media != wa.MediaVideo && m.Media != wa.MediaGif {
		say("wrong_media")
		return
	}
	fail := func() { say("failed") }
	if b.stk == nil {
		fail()
		return
	}
	if m.Size > maxMediaBytes { // antes de descargar; el chequeo de abajo cubre Size desconocido (0)
		say("too_big")
		return
	}
	data, err := b.client.DownloadMedia(ctx, m)
	if err != nil {
		b.log.Warn("sticker: descarga", "err", err)
		fail()
		return
	}
	if len(data) > maxMediaBytes {
		say("too_big")
		return
	}
	var res sticker.Result
	animated := m.Media != wa.MediaImage
	if animated {
		say("working")
		res, err = b.stk.FromVideoWithAudio(ctx, data, m.Media == wa.MediaVideo) // FromVideoWithAudio aplica su propio plazo de conversión
	} else {
		res.WebP, err = b.stk.FromImage(data)
	}
	if err != nil {
		b.log.Warn("sticker: conversión", "err", err)
		if errors.Is(err, sticker.ErrSetup) {
			say("no_converter")
		} else {
			fail()
		}
		return
	}
	var audio *wa.StickerAudio
	if len(res.Audio) > 0 {
		audio = &wa.StickerAudio{Data: res.Audio, Seconds: res.AudioSeconds}
	}
	if err := b.client.SendSticker(ctx, m.ChatJID, res.WebP, animated, audio, m); err != nil {
		b.log.Warn("sticker: envío", "err", err)
	}
}

// HelpText lista los comandos que el teléfono puede usar.
func (b *Bot) HelpText(phone string) string {
	users, _ := b.st.ListUsers()
	return b.helpText(phone, actions.BaseVars(senderName(users, phone, ""), "", time.Now()))
}

func (b *Bot) helpText(phone string, v actions.Vars) string {
	users, _ := b.st.ListUsers()
	systems, _ := LoadSystems(b.st)
	help := Effective(store.SystemCommand{ID: "help"})
	var lines []string
	for _, sc := range systems {
		if sc.ID == "help" {
			help = sc
		}
		if sc.Enabled && allowed(users, phone, sc.AllowAll, sc.AllowUserIDs) {
			lines = append(lines, fmt.Sprintf("• %s — %s", sc.Aliases[0], sc.Name))
		}
	}
	cmds, _ := b.st.ListCommands()
	for _, c := range cmds {
		if c.Enabled && allowed(users, phone, c.AllowAll, c.AllowUserIDs) {
			lines = append(lines, fmt.Sprintf("• %s — %s", c.Trigger, c.Name))
		}
	}
	if len(lines) == 0 {
		return actions.Expand(help.Texts["empty"], v)
	}
	return actions.Expand(help.Texts["header"], v) + "\n" + strings.Join(lines, "\n")
}

// senderName: el nombre cargado en Usuarios si el teléfono coincide; si no, fallback.
func senderName(users []store.User, phone, fallback string) string {
	name := fallback
	for _, u := range users {
		if phone != "" && store.PhonesMatch(u.Phone, phone) {
			name = u.Name
		}
	}
	return name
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

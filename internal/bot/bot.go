package bot

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"avisador/internal/actions"
	"avisador/internal/sticker"
	"avisador/internal/store"
	"avisador/internal/wa"
)

// FailText es lo que se manda después de las salidas parciales cuando un paso falla.
const FailText = "⚠️ No pude completar el comando."

type StickerMaker interface {
	FromImage(data []byte) ([]byte, error)
	FromVideoWithAudio(ctx context.Context, data []byte, withAudio bool) (sticker.Result, error)
}

type Bot struct {
	st     *store.Store
	client wa.Client
	runner *actions.Runner
	stk    StickerMaker
	log    *slog.Logger

	mu      sync.Mutex
	lastErr string
}

func New(st *store.Store, client wa.Client, runner *actions.Runner, stk StickerMaker, log *slog.Logger) *Bot {
	return &Bot{st: st, client: client, runner: runner, stk: stk, log: log}
}

func (b *Bot) Power() bool {
	v, ok, err := b.st.GetSetting("power")
	return err != nil || !ok || v != "off"
}

func (b *Bot) SetPower(on bool) error {
	v := "off"
	if on {
		v = "on"
	}
	return b.st.SetSetting("power", v)
}

func (b *Bot) LastError() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.lastErr
}

// ReportError deja un aviso en LastError (lo usan los programados).
func (b *Bot) ReportError(s string) { b.setErr(s) }

func (b *Bot) setErr(s string) {
	b.mu.Lock()
	b.lastErr = s
	b.mu.Unlock()
}

func (b *Bot) reply(ctx context.Context, m *wa.Incoming, text string) {
	if err := b.client.SendText(ctx, m.ChatJID, text, m); err != nil {
		b.log.Warn("envío de texto", "err", err)
	}
}

func (b *Bot) Handle(ctx context.Context, m *wa.Incoming) {
	defer func() {
		if r := recover(); r != nil {
			b.log.Error("pánico en Handle", "panic", r)
			b.setErr(fmt.Sprint("pánico: ", r))
		}
	}()
	if !b.Power() || (m.Text == "" && m.Media == "") {
		return
	}
	users, err := b.st.ListUsers()
	if err != nil {
		b.log.Error("usuarios", "err", err)
		return
	}
	// Integrados primero; si el alias coincide pero no corresponde (pausado, alcance, permiso), silencio.
	systems, err := LoadSystems(b.st)
	if err != nil {
		b.log.Error("integrados", "err", err)
		return
	}
	for _, sc := range systems {
		for _, a := range sc.Aliases {
			rest, ok := MatchTrigger(m.Text, store.Command{Trigger: a, Match: "exact"})
			if !ok {
				continue
			}
			if sc.Enabled && !outOfScope(sc.Scope, m.IsGroup) && allowed(users, m.SenderPhone, sc.AllowAll, sc.AllowUserIDs) {
				b.handleSystem(ctx, sc, rest, m, actions.BaseVars(senderName(users, m.SenderPhone, m.SenderName), rest, time.Now()))
			}
			return
		}
	}
	cmds, err := b.st.ListCommands()
	if err != nil {
		b.log.Error("comandos", "err", err)
		return
	}
	rank := map[string]int{"exact": 0, "prefix": 1, "contains": 2}
	sort.SliceStable(cmds, func(i, j int) bool {
		if rank[cmds[i].Match] != rank[cmds[j].Match] {
			return rank[cmds[i].Match] < rank[cmds[j].Match]
		}
		return cmds[i].ID < cmds[j].ID
	})
	for _, c := range cmds {
		if !c.Enabled {
			continue
		}
		rest, ok := MatchTrigger(m.Text, c)
		if !ok {
			continue
		}
		if outOfScope(c.Scope, m.IsGroup) {
			return
		}
		if !allowed(users, m.SenderPhone, c.AllowAll, c.AllowUserIDs) {
			return
		}
		outs, err := b.runner.Run(ctx, c.Steps, actions.BaseVars(senderName(users, m.SenderPhone, m.SenderName), rest, time.Now()))
		b.send(ctx, m, outs)
		if err != nil {
			b.reply(ctx, m, FailText)
			b.setErr(fmt.Sprintf("%s: %v", c.Trigger, err))
			b.log.Warn("comando falló", "trigger", c.Trigger, "err", err)
		}
		return
	}
}

func (b *Bot) send(ctx context.Context, m *wa.Incoming, outs []actions.Output) {
	for _, o := range outs {
		var err error
		if o.Kind == "file" {
			err = b.client.SendFile(ctx, m.ChatJID, o.FilePath, o.Caption, m)
		} else {
			err = b.client.SendText(ctx, m.ChatJID, o.Text, m)
		}
		if err != nil {
			b.log.Warn("envío", "err", err)
		}
	}
}

// Simulate corre los pasos sin permisos, alcance ni enabled y devuelve las salidas.
func (b *Bot) Simulate(ctx context.Context, c store.Command, text, senderName string) ([]actions.Output, error) {
	rest, ok := MatchTrigger(text, c)
	if !ok {
		rest = text
	}
	return b.runner.Run(ctx, c.Steps, actions.BaseVars(senderName, rest, time.Now()))
}

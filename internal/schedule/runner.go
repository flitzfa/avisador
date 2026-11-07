package schedule

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"avisador/internal/actions"
	"avisador/internal/store"
	"avisador/internal/wa"
)

const (
	tickEvery = 30 * time.Second
	maxLate   = 5 * time.Minute // más atrasado que esto (PC apagada) no se envía
)

type Runner struct {
	st        *store.Store
	client    wa.Client
	runner    *actions.Runner
	powered   func() bool // bot encendido
	connected func() bool // WhatsApp conectado
	log       *slog.Logger
	// OnError, si no es nil, recibe el último fallo de un programado (para mostrarlo en la app).
	OnError func(string)
}

func NewRunner(st *store.Store, client wa.Client, runner *actions.Runner, powered, connected func() bool, log *slog.Logger) *Runner {
	return &Runner{st: st, client: client, runner: runner, powered: powered, connected: connected, log: log}
}

// Start ejecuta Tick de inmediato y luego cada 30 s, en una goroutine que termina con ctx;
// el canal devuelto se cierra cuando esa goroutine terminó.
func (r *Runner) Start(ctx context.Context) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.Tick(ctx, time.Now())
		t := time.NewTicker(tickEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				r.Tick(ctx, now)
			}
		}
	}()
	return done
}

func (r *Runner) Tick(ctx context.Context, now time.Time) {
	list, err := r.st.ListSchedules()
	if err != nil {
		r.log.Error("programados: listar", "err", err)
		return
	}
	for _, sc := range list {
		if sc.Enabled && sc.NextRunAt != nil && !sc.NextRunAt.After(now) {
			r.runOne(ctx, sc, now)
		}
	}
}

func (r *Runner) fail(sc store.Schedule, err error) {
	r.log.Warn("programado", "name", sc.Name, "err", err)
	if r.OnError != nil {
		r.OnError(fmt.Sprintf("programado %q: %v", sc.Name, err))
	}
}

func (r *Runner) runOne(ctx context.Context, sc store.Schedule, now time.Time) {
	defer func() {
		if p := recover(); p != nil {
			r.log.Error("programado: pánico", "name", sc.Name, "panic", p)
		}
	}()
	late := now.Sub(*sc.NextRunAt)
	powered := r.powered()
	// Encendido pero sin conexión: queda vencido y se reintenta en el próximo tick (tope: maxLate).
	if late <= maxLate && powered && !r.connected() {
		return
	}
	// Se avanza antes de enviar: si algo falla o se cuelga, no se repite en el próximo tick.
	if next, ok := NextRun(sc.Spec, now); ok {
		if err := r.st.SetNextRun(sc.ID, &next); err != nil {
			r.log.Error("programado: avanzar", "name", sc.Name, "err", err)
			return
		}
	} else {
		if err := r.st.DisableSchedule(sc.ID); err != nil {
			r.log.Error("programado: terminar", "name", sc.Name, "err", err)
			return
		}
	}
	if late > maxLate || !powered {
		r.log.Info("programado: omitido", "name", sc.Name, "late", late)
		return
	}
	outs, err := r.runner.Run(ctx, sc.Steps, actions.BaseVars(sc.TargetName, "", now))
	for _, o := range outs {
		var serr error
		if o.Kind == "file" {
			serr = r.client.SendFile(ctx, sc.TargetJID, o.FilePath, o.Caption, nil)
		} else {
			serr = r.client.SendText(ctx, sc.TargetJID, o.Text, nil)
		}
		if serr != nil {
			r.fail(sc, serr)
		}
	}
	if err != nil {
		r.fail(sc, err)
	}
}

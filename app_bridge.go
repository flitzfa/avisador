package main

import (
	"context"
	"errors"
	"strings"

	"avisador/internal/bridge"
	"avisador/internal/sticker"
	"avisador/internal/wa"
)

// Claves en la tabla settings para el puente con el navegador (userscript de X/Twitter).
const (
	setBridgeOn     = "bridge_on"
	setBridgeToken  = "bridge_token"
	setBridgeJID    = "bridge_target_jid"
	setBridgeTarget = "bridge_target_name"
)

type BridgeDTO struct {
	On         bool   // activado en Ajustes
	Running    bool   // escuchando de verdad
	Addr       string // 127.0.0.1:puerto
	Token      string
	TargetJID  string
	TargetName string
	Error      string // por qué no arrancó, si On y no Running
}

func (a *App) setting(key string) string {
	v, ok, err := a.st.GetSetting(key)
	if err != nil || !ok {
		return ""
	}
	return v
}

func (a *App) newBridge(stk *sticker.Maker) *bridge.Server {
	return bridge.New(bridge.Config{
		Token:     func() string { return a.setting(setBridgeToken) },
		Target:    func() (string, string) { return a.setting(setBridgeJID), a.setting(setBridgeTarget) },
		Connected: a.waConnected,
		Image: stk.FromImage,
		Video: func(ctx context.Context, data []byte, withAudio bool) (bridge.Media, error) {
			res, err := stk.FromVideoWithAudio(ctx, data, withAudio)
			return bridge.Media{WebP: res.WebP, Audio: res.Audio, AudioSeconds: res.AudioSeconds}, err
		},
		Send: func(ctx context.Context, jid string, m bridge.Media, animated bool) error {
			var audio *wa.StickerAudio
			if len(m.Audio) > 0 {
				audio = &wa.StickerAudio{Data: m.Audio, Seconds: m.AudioSeconds}
			}
			return a.svc.SendSticker(ctx, jid, m.WebP, animated, audio, nil)
		},
		Log: a.log,
	})
}

// startBridge arranca el puente si quedó activado; un error queda en a.bridgeErr (no frena la app).
func (a *App) startBridge() {
	if a.setting(setBridgeOn) != "on" {
		return
	}
	err := a.bridge.Start(bridge.Addr)
	a.mu.Lock()
	a.bridgeErr = ""
	if err != nil {
		a.bridgeErr = err.Error()
	}
	a.mu.Unlock()
	if err != nil {
		a.log.Error("puente: start", "err", err)
	}
}

func (a *App) bridgeDTO() BridgeDTO {
	a.mu.Lock()
	e := a.bridgeErr
	a.mu.Unlock()
	d := BridgeDTO{
		On:         a.setting(setBridgeOn) == "on",
		Running:    a.bridge.Running(),
		Addr:       bridge.Addr,
		Token:      a.setting(setBridgeToken),
		TargetJID:  a.setting(setBridgeJID),
		TargetName: a.setting(setBridgeTarget),
	}
	if d.On && !d.Running {
		d.Error = e
	}
	return d
}

func (a *App) GetBridge() (BridgeDTO, error) {
	<-a.ready
	if a.bridge == nil {
		return BridgeDTO{}, errNotStarted
	}
	return a.bridgeDTO(), nil
}

// SetBridge activa o desactiva el puente; al activarlo por primera vez genera el token.
func (a *App) SetBridge(on bool) (BridgeDTO, error) {
	<-a.ready
	if a.bridge == nil {
		return BridgeDTO{}, errNotStarted
	}
	if !on {
		a.bridge.Stop()
		if err := a.st.SetSetting(setBridgeOn, "off"); err != nil {
			return a.bridgeDTO(), err
		}
		a.log.Info("puente", "on", false)
		return a.bridgeDTO(), nil
	}
	if a.setting(setBridgeToken) == "" {
		if _, err := a.rotateBridgeToken(); err != nil {
			return a.bridgeDTO(), err
		}
	}
	if err := a.st.SetSetting(setBridgeOn, "on"); err != nil {
		return a.bridgeDTO(), err
	}
	a.startBridge()
	a.log.Info("puente", "on", true)
	d := a.bridgeDTO()
	if !d.Running && d.Error != "" {
		return d, errors.New(d.Error)
	}
	return d, nil
}

func (a *App) rotateBridgeToken() (string, error) {
	t, err := bridge.NewToken()
	if err != nil {
		return "", err
	}
	return t, a.st.SetSetting(setBridgeToken, t)
}

// NewBridgeToken cambia el token: el userscript va a tener que pegar el nuevo.
func (a *App) NewBridgeToken() (BridgeDTO, error) {
	<-a.ready
	if a.bridge == nil {
		return BridgeDTO{}, errNotStarted
	}
	if _, err := a.rotateBridgeToken(); err != nil {
		return a.bridgeDTO(), err
	}
	return a.bridgeDTO(), nil
}

// SetBridgeTarget elige el chat (grupo o contacto) donde caen los stickers del navegador.
func (a *App) SetBridgeTarget(jid, name string) error {
	<-a.ready
	if a.st == nil {
		return errNotStarted
	}
	jid = strings.TrimSpace(jid)
	if jid == "" {
		return errors.New("elegí un chat")
	}
	if name == "" {
		name = jid
	}
	if err := a.st.SetSetting(setBridgeJID, jid); err != nil {
		return err
	}
	return a.st.SetSetting(setBridgeTarget, name)
}

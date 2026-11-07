package sticker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"syscall"

	"github.com/gen2brain/webp"
)

type Profile struct{ FPS, Quality, Size int }

var Profiles = []Profile{{10, 85, 512}, {10, 80, 512}, {8, 80, 512}, {8, 75, 512}, {8, 70, 512}, {8, 75, 448}, {8, 70, 448}, {6, 70, 512}, {6, 60, 448}, {5, 60, 384}, {5, 50, 384}, {4, 50, 320}}

// SpeedFactor acelera los videos que pasan de 10,5 s para que entren en 10 s.
func SpeedFactor(durationSec float64) float64 {
	if durationSec > MaxDurationSec+0.5 {
		return durationSec / MaxDurationSec
	}
	return 1
}

var durRe = regexp.MustCompile(`Duration:\s*(\d+):(\d+):(\d+(?:\.\d+)?)`)

// ParseDuration lee "Duration: HH:MM:SS.ss" de la salida de ffmpeg.
func ParseDuration(s string) (float64, bool) {
	g := durRe.FindStringSubmatch(s)
	if g == nil {
		return 0, false
	}
	h, _ := strconv.ParseFloat(g[1], 64)
	m, _ := strconv.ParseFloat(g[2], 64)
	sec, _ := strconv.ParseFloat(g[3], 64)
	return h*3600 + m*60 + sec, true
}

func run(ctx context.Context, ff string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, ff, append([]string{"-hide_banner", "-nostdin"}, args...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.Bytes(), err
}

// FromVideo convierte un video/gif en un webp animado de ≤ 500 KB.
func (m *Maker) FromVideo(ctx context.Context, data []byte) ([]byte, error) {
	select {
	case videoSem <- struct{}{}:
		defer func() { <-videoSem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	ff, err := m.ensureFFmpeg(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, ConvertTimeout) // el plazo corre recién después de tener ffmpeg
	defer cancel()
	dir, err := os.MkdirTemp("", "avisador-stk-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "in.bin")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return nil, err
	}
	info, _ := run(ctx, ff, "-i", in) // sale con error por no tener salida; solo interesa stderr
	dur, _ := ParseDuration(string(info))
	speed := SpeedFactor(dur)
	for _, p := range Profiles {
		out, err := encodeProfile(ctx, ff, in, dir, speed, p)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		if len(out) <= MaxVideoSize {
			return out, nil
		}
	}
	return nil, errors.New("el video no entra en 500 KB")
}

func encodeProfile(ctx context.Context, ff, in, dir string, speed float64, p Profile) ([]byte, error) {
	frames := filepath.Join(dir, "f")
	if err := os.MkdirAll(frames, 0o755); err != nil {
		return nil, err
	}
	defer os.RemoveAll(frames)
	vf := fmt.Sprintf("setpts=PTS/%.4f,fps=%d,scale=%d:%d:force_original_aspect_ratio=decrease:flags=lanczos,format=rgba,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=0x00000000", speed, p.FPS, p.Size, p.Size)
	if msg, err := run(ctx, ff, "-y", "-i", in, "-vf", vf, "-t", "10", "-an", filepath.Join(frames, "%04d.png")); err != nil {
		return nil, fmt.Errorf("ffmpeg: %v: %s", err, tail(msg))
	}
	names, _ := filepath.Glob(filepath.Join(frames, "*.png"))
	if len(names) == 0 {
		return nil, errors.New("ffmpeg no produjo cuadros")
	}
	sort.Strings(names)
	anim := &webp.WEBP{}
	for _, n := range names {
		f, err := os.Open(n)
		if err != nil {
			return nil, err
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			return nil, err
		}
		anim.Image = append(anim.Image, image.Image(img))
		anim.Delay = append(anim.Delay, 1000/p.FPS)
	}
	var out bytes.Buffer
	if err := webp.EncodeAll(&out, anim, webp.Options{Quality: p.Quality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func tail(b []byte) string {
	if len(b) > 300 {
		b = b[len(b)-300:]
	}
	return string(b)
}

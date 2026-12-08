package sticker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"
)

// Result es el sticker listo para enviar: el WebP y, si se pidió y el video traía
// pista de sonido, el audio en OGG/Opus.
type Result struct {
	WebP         []byte
	Audio        []byte
	AudioSeconds uint32
}

type Profile struct{ FPS, Quality, Size int }

// Profiles prioriza fluidez a 30 fps con buena calidad (512 px); si un video largo/complejo
// supera los 500 KB, baja primero los fps manteniendo buena nitidez antes de reducir calidad o escala.
var Profiles = []Profile{
	{30, 80, 512}, {30, 70, 512}, {30, 60, 512},
	{24, 70, 512}, {24, 60, 512},
	{20, 70, 512}, {20, 60, 448},
	{15, 70, 512}, {15, 60, 448}, {15, 55, 384},
	{12, 60, 448}, {12, 50, 384},
	{10, 60, 448}, {10, 50, 384},
	{8, 55, 384}, {6, 50, 384}, {4, 45, 320},
}

var (
	durRe         = regexp.MustCompile(`Duration:\s*(\d+):(\d+):(\d+(?:\.\d+)?)`)
	audioStreamRe = regexp.MustCompile(`(?m)Stream #\d+:\d+.*:\s*Audio:`)
)

// HasAudio indica si la salida de inspección de ffmpeg reporta al menos una pista de audio.
func HasAudio(info string) bool {
	return audioStreamRe.MatchString(info)
}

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

// FromVideo convierte un video/gif en un webp animado de ≤ 500 KB (sin audio).
func (m *Maker) FromVideo(ctx context.Context, data []byte) ([]byte, error) {
	res, err := m.FromVideoWithAudio(ctx, data, false)
	return res.WebP, err
}

// FromVideoWithAudio convierte un video/gif en un webp animado de ≤ 500 KB y, si withAudio es true
// y el archivo trae pista de audio, extrae también el audio en OGG/Opus (hasta 10 s).
func (m *Maker) FromVideoWithAudio(ctx context.Context, data []byte, withAudio bool) (Result, error) {
	select {
	case videoSem <- struct{}{}:
		defer func() { <-videoSem }()
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
	ff, err := m.ensureFFmpeg(ctx)
	if err != nil {
		return Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, ConvertTimeout) // el plazo corre recién después de tener ffmpeg
	defer cancel()
	dir, err := os.MkdirTemp("", "avisador-stk-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "in.bin")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return Result{}, err
	}
	info, _ := run(ctx, ff, "-i", in) // sale con error por no tener salida; solo interesa stderr
	infoStr := string(info)
	dur, _ := ParseDuration(infoStr)
	var webpOut []byte
	for _, p := range Profiles {
		out, err := encodeProfile(ctx, ff, in, dir, p)
		if err != nil {
			if ctx.Err() != nil {
				return Result{}, ctx.Err()
			}
			return Result{}, err
		}
		if len(out) <= MaxVideoSize {
			webpOut = out
			break
		}
	}
	if webpOut == nil {
		return Result{}, errors.New("el video no entra en 500 KB")
	}
	res := Result{WebP: webpOut}
	if withAudio && HasAudio(infoStr) {
		audio, secs, err := extractAudio(ctx, ff, in, dir, dur)
		if err != nil {
			if ctx.Err() != nil {
				return Result{}, ctx.Err()
			}
			return Result{}, err
		}
		res.Audio = audio
		res.AudioSeconds = secs
	}
	return res, nil
}

func extractAudio(ctx context.Context, ff, in, dir string, dur float64) ([]byte, uint32, error) {
	outPath := filepath.Join(dir, "audio.ogg")
	args := []string{"-y", "-i", in, "-vn",
		"-t", strconv.FormatFloat(MaxDurationSec, 'f', -1, 64),
		"-c:a", "libopus", "-b:a", "48k", "-ac", "1", "-ar", "48000", "-application", "audio", outPath}
	if msg, err := run(ctx, ff, args...); err != nil {
		return nil, 0, fmt.Errorf("ffmpeg audio: %v: %s", err, tail(msg))
	}
	audio, err := os.ReadFile(outPath)
	if err != nil {
		return nil, 0, err
	}
	if len(audio) == 0 {
		return nil, 0, nil
	}
	effDur := dur
	if effDur <= 0 {
		if ainfo, _ := run(ctx, ff, "-i", outPath); len(ainfo) > 0 {
			effDur, _ = ParseDuration(string(ainfo))
		}
	}
	if effDur > MaxDurationSec {
		effDur = MaxDurationSec
	}
	secs := uint32(math.Ceil(effDur))
	if secs == 0 {
		secs = 1
	}
	return audio, secs, nil
}

func encodeProfile(ctx context.Context, ff, in, dir string, p Profile) ([]byte, error) {
	outPath := filepath.Join(dir, "out.webp")
	vf := fmt.Sprintf("setpts=PTS-STARTPTS,fps=%d,scale=%d:%d:force_original_aspect_ratio=decrease:flags=lanczos,format=rgba,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=0x00000000", p.FPS, p.Size, p.Size)
	if msg, err := run(ctx, ff, "-y", "-i", in, "-vf", vf, "-fps_mode", "cfr", "-t", strconv.FormatFloat(MaxDurationSec, 'f', -1, 64), "-an",
		"-c:v", "libwebp_anim", "-loop", "0", "-q:v", strconv.Itoa(p.Quality), "-compression_level", "4", outPath); err != nil {
		return nil, fmt.Errorf("ffmpeg: %v: %s", err, tail(msg))
	}
	out, err := os.ReadFile(outPath)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("ffmpeg no produjo el sticker")
	}
	return out, nil
}

func tail(b []byte) string {
	if len(b) > 300 {
		b = b[len(b)-300:]
	}
	return string(b)
}

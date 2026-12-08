package sticker_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"avisador/internal/sticker"

	"github.com/gen2brain/webp"
)

func TestParseDuration(t *testing.T) {
	d, ok := sticker.ParseDuration("  Duration: 00:01:02.50, start: 0")
	if !ok || d != 62.5 {
		t.Fatal(d)
	}
	if _, ok := sticker.ParseDuration("nada"); ok {
		t.Fatal()
	}
}

func TestHasAudio(t *testing.T) {
	if !sticker.HasAudio("  Stream #0:1[0x2](und): Audio: aac (LC), 44100 Hz, stereo") {
		t.Fatal("debía detectar pista de audio")
	}
	if sticker.HasAudio("  Stream #0:0[0x1](und): Video: h264, yuv420p") {
		t.Fatal("no debía detectar audio en video mudo")
	}
}

func TestFromImage512(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 300, 100))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	out, err := (&sticker.Maker{}).FromImage(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	img, err := webp.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 512 || b.Dy() != 512 {
		t.Fatal(b)
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Fatal("(0,0) debía ser transparente")
	}
	if c := color.NRGBAModel.Convert(img.At(256, 256)).(color.NRGBA); c.A == 0 {
		t.Fatal("el centro debía ser opaco")
	}
}

func TestFromImageRejectsGarbage(t *testing.T) {
	if _, err := (&sticker.Maker{}).FromImage([]byte("hola")); err == nil {
		t.Fatal("debía fallar")
	}
}

func TestFromVideo(t *testing.T) {
	ff := os.Getenv("AVISADOR_FFMPEG")
	if ff == "" {
		t.Skip("AVISADOR_FFMPEG no definido")
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "in.mp4")
	gen := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=duration=15:size=640x360:rate=30", "-pix_fmt", "yuv420p", in)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	data, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	m := &sticker.Maker{BinDir: filepath.Dir(ff)}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	out, err := m.FromVideo(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > sticker.MaxVideoSize {
		t.Fatal(len(out))
	}
	anim, err := webp.DecodeAll(bytes.NewReader(out))
	if err != nil || len(anim.Image) < 2 {
		t.Fatal(err, len(anim.Image))
	}
	t.Logf("webp animado: %d bytes, %d cuadros", len(out), len(anim.Image))
}

func TestFromVideoWithAudio(t *testing.T) {
	ff := os.Getenv("AVISADOR_FFMPEG")
	if ff == "" {
		t.Skip("AVISADOR_FFMPEG no definido")
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "in_audio.mp4")
	gen := exec.Command(ff, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=duration=3:size=320x240:rate=15",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=3",
		"-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", in)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	data, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	m := &sticker.Maker{BinDir: filepath.Dir(ff)}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	res, err := m.FromVideoWithAudio(ctx, data, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.WebP) == 0 || len(res.WebP) > sticker.MaxVideoSize {
		t.Fatalf("webp inesperado: %d bytes", len(res.WebP))
	}
	if len(res.Audio) < 4 || string(res.Audio[:4]) != "OggS" {
		t.Fatalf("audio no es OGG/Opus: %d bytes", len(res.Audio))
	}
	if res.AudioSeconds < 2 || res.AudioSeconds > 4 {
		t.Fatalf("duración inesperada: %d s", res.AudioSeconds)
	}
	t.Logf("sticker con sonido: webp %d bytes, audio %d bytes (%d s)", len(res.WebP), len(res.Audio), res.AudioSeconds)
}

func TestFromImageRejectsHugeDimensions(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	// IHDR: firma(8) + largo(4) + "IHDR"(4) → ancho en [16:20], alto en [20:24], CRC en [29:33].
	binary.BigEndian.PutUint32(b[16:], 20000)
	binary.BigEndian.PutUint32(b[20:], 20000)
	binary.BigEndian.PutUint32(b[29:], crc32.ChecksumIEEE(b[12:29]))
	_, err := (&sticker.Maker{}).FromImage(b)
	if err == nil || !strings.Contains(err.Error(), "demasiado grande") {
		t.Fatal(err)
	}
}

func TestFFmpegInstallIgnoresCallerCancel(t *testing.T) {
	var dlErr error
	m := &sticker.Maker{BinDir: t.TempDir(), Download: func(ctx context.Context) (string, error) {
		dlErr = ctx.Err()
		return "", errors.New("corte de prueba")
	}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // el plazo del llamador ya venció
	if _, err := sticker.EnsureFFmpeg(m, ctx); !errors.Is(err, sticker.ErrSetup) {
		t.Fatal(err)
	}
	if dlErr != nil {
		t.Fatal("la descarga heredó la cancelación:", dlErr)
	}
}

func TestFFmpegHashMismatch(t *testing.T) {
	bin := t.TempDir()
	m := &sticker.Maker{BinDir: bin, Download: func(context.Context) (string, error) {
		p := filepath.Join(t.TempDir(), "x.zip")
		f, _ := os.Create(p)
		w := zip.NewWriter(f)
		e, _ := w.Create("ffmpeg-7.1/bin/ffmpeg.exe")
		e.Write([]byte("no soy ffmpeg"))
		w.Close()
		f.Close()
		return p, nil
	}}
	if _, err := m.FromVideo(context.Background(), []byte("x")); err == nil {
		t.Fatal("debía fallar por hash")
	}
	if _, err := os.Stat(filepath.Join(bin, "ffmpeg.exe")); err == nil {
		t.Fatal("no debía quedar ffmpeg.exe")
	}
}

package sticker_test

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"avisador/internal/sticker"

	"github.com/gen2brain/webp"
)

func TestSpeedFactor(t *testing.T) {
	if sticker.SpeedFactor(10.4) != 1 || sticker.SpeedFactor(0) != 1 {
		t.Fatal()
	}
	if f := sticker.SpeedFactor(20); f != 2 {
		t.Fatal(f)
	}
}

func TestParseDuration(t *testing.T) {
	d, ok := sticker.ParseDuration("  Duration: 00:01:02.50, start: 0")
	if !ok || d != 62.5 {
		t.Fatal(d)
	}
	if _, ok := sticker.ParseDuration("nada"); ok {
		t.Fatal()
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

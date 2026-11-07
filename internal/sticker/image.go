// Package sticker convierte imágenes y videos en stickers WebP de WhatsApp.
package sticker

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"time"

	"github.com/gen2brain/webp" // también registra el decoder webp
	"golang.org/x/image/draw"
)

const (
	CanvasSize     = 512
	MaxVideoSize   = 500 * 1024
	MaxDurationSec = 10.0
	ConvertTimeout = 120 * time.Second
	maxPixels      = 40_000_000 // evita bombas de descompresión (cabecera que promete una imagen gigante)
)

// FromImage encaja la imagen en 512×512 sobre fondo transparente (webp q80).
func (m *Maker) FromImage(data []byte) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return nil, fmt.Errorf("imagen demasiado grande (%dx%d)", cfg.Width, cfg.Height)
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 {
		return nil, errors.New("imagen vacía")
	}
	w, h := CanvasSize, CanvasSize
	if b.Dx() >= b.Dy() {
		h = max(1, b.Dy()*CanvasSize/b.Dx())
	} else {
		w = max(1, b.Dx()*CanvasSize/b.Dy())
	}
	canvas := image.NewNRGBA(image.Rect(0, 0, CanvasSize, CanvasSize))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.NRGBA{}), image.Point{}, draw.Src)
	dst := image.Rect((CanvasSize-w)/2, (CanvasSize-h)/2, (CanvasSize-w)/2+w, (CanvasSize-h)/2+h)
	draw.CatmullRom.Scale(canvas, dst, src, b, draw.Over, nil)
	var out bytes.Buffer
	if err := webp.Encode(&out, canvas, webp.Options{Quality: 80}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

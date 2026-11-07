package sticker

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	FFmpegURL    = "https://github.com/GyanD/codexffmpeg/releases/download/7.1/ffmpeg-7.1-essentials_build.zip"
	FFmpegSHA256 = "fa7d4d7e795db0e2503f49f105f46ed5852386f0cfdd819899be3b65ebde24fc"
	maxZipBytes  = 200 << 20
)

// ErrSetup indica que no se pudo preparar ffmpeg (descarga, hash o extracción).
var ErrSetup = errors.New("no se pudo preparar ffmpeg")

// Maker crea stickers. Máximo 2 conversiones de video a la vez (semáforo
// global del paquete); la tercera espera su turno.
type Maker struct {
	BinDir   string
	HTTP     *http.Client
	Download func(ctx context.Context) (string, error) // nil → descarga real; devuelve la ruta del zip
}

var (
	dlMu     sync.Mutex
	videoSem = make(chan struct{}, 2)
)

func New(binDir string) *Maker { return &Maker{BinDir: binDir} }

func (m *Maker) ensureFFmpeg(ctx context.Context) (string, error) {
	dlMu.Lock()
	defer dlMu.Unlock()
	p := filepath.Join(m.BinDir, "ffmpeg.exe")
	if _, err := os.Stat(p); err == nil { // re-chequeo bajo el lock: otro llamador pudo haberlo instalado
		return p, nil
	}
	// La descarga (~92 MB) tiene su propio plazo: no hereda el timeout de la conversión.
	ictx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Minute)
	defer cancel()
	if err := m.install(ictx, p); err != nil {
		return "", fmt.Errorf("%w: %v", ErrSetup, err)
	}
	return p, nil
}

func (m *Maker) install(ctx context.Context, dest string) error {
	if err := os.MkdirAll(m.BinDir, 0o755); err != nil {
		return err
	}
	dl := m.Download
	if dl == nil {
		dl = m.download
	}
	zp, err := dl(ctx)
	if err != nil {
		return err
	}
	defer os.Remove(zp)
	f, err := os.Open(zp)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(h, f)
	f.Close()
	if err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != FFmpegSHA256 {
		return fmt.Errorf("hash inesperado %s", got)
	}
	zr, err := zip.OpenReader(zp)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, e := range zr.File {
		if !strings.HasSuffix(e.Name, "/bin/ffmpeg.exe") {
			continue
		}
		rc, err := e.Open()
		if err != nil {
			return err
		}
		tmp, err := os.CreateTemp(m.BinDir, "ffmpeg-*.tmp")
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(tmp, rc)
		rc.Close()
		if cerr := tmp.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = os.Rename(tmp.Name(), dest)
		}
		if err != nil {
			os.Remove(tmp.Name())
		}
		return err
	}
	return errors.New("el zip no contiene bin/ffmpeg.exe")
}

// download baja el zip a un temporal dentro de BinDir (máx. 200 MB).
func (m *Maker) download(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, FFmpegURL, nil)
	if err != nil {
		return "", err
	}
	c := m.HTTP
	if c == nil {
		c = http.DefaultClient
	}
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("descarga: HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxZipBytes {
		return "", errors.New("descarga demasiado grande")
	}
	tmp, err := os.CreateTemp(m.BinDir, "ffmpeg-*.zip")
	if err != nil {
		return "", err
	}
	n, err := io.Copy(tmp, io.LimitReader(resp.Body, maxZipBytes+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxZipBytes {
		err = errors.New("descarga demasiado grande")
	}
	if err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

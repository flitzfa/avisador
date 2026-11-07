package actions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"avisador/internal/store"
)

type Output struct {
	Kind                    string // "text" | "file"
	Text, FilePath, Caption string // FilePath absoluto
}

type TextConfig struct {
	Options []string `json:"options"`
}
type FileConfig struct {
	Path    string `json:"path"` // relativo a FilesDir
	Caption string `json:"caption"`
}
type HTTPConfig struct {
	Method   string `json:"method"`
	URL      string `json:"url"`
	Body     string `json:"body"`
	JSONPath string `json:"jsonPath"`
}

type Runner struct {
	HTTP     *http.Client
	FilesDir string
	Rand     func(n int) int
}

func NewRunner(filesDir string) *Runner {
	return &Runner{FilesDir: filesDir, HTTP: &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("demasiadas redirecciones")
			}
			return nil
		},
	}}
}

func (r *Runner) Run(ctx context.Context, steps []store.Step, v Vars) ([]Output, error) {
	if v == nil {
		v = Vars{}
	}
	var outs []Output
	for _, s := range steps {
		var o *Output
		var err error
		switch s.Kind {
		case "text":
			o, err = r.text(s, v)
		case "file":
			o, err = r.file(s, v)
		case "http":
			err = r.http(ctx, s, v)
		default:
			err = fmt.Errorf("tipo de paso desconocido: %s", s.Kind)
		}
		if err != nil {
			return outs, err
		}
		if o != nil {
			outs = append(outs, *o)
		}
	}
	return outs, nil
}

func (r *Runner) text(s store.Step, v Vars) (*Output, error) {
	var c TextConfig
	if err := json.Unmarshal(s.Config, &c); err != nil {
		return nil, err
	}
	if len(c.Options) == 0 {
		return nil, errors.New("el paso de texto no tiene opciones")
	}
	pick := rand.IntN
	if r.Rand != nil {
		pick = r.Rand
	}
	return &Output{Kind: "text", Text: Expand(c.Options[pick(len(c.Options))], v)}, nil
}

func (r *Runner) file(s store.Step, v Vars) (*Output, error) {
	var c FileConfig
	if err := json.Unmarshal(s.Config, &c); err != nil {
		return nil, err
	}
	p := filepath.Clean(c.Path)
	if filepath.IsAbs(p) || filepath.VolumeName(p) != "" || strings.HasPrefix(p, `\`) || strings.HasPrefix(p, "/") ||
		p == ".." || strings.HasPrefix(p, ".."+string(filepath.Separator)) {
		return nil, errors.New("archivo fuera de la carpeta de archivos")
	}
	full := filepath.Join(r.FilesDir, p)
	if _, err := os.Stat(full); err != nil {
		return nil, fmt.Errorf("archivo no encontrado: %s", c.Path)
	}
	return &Output{Kind: "file", FilePath: full, Caption: Expand(c.Caption, v)}, nil
}

func (r *Runner) http(ctx context.Context, s store.Step, v Vars) error {
	var c HTTPConfig
	if err := json.Unmarshal(s.Config, &c); err != nil {
		return err
	}
	method := strings.ToUpper(c.Method)
	if method == "" {
		method = "GET"
	}
	if method != "GET" && method != "POST" {
		return fmt.Errorf("método HTTP no soportado: %s", c.Method)
	}
	u := expandWith(c.URL, v, url.QueryEscape)
	if pu, err := url.Parse(u); err != nil || (pu.Scheme != "http" && pu.Scheme != "https") {
		return errors.New("la URL debe ser http o https")
	}
	var body io.Reader
	var ctype string
	if method == "POST" {
		b := Expand(c.Body, v)
		body = strings.NewReader(b)
		ctype = "text/plain; charset=utf-8"
		if json.Valid([]byte(b)) {
			ctype = "application/json"
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Avisador/1.0")
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := r.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20+1))
	if err != nil {
		return err
	}
	if len(data) > 1<<20 {
		return errors.New("la respuesta supera 1 MB")
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("la URL respondió %d", resp.StatusCode)
	}
	if c.JSONPath != "" {
		res, err := JSONPath(data, c.JSONPath)
		if err != nil {
			return err
		}
		v["resultado"] = res
		return nil
	}
	rs := []rune(strings.TrimSpace(string(data)))
	if len(rs) > 2000 {
		rs = rs[:2000]
	}
	v["resultado"] = string(rs)
	return nil
}

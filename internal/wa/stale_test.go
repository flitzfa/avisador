package wa_test

import (
	"testing"
	"time"

	"avisador/internal/wa"
)

func TestIsStale(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name      string
		ts, since time.Time
		want      bool
	}{
		{"sin conectar", now, time.Time{}, true},
		{"1 min antes", now.Add(-time.Minute), now, true},
		{"5 s antes", now.Add(-5 * time.Second), now, false},
		{"después", now.Add(time.Second), now, false},
	}
	for _, c := range cases {
		if got := wa.IsStale(c.ts, c.since); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

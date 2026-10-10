package imgserver

import (
	"net/http/httptest"
	"testing"
)

func TestLimitRange(t *testing.T) {
	for in, want := range map[string]string{
		"":                  "bytes=0-8388607",
		"bytes=0-":          "bytes=0-8388607",
		"bytes=100-":        "bytes=100-8388707",
		"bytes=0-99":        "bytes=0-99",
		"bytes=10-99999999": "bytes=10-8388617",
		"bytes=-500":        "bytes=-500",
		"bytes=0-1,5-9":     "bytes=0-1,5-9",
	} {
		r := httptest.NewRequest("GET", "/poru/img/x/1/0", nil)
		if in != "" {
			r.Header.Set("Range", in)
		}
		limitRange(r)
		if got := r.Header.Get("Range"); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

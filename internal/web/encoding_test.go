package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func requestAccepting(encodings string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if encodings != "" {
		r.Header.Set("Accept-Encoding", encodings)
	}
	return r
}

// The coding picked is the server's first choice among those the client can read, and a weight of zero is a refusal.
func TestTheServerPicksItsFirstChoiceTheClientAccepts(t *testing.T) {
	cases := map[string]string{
		"":                    "",
		"identity":            "",
		"gzip":                gzipCoding,
		"gzip, deflate, br":   brotliCoding,
		"br;q=0.1, gzip;q=1":  brotliCoding,
		"br;q=0, gzip":        gzipCoding,
		"BR":                  brotliCoding,
		"*":                   brotliCoding,
		"*;q=0":               "",
		"gzip;q=0, *":         brotliCoding,
		"br;q=0, gzip;q=0, *": "",
		"br;q=nonsense, gzip": gzipCoding,
		" gzip ; q=0.5 ":      gzipCoding,
	}
	for header, want := range cases {
		if got := preferred(requestAccepting(header), brotliCoding, gzipCoding); got != want {
			t.Errorf("Accept-Encoding %q picked %q, want %q", header, got, want)
		}
	}
}

// Accept-Encoding is named in Vary once, whatever was there before it.
func TestVaryNamesAcceptEncodingOnce(t *testing.T) {
	h := http.Header{}
	h.Set("Vary", "Origin, accept-encoding")
	varyByEncoding(h)
	if got := h.Values("Vary"); len(got) != 1 {
		t.Errorf("Vary is %q, want it left as it was", got)
	}
	h = http.Header{"Vary": {"Origin"}}
	varyByEncoding(h)
	if got := h.Values("Vary"); len(got) != 2 || got[1] != "Accept-Encoding" {
		t.Errorf("Vary is %q, want Accept-Encoding added", got)
	}
}

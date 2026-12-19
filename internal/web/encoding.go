package web

import (
	"net/http"
	"strconv"
	"strings"
)

// A content coding is how a response's bytes are packed for the wire. The server picks among the ones it has in its own order of
// preference, brotli before gzip, since brotli's copy is the smaller; the client only says which it can read.
const (
	brotliCoding = "br"
	gzipCoding   = "gzip"
)

// accepts says whether a request's Accept-Encoding allows a coding: named with a weight above zero, or covered by "*" when it
// is not named at all (RFC 9110, section 12.5.3).
func accepts(r *http.Request, coding string) bool {
	wildcard := false
	for _, offer := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		name, weight := parseOffer(offer)
		if strings.EqualFold(name, coding) {
			return weight > 0
		}
		if name == "*" {
			wildcard = weight > 0
		}
	}
	return wildcard
}

// parseOffer splits one entry of Accept-Encoding into its coding and its weight. An entry with no weight weighs 1, and one with a
// weight that does not parse weighs nothing, so it is never taken.
func parseOffer(offer string) (string, float64) {
	name, params, _ := strings.Cut(offer, ";")
	name = strings.TrimSpace(name)
	value, found := strings.CutPrefix(strings.TrimSpace(params), "q=")
	if !found {
		return name, 1
	}
	weight, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return name, 0
	}
	return name, weight
}

// preferred is the first of the offered codings the request accepts, or "" for the bytes as they are.
func preferred(r *http.Request, offered ...string) string {
	for _, coding := range offered {
		if accepts(r, coding) {
			return coding
		}
	}
	return ""
}

// varyByEncoding tells every cache between here and the browser that the answer depends on Accept-Encoding, so a compressed copy
// is never handed to a client that cannot read it.
func varyByEncoding(h http.Header) {
	for _, value := range h.Values("Vary") {
		for _, field := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(field), "Accept-Encoding") {
				return
			}
		}
	}
	h.Add("Vary", "Accept-Encoding")
}

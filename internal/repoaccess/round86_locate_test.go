package repoaccess_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/getlatentic/gusto/internal/repoaccess"
)

// A repository address a person typed names owner and name; neither may change which GitHub API endpoint the App is asked.
func TestReview86LocateNameCannotRewriteAPIPath(t *testing.T) {
	var mu sync.Mutex
	var got []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		w.WriteHeader(http.StatusNotFound)
	}))
	defer api.Close()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(t.TempDir(), "app.pem")
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := repoaccess.OpenApp("1", keyFile, api.URL)
	if err != nil {
		t.Fatal(err)
	}
	forge := repoaccess.Forge{Web: api.URL, API: api.URL, App: app}
	for _, remote := range []string{api.URL + "/owner/name%3Fx=1", api.URL + "/owner/name%23frag", api.URL + "/../name"} {
		_ = forge.Check(context.Background(), remote)
	}
	for i, seen := range got {
		if seen != "/repos/owner/name/installation?" {
			t.Errorf("request %d asked GitHub for %q, not the installation of one repository", i, seen)
		}
	}
}

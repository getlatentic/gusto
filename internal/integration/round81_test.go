//go:build !windows

package integration

import (
	"context"
	"net"
	"runtime"
	"strings"
	"testing"
)

// longPlugin is a plugin whose one file is as deep as its files may be and still be read where they are, and past what a path may
// hold once the store has put them under its own folders. Only darwin's PATH_MAX is short enough for MaxDepth to reach.
func longPlugin(t *testing.T) map[string]string {
	t.Helper()
	const reach = 985
	left := reach - len(t.TempDir()) - len("/f.txt") - 1
	var parts []string
	for left > 0 {
		n := min(200, left)
		if left-n == 1 {
			n--
		}
		parts = append(parts, strings.Repeat("d", n))
		left -= n + 1
	}
	return map[string]string{
		"plugin.json":                       `{` + pluginSchema + `, "name": "reports"}`,
		strings.Join(parts, "/") + "/f.txt": "x",
	}
}

// An import that fails after it made the integration's folder removes the version's folder and leaves the integration's own,
// which holds no integration.json. List reads every folder of the store and takes one it cannot read for an error, so one failed
// first import makes List, and with it Active, fail for every integration: nothing is turned on until somebody clears the folder.
func TestReview81AFailedFirstImportDoesNotBreakTheList(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the failure is made with darwin's short PATH_MAX; on other systems any failed write after the copy does the same")
	}
	store := openStore(t)
	if _, _, err := store.Import(folder(t, longPlugin(t)), git, "ada"); err == nil {
		t.Fatal("the import was expected to fail: its files do not fit a path in the store")
	}
	if _, err := store.List(); err != nil {
		t.Errorf("List after one failed first import: %v", err)
	}
}

// A host in 100.64.0.0/10 (carrier-grade NAT, where Tailscale and many cluster networks live, and where Alibaba Cloud's metadata
// service is at 100.100.100.200) is not the public internet, yet is neither private, loopback nor link-local to Go's net.IP, so
// the check that keeps an address from reaching what the server can see lets it through.
func TestReview81AnAddressInTheSharedAddressSpaceIsNotThePublicInternet(t *testing.T) {
	for _, ip := range []string{"100.64.0.1", "100.100.100.200", "198.18.0.1", "192.0.0.8"} {
		clone := Clone{Resolve: func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP(ip)}, nil }}
		_, _, err := clone.Fetch(context.Background(), "https://git.example.com/repo.git", "", "", t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "private network") {
			t.Errorf("%s: err = %v", ip, err)
		}
	}
}

//go:build !windows

package repoaccess_test

import (
	"testing"

	"github.com/getlatentic/gusto/internal/repoaccess"
)

// An https address with more than owner/name is not a repository of the forge (the existing test names
// https://github.com/acme/api/tree/main/x), but the scp form takes everything after the owner as the name, so
// git@github.com:acme/../other/api reads as the repository "acme/../other/api" and is sent to the forge's API, and cloned with the
// App's token, as that path.
func TestReview81AScpAddressWithMoreThanOwnerAndNameIsNotARepository(t *testing.T) {
	forge := repoaccess.Forge{Web: "https://github.com"}
	for _, address := range []string{"git@github.com:acme/api/tree/main/x", "git@github.com:acme/../other/api", "git@github.com:acme/a/b.git"} {
		if repo, ours := forge.Locate(address); ours {
			t.Errorf("%q read as the repository %q", address, repo.String())
		}
	}
}

package web

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/getlatentic/gusto/internal/record"
	"github.com/getlatentic/gusto/pkg/task"
)

// proof is what the page says about a record after checking it the way
// `gusto verify` does: whether its files still match, and who signed it.
type proof struct {
	Files  int
	Wrong  []string
	Signed bool
	Signer string
	// Unchecked is why a signature whose files match could not be tied to a
	// signer: its key is not one this server holds.
	Unchecked string
	// Key is where the signer's public key is served, the one file a verifier
	// needs from this server, and needs once.
	Key     string
	Bundle  string
	Command string
}

// Holds is a record whose files match and whose signature, if any, checks.
func (p proof) Holds() bool { return len(p.Wrong) == 0 }

func (s *Server) proofOf(id string, dir task.Dir, manifest *record.Manifest) *proof {
	if manifest == nil {
		return nil
	}
	state := stateOf(dir)
	if held, ok := s.proofs.get(id, state); ok {
		return held
	}
	shown := s.checkedProof(id, dir, manifest)
	s.proofs.put(id, state, shown)
	return shown
}

// mostComplaints is how many things found wrong are kept to show; the rest are counted.
const mostComplaints = 100

// cappedComplaints is the first mostComplaints of what was found wrong, with a line counting the rest.
func cappedComplaints(wrong []string) []string {
	if len(wrong) <= mostComplaints {
		return wrong
	}
	kept := slices.Clone(wrong[:mostComplaints])
	return append(kept, fmt.Sprintf("and %d more", len(wrong)-mostComplaints))
}

// checkedProof checks a record, reading all of its files.
func (s *Server) checkedProof(id string, dir task.Dir, manifest *record.Manifest) *proof {
	shown := &proof{Files: len(manifest.Files), Bundle: "/jobs/" + id + "/bundle"}
	wrong, err := record.Check(dir)
	if err != nil {
		wrong = append(wrong, err.Error())
	}
	shown.Wrong = cappedComplaints(wrong)
	attested, err := record.Attest(dir, s.keyring)
	if err != nil && shown.Holds() {
		shown.Unchecked = record.SignedBy(dir, s.keyring)
	}
	unpack := "tar -xzf " + shellWord(id+".tar.gz") + " && "
	if !attested.Signed {
		shown.Command = unpack + "gusto verify " + shellWord(id)
		return shown
	}
	shown.Signed, shown.Signer, shown.Key = true, attested.Signer, "/keys/"+attested.Signer+".pub"
	shown.Command = unpack + "GUSTO_KEYRING=. gusto verify " + shellWord(id) + " -signed"
	return shown
}

// key serves a signer's public key by the name the keyring gives it. It is
// public: a verifier holds it before trusting anything this server says.
func (s *Server) key(w http.ResponseWriter, r *http.Request) {
	held, found := s.keyring.Named(strings.TrimSuffix(r.PathValue("file"), ".pub"))
	if !found {
		http.NotFound(w, r)
		return
	}
	text, err := held.PEM()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/x-pem-file")
	w.Header().Set("Content-Disposition", `attachment; filename="`+held.Name+`.pub"`)
	w.Write(text)
}

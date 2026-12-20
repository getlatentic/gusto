package record

import (
	"errors"
	"fmt"
	"os"

	"github.com/getlatentic/gusto/internal/atomicfile"
	"github.com/getlatentic/gusto/internal/signing"
	"github.com/getlatentic/gusto/pkg/task"
)

// SignatureFile is the detached signature over manifest.json, beside it in
// out/. It is detached because a signature inside the file it signs would need
// the file in one canonical form; this one covers the bytes as written. The
// manifest cannot hash it, for the reason it cannot hash itself.
const SignatureFile = "manifest.sig"

// Attestation is what the signature says about a record. Signer comes from the
// keyring, never from the manifest's own signer field, which is a claim.
type Attestation struct {
	Signed bool
	Key    string
	Signer string
}

// String says it in a line for a person. Unsigned is said as plainly as signed,
// so a record nobody signed never reads as one somebody did.
func (a Attestation) String() string {
	if !a.Signed {
		return "unsigned: no key stands behind this record"
	}
	return fmt.Sprintf("signed by %s (key %s)", a.Signer, a.Key)
}

// Seal signs manifest.json as it is on disk.
func Seal(dir task.Dir, signer signing.Signer) error {
	manifest, err := dir.ReadOut("manifest.json", mostManifest)
	if err != nil {
		return err
	}
	signature, err := signing.Sign(signer, manifest)
	if err != nil {
		return err
	}
	text, err := signature.Encode()
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(dir.OutFile(SignatureFile), text, 0o644)
}

// SealIfKeyed signs with key, and leaves the record unsigned when there is none.
// A directory with no manifest has nothing to sign: a run that died before
// writing one is reported by its own error.
func SealIfKeyed(dir task.Dir, key signing.Signer) error {
	if key == nil {
		return nil
	}
	if _, err := os.Stat(dir.OutFile("manifest.json")); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return Seal(dir, key)
}

// Attest names who signed the record, from the keyring. An unsigned record is
// not an error here: whether one is acceptable is the verifier's to decide.
// A signature that does not hold, or one from a key the keyring does not hold,
// is refused, and the refusal names the file.
func Attest(dir task.Dir, keyring signing.Keyring) (Attestation, error) {
	signature, manifest, found, err := sealed(dir)
	if err != nil || !found {
		return Attestation{}, err
	}
	signer, err := keyring.Signer(signature, manifest)
	if err != nil {
		return Attestation{}, fmt.Errorf("out/%s: %w", SignatureFile, err)
	}
	return Attestation{Signed: true, Key: signature.Key, Signer: signer.Name}, nil
}

// sealComplaints is what Check says about a signature, which needs no keyring:
// whether it still holds for the manifest beside it. An unsigned record draws
// no complaint, because every record made before signing is one.
func sealComplaints(dir task.Dir) []string {
	signature, manifest, found, err := sealed(dir)
	if err != nil {
		return []string{fmt.Sprintf("%s cannot be read: %v", SignatureFile, err)}
	}
	if !found {
		return nil
	}
	if err := signature.Intact(manifest); errors.Is(err, signing.ErrMismatch) {
		return []string{fmt.Sprintf("%s does not match manifest.json", SignatureFile)}
	} else if err != nil {
		return []string{fmt.Sprintf("%s does not hold: %v", SignatureFile, err)}
	}
	return nil
}

// mostSignature is the largest signature file that is read; the agent can leave a file of any size at its name.
const mostSignature = 1 << 20

// sealed reads the signature and the manifest bytes it signs. Found is false
// when there is no signature.
func sealed(dir task.Dir) (signing.Signature, []byte, bool, error) {
	text, err := dir.ReadOut(SignatureFile, mostSignature)
	if errors.Is(err, os.ErrNotExist) {
		return signing.Signature{}, nil, false, nil
	}
	if err != nil {
		return signing.Signature{}, nil, false, err
	}
	signature, err := signing.Decode(SignatureFile, text)
	if err != nil {
		return signing.Signature{}, nil, false, err
	}
	manifest, err := dir.ReadOut("manifest.json", mostManifest)
	return signature, manifest, err == nil, err
}

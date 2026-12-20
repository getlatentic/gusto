package cloud

import (
	"strings"
	"testing"
)

// A mail's header is 7-bit text (RFC 5322); a subject with an organization's name in it is encoded (RFC 2047) when the name has
// a letter beyond ASCII, which OrgName allows.
func TestReview70SubjectWithANonASCIIOrganizationNameIsEncoded(t *testing.T) {
	name, err := OrgName("Café Müller")
	if err != nil {
		t.Fatal(err)
	}
	text, err := message("gusto <no-reply@x.test>", "ada@acme.com", "Confirm your email address for "+name, "body")
	if err != nil {
		t.Fatal(err)
	}
	header, _, _ := strings.Cut(string(text), "\r\n\r\n")
	for _, line := range strings.Split(header, "\r\n") {
		for _, b := range []byte(line) {
			if b > 0x7e {
				t.Fatalf("header line is not 7-bit: %q", line)
			}
		}
	}
}

package cloud

import (
	"net/http"
	"strings"
	"testing"
)

// The words of the privacy notice and the terms are the page's own, tested with the page (web/src/cloud/pages/legal-pages.test.tsx);
// the server names which page it is, says it is not to be listed, and gives the length of a live workspace the terms state.
func TestTheLegalPagesAreNamedNotListedAndGiveTheLengthOfALiveWorkspace(t *testing.T) {
	f := demoFront(t)
	for path, name := range map[string]string{"/privacy": `"Page":"privacy"`, "/terms": `"Page":"terms"`} {
		status, page, _ := f.browser().get2(path)
		if status != http.StatusOK {
			t.Fatalf("%s answered %d", path, status)
		}
		if !strings.Contains(page, name) {
			t.Errorf("%s does not name its page %s", path, name)
		}
		if !strings.Contains(page, `content="noindex,nofollow"`) {
			t.Errorf("%s may be listed", path)
		}
		if !strings.Contains(page, `"DemoLeft":"`) {
			t.Errorf("%s does not give the length of a live workspace", path)
		}
	}
}

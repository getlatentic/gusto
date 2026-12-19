package proxy

import (
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestARecordedCallErrorNeverHoldsTheAddressQueryOrUser(t *testing.T) {
	failed := &url.Error{Op: "Post", URL: "https://user:pw@models.example/v1/chat?key=sk-secret&x=1", Err: errors.New("connection reset by peer")}
	got := callError(failed)
	if strings.Contains(got, "sk-secret") || strings.Contains(got, "pw") || !strings.Contains(got, "models.example/v1/chat") ||
		!strings.Contains(got, "connection reset by peer") {
		t.Errorf("the error recorded as %q", got)
	}
	if got := callError(errors.New("plain")); got != "plain" {
		t.Errorf("a plain error recorded as %q", got)
	}
}

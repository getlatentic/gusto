package proxy

import (
	"errors"
	"net/url"
)

// callError is what went wrong on a call as its record keeps it. A request that failed names the address it went to without its
// query or user, either of which may carry a key.
func callError(err error) string {
	var failed *url.Error
	if !errors.As(err, &failed) {
		return err.Error()
	}
	to, parseErr := url.Parse(failed.URL)
	if parseErr != nil {
		return failed.Op + ": " + failed.Err.Error()
	}
	to.RawQuery, to.User, to.Fragment = "", nil, ""
	return (&url.Error{Op: failed.Op, URL: to.String(), Err: failed.Err}).Error()
}

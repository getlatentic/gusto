package web

import (
	"net/http"
	"strconv"

	"github.com/getlatentic/gusto/internal/usage"
)

// capWords names each cap the proxy can refuse a call under, as a person reads it.
var capWords = map[string]string{
	"job":          "the task's own spending cap",
	"team":         "the team's monthly budget",
	"allowance":    "the person's allowance",
	"person":       "the person's monthly budget",
	"organisation": "the organization's monthly budget",
	"credit":       "the organization's prepaid credit",
}

// statusWords says what a provider's error status usually means for the person who has to act on it.
var statusWords = map[int]string{
	http.StatusBadRequest:            "The provider rejected the request as malformed. The model name or a setting the agent sent may not be one this provider takes.",
	http.StatusUnauthorized:          "The provider did not accept the key. It may be wrong, revoked or expired: check it under Models.",
	http.StatusPaymentRequired:       "The provider wants payment before it answers. The account behind the key may be out of credit.",
	http.StatusForbidden:             "The key is valid but may not use this model. The provider account may need access to it.",
	http.StatusNotFound:              "The provider does not know this model, or the address it was sent to.",
	http.StatusRequestEntityTooLarge: "The request was too large for the provider. The conversation may be longer than the model's context.",
	http.StatusTooManyRequests:       "The provider is limiting how fast this key may call it. Calls succeed again once the rate falls, or with a higher limit.",
	http.StatusInternalServerError:   "The provider failed while answering. This is on the provider's side; a retry usually works.",
	http.StatusBadGateway:            "The provider failed while answering. This is on the provider's side; a retry usually works.",
	http.StatusServiceUnavailable:    "The provider is overloaded or down for now. This is on the provider's side; a retry usually works.",
	http.StatusGatewayTimeout:        "The provider took too long to answer. A smaller request or a retry usually works.",
}

// causeOf says in words why a call did not get its answer, and is empty for a call that did.
func causeOf(row usage.Row) string {
	switch row.Of() {
	case usage.Refused:
		limit, known := capWords[row.Refused]
		if !known {
			limit = "a spending cap (" + row.Refused + ")"
		}
		return "Gusto kept this call from leaving because " + limit + " was reached. Nothing was sent, and nothing was spent."
	case usage.Failed:
		return failureWords(row)
	}
	return ""
}

func failureWords(row usage.Row) string {
	if row.Status == 0 {
		return "The call never got an answer from the provider: the connection failed or was cut before one came back."
	}
	if row.Status < http.StatusBadRequest {
		return "The provider began to answer, but the answer was cut off before it was whole: the stream broke or went quiet too long."
	}
	if words, known := statusWords[row.Status]; known {
		return words
	}
	if row.Status >= http.StatusInternalServerError {
		return "The provider failed while answering, with status " + strconv.Itoa(row.Status) + ". This is on the provider's side."
	}
	return "The provider refused the call with status " + strconv.Itoa(row.Status) + "."
}

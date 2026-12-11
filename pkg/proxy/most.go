package proxy

import (
	"encoding/json"
	"math"

	"github.com/getlatentic/gusto/pkg/spend"
)

const (
	// unboundedOutput is the output of one choice when neither the call, the proxy nor its provider names a limit: the
	// most the longest-writing models allow. It is an estimate.
	unboundedOutput = 131_072
	// toolPromptTokens is the prompt a provider adds to a call that offers tools, which the request does not carry.
	toolPromptTokens = 1_024
)

// reach is what a request says about how much its call can use.
type reach struct {
	// output is the largest output limit the request names, in any wire's field or as a thinking budget, so the field
	// its provider reads is never above it, or 0 when it names none.
	output int64
	// choices is how many answers the call is billed for, each with its own output.
	choices int64
	// unseen is input the call is billed for that its bytes do not show: typed parts, a stored conversation, the
	// prompt that comes with tools.
	unseen int64
}

func reachOf(fields map[string]json.RawMessage, body []byte) reach {
	found := reach{choices: 1, unseen: partsIn(body)}
	for _, name := range outputFields {
		found.output = max(found.output, countIn(fields[name]))
	}
	var thinking struct {
		Budget json.RawMessage `json:"budget_tokens"`
	}
	if json.Unmarshal(fields["thinking"], &thinking) == nil {
		found.output = max(found.output, countIn(thinking.Budget))
	}
	found.choices = max(1, countIn(fields["n"]), countIn(fields["best_of"]))
	if named(fields["previous_response_id"]) || named(fields["conversation"]) {
		found.unseen += referencedTokens
	}
	if named(fields["tools"]) {
		found.unseen += toolPromptTokens
	}
	return found
}

// countIn is a count a field gives, as written or as a number with a fraction or an exponent, rounded up, or 0.
func countIn(raw json.RawMessage) int64 {
	var number float64
	if json.Unmarshal(raw, &number) != nil || number <= 0 || number > math.MaxInt32 {
		return 0
	}
	return int64(math.Ceil(number))
}

func named(raw json.RawMessage) bool {
	return len(raw) > 0 && string(raw) != "null" && string(raw) != `""` && string(raw) != "[]"
}

// most is the most a call can use: every byte of the request as an input token and what its bytes do not show, and for
// each choice the least of the output limits that apply, the call's own, the proxy's and the provider's.
func (q question) most(limits ...int) spend.Usage {
	output := q.reach.output
	for _, limit := range limits {
		if limit > 0 && (output == 0 || int64(limit) < output) {
			output = int64(limit)
		}
	}
	if output == 0 {
		output = unboundedOutput
	}
	return spend.Usage{Input: int64(len(q.body)) + q.reach.unseen, Output: output * q.reach.choices}
}

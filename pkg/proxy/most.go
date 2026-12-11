package proxy

import (
	"encoding/json"
	"math"
	"strconv"

	"github.com/getlatentic/gusto/pkg/spend"
)

const (
	// unboundedOutput is the output of one choice when neither the call nor the proxy names a limit: the most the
	// longest-writing models allow. It is an estimate.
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
	// predicted is output the call may be billed for beside its answers: a prediction the model does not use.
	predicted int64
	// unseen is input the call is billed for that its bytes do not show, and pictures are its pictures.
	unseen   int64
	pictures int64
}

func reachOf(fields map[string]json.RawMessage, body []byte) reach {
	found := partsIn(body)
	reached := reach{unseen: found.tokens, pictures: found.pictures, predicted: int64(len(fields["prediction"]))}
	for _, name := range outputFields {
		reached.output = max(reached.output, countIn(fields[name]))
	}
	var thinking struct {
		Budget json.RawMessage `json:"budget_tokens"`
	}
	if json.Unmarshal(fields["thinking"], &thinking) == nil {
		reached.output = max(reached.output, countIn(thinking.Budget))
	}
	reached.choices = max(1, countIn(fields["n"]), countIn(fields["best_of"]))
	reached.unseen += referencedIn(fields)
	return reached
}

// referencedIn is the input a call names by reference rather than carries: a stored conversation, a stored prompt, the
// tools of an MCP server, and the prompt that comes with any tools.
func referencedIn(fields map[string]json.RawMessage) int64 {
	var tokens int64
	stored := named(fields["previous_response_id"]) || named(fields["conversation"]) || isObject(fields["prompt"])
	if stored {
		tokens += referencedTokens
	}
	if named(fields["mcp_servers"]) {
		tokens += referencedTokens
	}
	if named(fields["tools"]) || named(fields["functions"]) {
		tokens += toolPromptTokens
	}
	return tokens
}

// countIn is a count a field gives, as a number written any way JSON allows or as a string holding one, rounded up,
// or 0.
func countIn(raw json.RawMessage) int64 {
	var number float64
	if json.Unmarshal(raw, &number) != nil {
		var text string
		if json.Unmarshal(raw, &text) != nil {
			return 0
		}
		parsed, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return 0
		}
		number = parsed
	}
	if number <= 0 || number > math.MaxInt32 {
		return 0
	}
	return int64(math.Ceil(number))
}

func named(raw json.RawMessage) bool {
	return len(raw) > 0 && string(raw) != "null" && string(raw) != `""` && string(raw) != "[]"
}

func isObject(raw json.RawMessage) bool { return len(raw) > 0 && raw[0] == '{' }

// ask is the call as the ledger weighs it. Its input is every byte of the request as a token and what its bytes do not
// show; its output is, for each choice, the call's own limit lowered to the proxy's, and any prediction. A provider's
// own limit is not used: the proxy does not hold a call to it, and one address can serve models with larger ones.
func (q question) ask(credential Credential, proxyLimit int) spend.Ask {
	output := q.reach.output
	if proxyLimit > 0 && (output == 0 || int64(proxyLimit) < output) {
		output = int64(proxyLimit)
	}
	if output == 0 {
		output = unboundedOutput
	}
	return spend.Ask{Credential: credential.Name, Model: q.model, Own: credential.Public, Pictures: q.reach.pictures,
		Most: spend.Usage{Input: int64(len(q.body)) + q.reach.unseen, Output: output*q.reach.choices + q.reach.predicted}}
}

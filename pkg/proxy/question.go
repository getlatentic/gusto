package proxy

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/getlatentic/gusto/pkg/spend"
)

// question is a request from a container, read whole before it leaves so the
// ledger can see which model it names and a cap can refuse it before anything
// is spent.
type question struct {
	body  []byte
	model string
	// streamed is a call whose answer comes as a stream, which starts at once however long the model then takes.
	streamed bool
	// output is the most output tokens the call asks for, or 0 when it names no limit.
	output int
}

// askLimit is the largest request the proxy reads. A long conversation sent
// whole is several megabytes; one this size is not a request to a model.
const askLimit = 32 << 20

var errTooLarge = errors.New("that request is larger than a call to a model")

func readQuestion(r *http.Request) (question, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, askLimit+1))
	if err != nil {
		return question{}, err
	}
	if len(body) > askLimit {
		return question{}, errTooLarge
	}
	fields := map[string]json.RawMessage{}
	if json.Unmarshal(body, &fields) != nil {
		// Not a JSON object, such as a GET with no body: it names no model
		// and goes as it came.
		return question{body: body}, nil
	}
	var model string
	_ = json.Unmarshal(fields["model"], &model)
	var streamed bool
	_ = json.Unmarshal(fields["stream"], &streamed)
	return question{body: countable(fields, body), model: model, streamed: streamed, output: outputAsked(fields)}, nil
}

// outputAsked is the least positive limit on output tokens the call names in any of the wires' fields, or 0 for none.
func outputAsked(fields map[string]json.RawMessage) int {
	least := 0
	for _, name := range outputFields {
		var asked int
		if json.Unmarshal(fields[name], &asked) == nil && asked > 0 && (least == 0 || asked < least) {
			least = asked
		}
	}
	return least
}

// countable asks a streamed answer to carry its usage. An OpenAI-compatible
// stream reports usage only when stream_options.include_usage is set, and a
// agent that does not set it would otherwise spend without a count. The
// provider then sends one more event with the usage and no choices, which the
// documented stream format allows for.
//
// Every value is carried over as the bytes it arrived as; only the order of
// the top-level fields can change.
func countable(fields map[string]json.RawMessage, body []byte) []byte {
	var streamed bool
	if json.Unmarshal(fields["stream"], &streamed) != nil || !streamed {
		return body
	}
	options := map[string]json.RawMessage{}
	_ = json.Unmarshal(fields["stream_options"], &options)
	options["include_usage"] = json.RawMessage("true")
	joined, err := json.Marshal(options)
	if err != nil {
		return body
	}
	fields["stream_options"] = joined
	rewritten, err := json.Marshal(fields)
	if err != nil {
		return body
	}
	return rewritten
}

// unboundedOutput is the output a call is taken to be able to use when neither it, the proxy nor its provider names a
// limit. It is a guess, so the operator's limit on output is what makes a cap hold to one call's most.
const unboundedOutput = 32_768

// most is the most a call can use: every byte of the request as an input token, which no tokenizer exceeds, and the least
// of the output limits that apply to it, the call's own, the proxy's and the provider's.
func (q question) most(limits ...int) spend.Usage {
	output := q.output
	for _, limit := range limits {
		if limit > 0 && (output == 0 || limit < output) {
			output = limit
		}
	}
	if output == 0 {
		output = unboundedOutput
	}
	return spend.Usage{Input: int64(len(q.body)), Output: int64(output)}
}

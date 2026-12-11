package proxy

import (
	"bytes"
	"encoding/json"

	"github.com/getlatentic/gusto/pkg/spend"
)

// A call's text costs at most a token a byte, but a picture or a file costs what the provider makes of it, which can be
// far more than the bytes that name or carry it. These are the most each is taken to cost. They are above every
// per-image figure the providers publish, and a file is taken to fill a long context; neither is exact.
const (
	imageTokens = 4_096
	fileTokens  = 200_000
	// unboundedOutput is the output of one choice when neither the call, the proxy nor its provider names a limit.
	unboundedOutput = 32_768
)

// reach is what a request says about how much its call can use.
type reach struct {
	// output is the largest output limit the request names in any wire's field, so the field its provider reads is
	// never above it, or 0 when it names none.
	output int
	// choices is how many answers the call asks for, each with its own output.
	choices int
	images  int
	files   int
}

func reachOf(fields map[string]json.RawMessage, body []byte) reach {
	found := reach{choices: 1}
	for _, name := range outputFields {
		var asked int
		if json.Unmarshal(fields[name], &asked) == nil && asked > found.output {
			found.output = asked
		}
	}
	var choices int
	if json.Unmarshal(fields["n"], &choices) == nil && choices > 1 {
		found.choices = choices
	}
	found.images, found.files = mediaIn(body)
	return found
}

// most is the most a call can use: every byte of the request as an input token, and each picture and file at the most it
// is taken to cost, and for each choice the least of the output limits that apply, the call's own, the proxy's and the
// provider's.
func (q question) most(limits ...int) spend.Usage {
	output := q.reach.output
	for _, limit := range limits {
		if limit > 0 && (output == 0 || limit < output) {
			output = limit
		}
	}
	if output == 0 {
		output = unboundedOutput
	}
	input := int64(len(q.body)) + int64(q.reach.images)*imageTokens + int64(q.reach.files)*fileTokens
	return spend.Usage{Input: input, Output: int64(output) * int64(q.reach.choices)}
}

// Every wire marks a part of a message by its type: image_url and file in chat completions, input_image and input_file
// in responses, image and document in messages.
var (
	imageTypes = map[string]bool{"image_url": true, "input_image": true, "image": true}
	fileTypes  = map[string]bool{"file": true, "input_file": true, "document": true}
)

// mediaIn counts the parts of a request that are pictures and files. A request that names none of their types as a
// JSON string is all text, and is not read again.
func mediaIn(body []byte) (images, files int) {
	if !namesMedia(body) {
		return 0, 0
	}
	var tree any
	if json.Unmarshal(body, &tree) != nil {
		return 0, 0
	}
	count(tree, &images, &files)
	return images, files
}

func namesMedia(body []byte) bool {
	for kind := range imageTypes {
		if bytes.Contains(body, []byte(`"`+kind+`"`)) {
			return true
		}
	}
	for kind := range fileTypes {
		if bytes.Contains(body, []byte(`"`+kind+`"`)) {
			return true
		}
	}
	return false
}

func count(node any, images, files *int) {
	switch value := node.(type) {
	case map[string]any:
		if kind, ok := value["type"].(string); ok {
			*images += boolInt(imageTypes[kind])
			*files += boolInt(fileTypes[kind])
		}
		for key, child := range value {
			// Messages says where a picture or a document comes from by a type of its own, which is not another part.
			if key != "source" {
				count(child, images, files)
			}
		}
	case []any:
		for _, child := range value {
			count(child, images, files)
		}
	}
}

func boolInt(yes bool) int {
	if yes {
		return 1
	}
	return 0
}

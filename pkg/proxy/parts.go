package proxy

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

// A call's text costs at most a token a byte, but some parts of a request cost what the provider makes of them, which can
// be far more than the bytes that name them. Each wire marks such a part by its type: image_url, input_image and image
// are pictures, held at what their model counts for one (spend.Ask.Pictures); file, input_file and document are files;
// item_reference is an earlier item the provider keeps; and a tool the provider defines or runs itself is named by its
// own type. A file, a kept item and a tool that brings results back are taken to fill a long context, and a tool the
// provider defines to cost its definition. Each is an estimate.
var partTokens = []struct {
	prefix string
	tokens int64
}{
	{"file", referencedTokens}, {"input_file", referencedTokens}, {"document", referencedTokens},
	{"item_reference", referencedTokens}, {"mcp", referencedTokens},
	{"web_search", referencedTokens}, {"web_fetch", referencedTokens}, {"code_execution", referencedTokens},
	{"code_interpreter", referencedTokens}, {"computer", builtInToolTokens}, {"bash", builtInToolTokens},
	{"text_editor", builtInToolTokens},
}

var pictureTypes = []string{"image_url", "input_image", "image"}

const (
	// referencedTokens is input a call names but does not carry: a file, a stored conversation, a tool's results.
	referencedTokens  = 200_000
	builtInToolTokens = 2_048
	// longestPart bounds the bytes of a type worth decoding: 64 characters, every one escaped.
	longestPart = 6*64 + 2
)

// parts is what the typed parts of a request add to its bytes: pictures, and tokens of everything else.
type parts struct {
	pictures int64
	tokens   int64
}

func (p *parts) add(kind string) {
	if slices.Contains(pictureTypes, kind) {
		p.pictures++
		return
	}
	for _, part := range partTokens {
		if strings.HasPrefix(kind, part.prefix) {
			p.tokens += part.tokens
			return
		}
	}
}

// partsIn is what the typed parts of a request may cost beyond their bytes. It reads the request once, without
// building it in memory, and decodes only a string that follows a "type" key and is short enough to be a part's type,
// so a letter written as an escape is still read as the letter. A type inside a "source" says where a part comes
// from, not another part, and is passed over.
func partsIn(body []byte) parts {
	scan := partScan{source: -1}
	for at := 0; at < len(body); at++ {
		switch body[at] {
		case '{', '[':
			scan.open()
		case '}', ']':
			scan.close()
		case ',':
			scan.typeNext, scan.sourceNext = false, false
		case '"':
			at = scan.text(body, at)
		}
	}
	return scan.found
}

// partScan is where a reading of a request stands: how deep it is, how deep the source it is in began, and whether
// the key it last read was a type or a source.
type partScan struct {
	found                parts
	depth, source        int
	typeNext, sourceNext bool
}

func (s *partScan) open() {
	s.depth++
	if s.sourceNext && s.source < 0 {
		s.source = s.depth
	}
	s.typeNext, s.sourceNext = false, false
}

// close ends an object or an array, and with it any key whose value was not a string.
func (s *partScan) close() {
	if s.depth == s.source {
		s.source = -1
	}
	s.depth--
	s.typeNext, s.sourceNext = false, false
}

// text reads the string that opens at open, a key or a value, and says where it ends.
func (s *partScan) text(body []byte, open int) int {
	end := closingQuote(body, open)
	quoted := body[open : end+1]
	if colonNext(body, end+1) {
		s.typeNext, s.sourceNext = nameIs(quoted, "type"), nameIs(quoted, "source")
		return end
	}
	if s.typeNext && s.source < 0 && len(quoted) <= longestPart {
		s.found.add(unquoted(quoted))
	}
	s.typeNext, s.sourceNext = false, false
	return end
}

// closingQuote is where the string opened at open ends, or the end of the body.
func closingQuote(body []byte, open int) int {
	for at := open + 1; at < len(body); {
		next := bytes.IndexAny(body[at:], `"\`)
		if next < 0 {
			break
		}
		at += next
		if body[at] == '"' {
			return at
		}
		at += 2
	}
	return len(body) - 1
}

func colonNext(body []byte, from int) bool {
	for ; from < len(body); from++ {
		switch body[from] {
		case ' ', '\t', '\n', '\r':
		case ':':
			return true
		default:
			return false
		}
	}
	return false
}

// nameIs says whether a quoted key is name, escaped or not.
func nameIs(quoted []byte, name string) bool {
	if len(quoted) > 6*len(name)+2 || len(quoted) < 2 {
		return false
	}
	if bytes.IndexByte(quoted, '\\') < 0 {
		return string(quoted[1:len(quoted)-1]) == name
	}
	return unquoted(quoted) == name
}

func unquoted(quoted []byte) string {
	if bytes.IndexByte(quoted, '\\') < 0 && len(quoted) >= 2 {
		return string(quoted[1 : len(quoted)-1])
	}
	var text string
	if json.Unmarshal(quoted, &text) != nil {
		return ""
	}
	return text
}

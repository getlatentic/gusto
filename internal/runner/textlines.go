package runner

import "bytes"

// eachLine calls take with each line of text, its line break and any carriage return cut off. It walks the text rather than
// splitting it, so a file of nothing but line breaks costs no more memory than the file.
func eachLine(text []byte, take func(line []byte)) {
	for len(text) > 0 {
		var line []byte
		line, text, _ = bytes.Cut(text, []byte("\n"))
		take(bytes.TrimSuffix(line, []byte("\r")))
	}
}

// objectNames is each line of text that is a full object name, after trimming spaces.
func objectNames(text []byte) []string {
	var names []string
	eachLine(text, func(line []byte) {
		if name := objectName(string(bytes.TrimSpace(line))); name != "" {
			names = append(names, name)
		}
	})
	return names
}

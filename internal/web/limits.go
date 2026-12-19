package web

import "unicode/utf8"

// The most characters a text sent from a form may hold. The boxes on the pages stop at the same sizes or sooner, so a longer text
// came from elsewhere.
const (
	mostTitle     = 120
	mostSpecialty = 80
	mostPersona   = 20_000
	mostPrompt    = 20_000
	mostBrief     = 100_000
	// mostAgentsStarted is how many agents one person starts from the catalog; each is a folder and a first conversation.
	mostAgentsStarted = 200
)

// within is whether text is at most most characters, counted as the pages count them.
func within(text string, most int) bool { return utf8.RuneCountInString(text) <= most }

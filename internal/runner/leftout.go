package runner

import (
	"path"
	"strings"
)

// mostLeftOutPaths is how many paths of one kind the runner leaves out of git add by name. Git matches every entry of the folder
// against every one, so staging slows with the product of the two; past this, a folder holding many is left out in their place.
const mostLeftOutPaths = 256

// collapsed is the paths with the deepest of them given by their folder instead, a level at a time, until there are at most most.
// ok says that held before the top of the folder, which cannot be left out, was reached.
func collapsed(paths []string, most int) (kept []string, ok bool) {
	for len(paths) > most {
		deepest := 0
		for _, each := range paths {
			deepest = max(deepest, strings.Count(each, "/"))
		}
		if deepest == 0 {
			return paths, false
		}
		paths = upALevel(paths, deepest)
	}
	return paths, true
}

// upALevel is the paths with each as deep as deepest given by its folder, each path once.
func upALevel(paths []string, deepest int) []string {
	seen := map[string]bool{}
	var next []string
	for _, each := range paths {
		if strings.Count(each, "/") == deepest {
			each = path.Dir(each)
		}
		if !seen[each] {
			seen[each] = true
			next = append(next, each)
		}
	}
	return next
}

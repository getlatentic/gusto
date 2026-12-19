package web

import (
	"path"
	"regexp"

	"github.com/getlatentic/gusto/internal/apps"
)

// previewFolder is a folder in the agent's folder, as a preview names it.
var previewFolder = regexp.MustCompile(`^(?:\.|[A-Za-z0-9_][A-Za-z0-9._-]*(?:/[A-Za-z0-9_][A-Za-z0-9._-]*)*)$`)

// previewsOf is the folders among files that hold a page, where an index.html is: the first most of them.
func previewsOf(files []string, most int) []string {
	var folders []string
	seen := map[string]bool{}
	for _, file := range files {
		if len(folders) >= most {
			break
		}
		if path.Base(file) != "index.html" {
			continue
		}
		folder := path.Dir(path.Clean(file))
		if previewFolder.MatchString(folder) && !seen[folder] {
			seen[folder] = true
			folders = append(folders, folder)
		}
	}
	return folders
}

// previewing is what the page says of the agent's apps: one that answers is opened, one that is starting is waited for.
func previewing(found []apps.App) (live []apps.App, starting bool) {
	for _, each := range found {
		switch each.State {
		case apps.Live:
			live = append(live, each)
		case apps.Starting:
			starting = true
		}
	}
	return live, starting
}

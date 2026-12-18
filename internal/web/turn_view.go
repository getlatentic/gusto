package web

import "slices"

// mostListedNames is how many of a turn's changed files a conversation names; the rest are counted, and named on the changes page.
const mostListedNames = 100

// turnPatchView is what a conversation shows of a turn's changes: the first files it changed by name, those of them it deleted, the
// folders among all of them that hold a page, and counts: every file it changed, its lines added and removed, and, when a pull was
// told apart, the files left out as brought and the files the whole difference also shows differently; and how many paths the
// record left out, with UnrecordedAll saying it holds nothing of the folder.
type turnPatchView struct {
	Changed, Deleted, Previews                  []string
	Files, Added, Removed, LeftOut, AlsoBrought int
	Unrecorded                                  int
	UnrecordedAll                               bool
}

// viewOf is copied out of the summary, so a view kept in the cache holds none of the summary's names past its own.
func viewOf(shown patchSummary, left, mixed []string) turnPatchView {
	view := turnPatchView{
		Changed: slices.Clone(shown.Names[:min(len(shown.Names), mostListedNames)]), Previews: previewsOf(slices.DeleteFunc(slices.Clone(shown.Names), func(name string) bool { return slices.Contains(shown.Deleted, name) }), mostListedNames),
		Files: len(shown.Names), Added: shown.Added, Removed: shown.Removed, LeftOut: len(left), AlsoBrought: len(mixed),
	}
	listed := map[string]bool{}
	for _, name := range view.Changed {
		listed[name] = true
	}
	for _, name := range shown.Deleted {
		if listed[name] {
			view.Deleted = append(view.Deleted, name)
		}
	}
	return view
}

// size is about how many bytes the view keeps in memory.
func (v turnPatchView) size() int {
	size := 0
	for _, names := range [][]string{v.Changed, v.Deleted, v.Previews} {
		for _, name := range names {
			size += len(name) + 16
		}
	}
	return size
}

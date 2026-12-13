package runner

import (
	"cmp"
	"io/fs"
	"runtime"
	"slices"
	"strings"
)

// takenForDotGit says whether git refuses to stage a path through an entry of this name, other than .git itself, which it passes
// over: core.protectNTFS, on by default everywhere, takes ".git" and "git~1" followed only by dots and spaces, or by a ":" stream,
// for .git; core.protectHFS, on by default on macOS, takes ".git" with characters HFS+ ignores in it for .git. A link is also refused
// under the names those rules take for .gitmodules. core.protectNTFS also reads a "\\" as a folder's end, so each part of a name
// between them is held to the rules, .git included.
func takenForDotGit(name string, link bool) bool {
	if strings.EqualFold(name, ".git") {
		return false
	}
	if strings.Contains(name, `\`) {
		return slices.ContainsFunc(strings.Split(name, `\`), func(part string) bool {
			return strings.EqualFold(ntfsStem(part), ".git") || takenForDotGit(part, link)
		})
	}
	return takenAsDotGit(name) || link && takenAsGitmodules(name)
}

func takenAsDotGit(name string) bool {
	return ntfsNames(name, ".git") || ntfsShortNames(name, "git~1") || (runtime.GOOS == "darwin" && hfsName(name, ".git"))
}

func takenAsGitmodules(name string) bool {
	return ntfsNames(name, ".gitmodules") || ntfsShortNames(name, "gitmod~", "gi7eba~") || hfsName(name, ".gitmodules")
}

// ntfsNames says whether NTFS takes a name for this one: it is, ignoring case, followed only by dots and spaces up to its end or a
// ":", which names a stream of the file.
func ntfsNames(name, long string) bool {
	return strings.EqualFold(ntfsStem(name), long)
}

// ntfsShortNames says whether NTFS takes a name for a short name: one given whole, or a stem ending in "~" followed by 1 to 4.
func ntfsShortNames(name string, shorts ...string) bool {
	stem := ntfsStem(name)
	for _, short := range shorts {
		if strings.EqualFold(stem, short) {
			return true
		}
		if strings.HasSuffix(short, "~") && len(stem) == len(short)+1 && strings.EqualFold(stem[:len(short)], short) &&
			stem[len(short)] >= '1' && stem[len(short)] <= '4' {
			return true
		}
	}
	return false
}

// ntfsStem is a name as NTFS reads it: up to a ":" stream, or a "\\", without dots and spaces at its end.
func ntfsStem(name string) string {
	if at := strings.IndexAny(name, ":\\"); at >= 0 {
		name = name[:at]
	}
	return strings.TrimRight(name, ". ")
}

// hfsName says whether HFS+ takes a name for another: they are alike, ignoring case and the characters HFS+ ignores.
func hfsName(name, other string) bool {
	var kept strings.Builder
	for _, r := range name {
		if !hfsIgnores(r) {
			kept.WriteRune(r)
		}
	}
	return strings.EqualFold(kept.String(), other)
}

// hfsIgnores says whether HFS+ ignores a character in a name, as git's is_hfs_dotgit lists them.
func hfsIgnores(r rune) bool {
	return (r >= 0x200c && r <= 0x200f) || (r >= 0x202a && r <= 0x202e) || (r >= 0x206a && r <= 0x206f) || r == 0xfeff
}

// withoutRepeats is the paths, each once, in the order first given.
func withoutRepeats(paths []string) []string {
	seen := map[string]bool{}
	return slices.DeleteFunc(paths, func(path string) bool {
		repeat := seen[path]
		seen[path] = true
		return repeat
	})
}

// mostPathLen is how long a path git opens may be, with its last byte: PATH_MAX, and on Windows MAX_PATH, as git for Windows has
// it unless core.longpaths is set. Git passes over what is deeper, warning, and stages the rest.
func mostPathLen() int {
	switch runtime.GOOS {
	case "darwin":
		return 1024
	case "windows":
		return 260
	}
	return 4096
}

// mostReadWhole is the largest .gitignore, .gitattributes or .gitmodules git is let read in a folder it can be kept out of: it reads
// each whole into memory, and none a person writes comes near it. mostReadWholeTop is the largest at the top of the working folder,
// which git cannot be kept out of: one file, read once.
const (
	mostReadWhole    = 4 << 20
	mostReadWholeTop = 128 << 20
)

// tooLargeToRead says whether a file git would read whole is larger than it is let read, at the top or in a folder below it.
func tooLargeToRead(entry fs.DirEntry, top bool) bool {
	info, err := entry.Info()
	if err != nil {
		return true
	}
	if top {
		return info.Size() > mostReadWholeTop
	}
	return info.Size() > mostReadWhole
}

// mostStagedFile is the largest file the runner stages, and mostStagedBytes the most it stages in all. Git hashes and compresses
// every byte it stages, some 200 MB a second, so these keep a snapshot well inside its deadline, whatever size a file claims: a
// sparse file claims far more than it holds.
const (
	mostStagedFile  = 4 << 30
	mostStagedBytes = 16 << 30
	// largeFile is the size from which a file is one fileSizes may leave out, largest first, to bring the total under
	// mostStagedBytes; it keeps mostLargeFiles of them.
	largeFile      = 1 << 20
	mostLargeFiles = 1 << 16
)

// fileSizes is how much the files a scan found hold: the large ones it keeps, and the rest, small, in all.
type fileSizes struct {
	small, large int64
	kept         []sizedFile
}

type sizedFile struct {
	name string
	size int64
}

// add counts a file, and says whether it is to be staged. A small file that would bring the small ones past mostStagedBytes is
// not: no file left out later could make room for it.
func (f *fileSizes) add(name string, size int64) bool {
	switch {
	case size > mostStagedFile:
		return false
	case size >= largeFile && len(f.kept) < mostLargeFiles:
		f.kept = append(f.kept, sizedFile{name, size})
		f.large += size
		return true
	case f.small+size > mostStagedBytes:
		return false
	}
	f.small += size
	return true
}

// overTotal is the large files left out, largest first, to bring what is staged under mostStagedBytes.
func (f *fileSizes) overTotal() []string {
	slices.SortFunc(f.kept, func(a, b sizedFile) int { return cmp.Compare(b.size, a.size) })
	var out []string
	for _, file := range f.kept {
		if f.small+f.large <= mostStagedBytes {
			break
		}
		f.large -= file.size
		out = append(out, file.name)
	}
	return out
}

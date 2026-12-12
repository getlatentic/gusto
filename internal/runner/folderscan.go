package runner

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
)

// gitReads are the files git opens in each folder of a working tree it stages, and waits on if one is a FIFO that never answers.
var gitReads = map[string]bool{".gitignore": true, ".gitattributes": true, ".gitmodules": true}

// folderScan is what one pass over the working folder found before git is let into it: each folder holding a repository of its own,
// and each folder where a file git reads is not a plain file. Git is kept out of both. Paths are relative and slash-separated.
type folderScan struct {
	nested     []string
	unreadable []string
}

var errUnreadableTop = errors.New("a file git reads at the top of the working folder is not a plain file")

// scanFolder reads the working folder's folders, never following a link and opening no file, so nothing the agent left there can
// hold it. It does not go into a nested repository, nor into a folder git could not read.
func scanFolder(ctx context.Context, root string) (folderScan, error) {
	var found folderScan
	err := scanInto(ctx, root, "", &found)
	return found, err
}

func scanInto(ctx context.Context, root, rel string, found *folderScan) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil && rel == "" {
		return err
	}
	if err != nil {
		found.unreadable = append(found.unreadable, rel)
		return nil
	}
	folders, kept, err := sortFolder(rel, entries)
	if err != nil {
		return err
	}
	switch kept {
	case keptNested:
		found.nested = append(found.nested, rel)
		return nil
	case keptUnreadable:
		found.unreadable = append(found.unreadable, rel)
		return nil
	}
	for _, folder := range folders {
		if err := scanInto(ctx, root, folder, found); err != nil {
			return err
		}
	}
	return nil
}

type folderKind int

const (
	plainFolder folderKind = iota
	keptNested
	keptUnreadable
)

// sortFolder says what a folder's entries make it, and the folders in it to scan when it is a plain one.
func sortFolder(rel string, entries []os.DirEntry) ([]string, folderKind, error) {
	var folders []string
	for _, entry := range entries {
		switch kind := entryKind(entry); {
		case kind == keptNested && rel != "":
			return nil, keptNested, nil
		case kind == keptUnreadable && rel == "":
			return nil, plainFolder, errUnreadableTop
		case kind == keptUnreadable:
			return nil, keptUnreadable, nil
		case entry.IsDir() && entry.Name() != ".git":
			folders = append(folders, path.Join(rel, entry.Name()))
		}
	}
	return folders, plainFolder, nil
}

// entryKind is what one entry makes its folder: a repository's own when it is .git, one git could not read when it is a file git
// reads that is not a plain file.
func entryKind(entry os.DirEntry) folderKind {
	switch {
	case entry.Name() == ".git":
		return keptNested
	case gitReads[entry.Name()] && !entry.Type().IsRegular():
		return keptUnreadable
	}
	return plainFolder
}

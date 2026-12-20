package runner

import (
	"io/fs"
	"os"
	"path/filepath"
)

// repoFolder is a repository's folder read through a root: the folder itself, or a folder inside the working folder, named by
// prefix. A link in it may lead anywhere inside the root, as the layout Android's repo tool makes leads from each project's .git
// into a store beside it, and never outside.
type repoFolder struct {
	root   *os.Root
	prefix string
}

func (f repoFolder) path(name string) string {
	if f.prefix == "" {
		return name
	}
	return filepath.Join(f.prefix, name)
}

func (f repoFolder) OpenFile(name string, flag int, perm fs.FileMode) (*os.File, error) {
	return f.root.OpenFile(f.path(name), flag, perm)
}

// openPlain opens a file of the folder to read, without waiting on a pipe.
func (f repoFolder) openPlain(name string) (*os.File, error) {
	return f.OpenFile(name, os.O_RDONLY|openFlags, 0)
}

func (f repoFolder) Lstat(name string) (fs.FileInfo, error) { return f.root.Lstat(f.path(name)) }

func (f repoFolder) Stat(name string) (fs.FileInfo, error) { return f.root.Stat(f.path(name)) }

// FS is the folder as a file system, its names slash-separated from the folder.
func (f repoFolder) FS() fs.FS {
	if f.prefix == "" {
		return f.root.FS()
	}
	sub, err := fs.Sub(f.root.FS(), filepath.ToSlash(f.prefix))
	if err != nil {
		return f.root.FS()
	}
	return sub
}

func (f repoFolder) Name() string { return filepath.Join(f.root.Name(), f.prefix) }

func (f repoFolder) Close() error { return f.root.Close() }

// folderIn is a folder inside root as a repository's folder, through a root of its own on root's folder. The folder is opened as a
// folder first, so a FIFO named in its place is refused, not waited on. It is to be closed.
func folderIn(root *os.Root, name string) (repoFolder, error) {
	checked, err := openFolder(root, name)
	if err != nil {
		return repoFolder{}, err
	}
	checked.Close()
	whole, err := root.OpenRoot(".")
	if err != nil {
		return repoFolder{}, err
	}
	return repoFolder{root: whole, prefix: name}, nil
}

func (f repoFolder) Readlink(name string) (string, error) { return f.root.Readlink(f.path(name)) }

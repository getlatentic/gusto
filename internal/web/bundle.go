package web

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"

	"github.com/getlatentic/gusto/internal/record"
	"github.com/getlatentic/gusto/pkg/task"
)

// bundle hands the whole task back as one archive, so a person can check the run
// on a machine this server has no part in.
func (s *Server) bundle(w http.ResponseWriter, r *http.Request) {
	entry, dir, found := s.find(r)
	if !found {
		http.NotFound(w, r)
		return
	}
	// A task with no manifest has nothing to check, and the refusal has to happen
	// here: once the first byte of an archive is out the status is spent.
	if _, err := record.Read(dir); err != nil {
		http.Error(w, "this task has left no manifest, so there is nothing to verify", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+entry.ID+`.tar.gz"`)
	// A failure part way through has nowhere to go but the stream itself. The
	// gzip trailer is never written, so a short bundle refuses to unpack instead
	// of passing for a whole one. Whoever runs the server still needs to know it
	// happened, because the person downloading only sees a broken archive.
	if err := writeBundle(w, dir, entry.ID); err != nil {
		slog.Error("a bundle stopped part way through", "task", entry.ID, "error", err)
	}
}

// writeBundle writes the task as a gzipped tar under one directory named by the
// task, so unpacking cannot scatter files over whatever directory a person is in.
//
// What goes in is what `gusto verify` reads: job.json, whose hash the manifest
// names and whose check verify re-runs; out/, which it re-hashes; and workspace/,
// which is where the check runs. Measured on a task whose check is a script in its
// own checkout: out/ alone stops verify at "no such file or directory" on
// job.json, out/ with job.json re-hashes the seven files and then reports "the
// check now exits -1, and the manifest says 0" because the check has no directory
// to run in, and the three together give "7 files match, and the check still
// exits 0". Carrying job.json gives nothing away that the manifest does not
// already commit to the hash of. state.json stays behind: it is this server's
// cache of what is on disk, and nothing verify does reads it.
//
// tar rather than zip, for the mode bits. The same bundle with gate.sh no longer
// executable reports "the check now exits -1", so a check that is a script in the
// checkout is only re-runnable while the bit survives, and tar carries it
// wherever the archive is unpacked. tar is also written in one pass, so the
// archive streams without the size being known before the first byte.
func writeBundle(to io.Writer, dir task.Dir, root string) error {
	deflate := gzip.NewWriter(to)
	archive := tar.NewWriter(deflate)
	if err := addFile(archive, dir.Spec(), path.Join(root, "job.json")); err != nil {
		return err
	}
	for _, branch := range []string{"out", "workspace"} {
		if err := addTree(archive, filepath.Join(dir.Path(), branch), path.Join(root, branch), branch == "out"); err != nil {
			return err
		}
	}
	if err := archive.Close(); err != nil {
		return err
	}
	return deflate.Close()
}

// addTree walks one part of the task. A missing path is not an error: a runner
// that was destroyed takes workspace/ with it and leaves out/ behind, and what
// survives is still worth handing over.
func addTree(archive *tar.Writer, from, to string, inOut bool) error {
	return filepath.WalkDir(from, func(here string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		within, err := filepath.Rel(from, here)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		// A file the runner is still writing is not part of the record; only out/ holds them.
		if info.Mode().IsRegular() && inOut && task.IsPart(entry.Name()) {
			return nil
		}
		return add(archive, here, path.Join(to, filepath.ToSlash(within)), info)
	})
}

func addFile(archive *tar.Writer, from, name string) error {
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	return add(archive, from, name, info)
}

// add writes one entry. A symlink in a checkout is carried as a link rather than
// followed, so nothing outside the task is ever read into the archive.
func add(archive *tar.Writer, from, name string, info fs.FileInfo) error {
	link := ""
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(from)
		if err != nil {
			return err
		}
		link = target
	case !info.Mode().IsRegular() && !info.IsDir():
		return nil // a socket or a device is not part of the record
	}
	header, err := tar.FileInfoHeader(info, link)
	if err != nil {
		return err
	}
	header.Name = name
	if info.IsDir() {
		header.Name += "/"
	}
	if err := archive.WriteHeader(header); err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	file, err := os.Open(from)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(archive, file)
	return err
}

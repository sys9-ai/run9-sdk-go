package run9

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// archiveUnchangedRecord is the PAX record with which the gateway marks a
// regular file the manifest already holds: its header comes without content.
const archiveUnchangedRecord = "RUN9.unchanged"

// syncManifestBytes is the largest manifest the gateway takes. A local tree
// with more regular files than fit lists only the first ones, and the gateway
// sends the others whole.
const syncManifestBytes = 32 << 20

// SyncOptions controls FileSystem.Sync.
type SyncOptions struct {
	// Delete also deletes entries under the local directory that the remote
	// directory does not have.
	Delete bool
}

// SyncResult reports what FileSystem.Sync did.
type SyncResult struct {
	// Copied counts the regular files written, and CopiedBytes their bytes.
	Copied      int64
	CopiedBytes int64
	// Unchanged counts the regular files kept because their size and
	// modification time already matched.
	Unchanged int64
	// Deleted counts the entries SyncOptions.Delete removed; removing a
	// directory counts once.
	Deleted int64
	// Skipped names, relative to the local path's parent for a file and to
	// the local directory otherwise, the FIFOs and devices left out.
	Skipped []string
}

// Sync makes localPath on this machine hold what remotePath holds, as
// `rsync -a remotePath/ localPath/` does for a directory: a file becomes
// localPath, and a directory's entries go under localPath, which is made with
// its missing parents. Only regular files whose size or modification time
// differ from the local ones travel, in one archive built next to the data and
// compressed with zstd, so syncing the same path again costs only what
// changed. Files keep their permission bits and modification times, symbolic
// links stay links, hard links between synced names stay linked, and FIFOs and
// devices are left out and reported in SyncResult.Skipped. With
// SyncOptions.Delete, entries under a local directory that remotePath does not
// have are deleted too, once the whole archive arrived.
//
// A local file that changes while Sync runs fails it; syncing again repairs
// it. Sync never writes outside localPath, whatever names the archive holds.
func (fileSystem *FileSystem) Sync(ctx context.Context, remotePath string, localPath string, options SyncOptions) (SyncResult, error) {
	canonicalPath, err := canonicalFilePath(remotePath)
	if err != nil {
		return SyncResult{}, err
	}
	// An unset variable as localPath would otherwise sync, and with Delete
	// prune, the current directory.
	if localPath == "" {
		return SyncResult{}, errors.New("local path is empty")
	}
	// The archive names everything under the path's base name, and "/" as ".".
	base := path.Base(canonicalPath)
	if canonicalPath == "/" {
		base = "."
	}
	localPath = filepath.Clean(localPath)
	held, err := scanSyncTarget(localPath, base)
	if err != nil {
		return SyncResult{}, err
	}
	stream, err := fileSystem.openArchive(ctx, canonicalPath, held.manifest)
	if err != nil {
		return SyncResult{}, err
	}
	defer stream.Close()
	return applySync(stream, base, localPath, held, options.Delete)
}

// syncTarget is what the local path holds before a sync: whether it exists and
// is a directory, the gateway manifest of its regular files, and for a
// directory every entry below it, parents first, which Delete may remove.
type syncTarget struct {
	exists, dir bool
	// manifest has one "SIZE MTIME_NS QUOTED_NAME" line per regular file,
	// named as the archive names it: under base.
	manifest []byte
	// entries are names relative to the local directory.
	entries []string
}

// scanSyncTarget reads what localPath holds, following localPath itself when
// it is a symbolic link to a directory, which the sync writes under, but no
// link below it. A link to a file is described as itself, since the sync
// replaces it rather than writing through it.
func scanSyncTarget(localPath, base string) (syncTarget, error) {
	info, err := os.Stat(localPath)
	if errors.Is(err, fs.ErrNotExist) {
		return syncTarget{manifest: []byte{}}, nil
	} else if err != nil {
		return syncTarget{}, err
	}
	// A non-nil manifest, even an empty one, asks the gateway to compare.
	held := syncTarget{exists: true, dir: info.IsDir(), manifest: []byte{}}
	add := func(name string, info fs.FileInfo) {
		if !info.Mode().IsRegular() {
			return
		}
		line := fmt.Sprintf("%d %d %s\n", info.Size(), info.ModTime().UnixNano(), strconv.Quote(name))
		if len(held.manifest)+len(line) <= syncManifestBytes {
			held.manifest = append(held.manifest, line...)
		}
	}
	if !held.dir {
		if info, err = os.Lstat(localPath); err != nil {
			return syncTarget{}, err
		}
		add(base, info)
		return held, nil
	}
	// os.DirFS opens localPath's own link, where filepath.WalkDir would list a
	// linked directory as the link alone.
	err = fs.WalkDir(os.DirFS(localPath), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		held.entries = append(held.entries, filepath.FromSlash(name))
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		add(base+"/"+name, info)
		return nil
	})
	return held, err
}

// syncApplier applies one archive under root.
type syncApplier struct {
	root *os.Root
	// named is where an archive name goes under root.
	named func(archiveName string) (string, error)
	// seen holds every name the archive listed, and dirs those it listed as
	// directories.
	seen, dirs map[string]bool
	result     SyncResult
}

// applySync makes localPath hold what the archive stream holds, whose first
// entry must be base, or base + "/" for a directory. The stream is a
// fileArchiveReader, which fails a read that ends before tar's end-of-archive
// marker; archive/tar would read a stream cut at an entry boundary as
// complete, so the rest of the stream is read to its end before anything is
// deleted or the sync is reported complete.
func applySync(stream io.Reader, base, localPath string, held syncTarget, deleteMissing bool) (SyncResult, error) {
	archive := tar.NewReader(stream)
	header, err := archive.Next()
	if err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return SyncResult{}, fmt.Errorf("read archive: %w", err)
	}
	isDir := header.Typeflag == tar.TypeDir
	topName := header.Name
	if strings.TrimSuffix(topName, "/") != base {
		return SyncResult{}, fmt.Errorf("archive starts with %q, not %q", topName, base)
	}
	switch {
	case isDir && held.exists && !held.dir:
		return SyncResult{}, fmt.Errorf("%s is a file, but the remote path is a directory", localPath)
	case !isDir && held.dir:
		return SyncResult{}, fmt.Errorf("%s is a directory, but the remote path is a file: name the file it should become", localPath)
	}
	// A directory's entries go under localPath itself; a file is localPath's
	// base name in its parent.
	rootPath, top := filepath.Dir(localPath), filepath.Base(localPath)
	if isDir {
		rootPath, top = localPath, "."
	}
	if err := os.MkdirAll(rootPath, 0o755); err != nil {
		return SyncResult{}, err
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return SyncResult{}, err
	}
	defer root.Close()
	applier := &syncApplier{root: root, seen: map[string]bool{}, dirs: map[string]bool{},
		named: func(archiveName string) (string, error) {
			if archiveName == topName {
				return top, nil
			}
			below, found := strings.CutPrefix(archiveName, topName)
			if !isDir || !found || below == "" {
				return "", fmt.Errorf("archive names %q, which is not under the remote path", archiveName)
			}
			return filepath.FromSlash(strings.TrimSuffix(below, "/")), nil
		}}
	for {
		if err := applier.apply(header, archive); err != nil {
			return SyncResult{}, err
		}
		header, err = archive.Next()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return SyncResult{}, fmt.Errorf("read archive: %w", err)
		}
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		return SyncResult{}, fmt.Errorf("read archive: %w", err)
	}
	if deleteMissing && isDir {
		for _, name := range held.entries {
			// Below a name the archive replaced with a file or link, or below
			// one already deleted, nothing is left to delete.
			if applier.seen[name] || !applier.dirs[filepath.Dir(name)] {
				continue
			}
			if err := root.RemoveAll(name); err != nil {
				return SyncResult{}, err
			}
			applier.result.Deleted++
		}
	}
	return applier.result, nil
}

// apply makes one archive entry's name what the entry describes, replacing
// what is there of another kind or content rather than writing through it, so
// a read-only file or a link is replaced too. A changed regular file's content
// is read whole from content.
func (applier *syncApplier) apply(header *tar.Header, content io.Reader) error {
	name, err := applier.named(header.Name)
	if err != nil {
		return err
	}
	applier.seen[name] = true
	existing, err := applier.root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		existing = nil
	} else if err != nil {
		return err
	}
	exists := existing != nil
	switch header.Typeflag {
	case tar.TypeDir:
		applier.dirs[name] = true
		if exists && existing.IsDir() {
			return nil
		}
		if err := applier.remove(name, existing); err != nil {
			return err
		}
		return applier.root.Mkdir(name, 0o755)
	case tar.TypeReg:
		if header.PAXRecords[archiveUnchangedRecord] == "1" {
			// The gateway matched the manifest, so the file must still be the
			// one scanned; the header keeps its modification time.
			if !exists || !existing.Mode().IsRegular() || !existing.ModTime().Equal(header.ModTime) {
				return fmt.Errorf("%s changed during the sync", name)
			}
			applier.result.Unchanged++
			if existing.Mode().Perm() == fs.FileMode(header.Mode).Perm() {
				return nil
			}
			return applier.root.Chmod(name, fs.FileMode(header.Mode).Perm())
		}
		return applier.write(name, existing, header, content)
	case tar.TypeSymlink:
		if exists && existing.Mode()&fs.ModeSymlink != 0 {
			if target, err := applier.root.Readlink(name); err == nil && target == header.Linkname {
				return nil
			}
		}
		if err := applier.remove(name, existing); err != nil {
			return err
		}
		return applier.root.Symlink(header.Linkname, name)
	case tar.TypeLink:
		first, err := applier.named(header.Linkname)
		if err != nil {
			return err
		}
		firstInfo, err := applier.root.Lstat(first)
		if err != nil {
			return err
		}
		if exists && os.SameFile(existing, firstInfo) {
			return nil
		}
		if err := applier.remove(name, existing); err != nil {
			return err
		}
		return applier.root.Link(first, name)
	}
	applier.result.Skipped = append(applier.result.Skipped, name)
	return nil
}

// write replaces name with a regular file of the entry's content, mode and
// modification time. The new file has another inode, so a process running the
// old one keeps it, and an interrupted write leaves a file whose modification
// time differs, which the next sync copies again.
func (applier *syncApplier) write(name string, existing fs.FileInfo, header *tar.Header, content io.Reader) error {
	if err := applier.remove(name, existing); err != nil {
		return err
	}
	file, err := applier.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(file, content)
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	// The remote permission bits exactly, whatever the umask.
	if err := applier.root.Chmod(name, fs.FileMode(header.Mode).Perm()); err != nil {
		return err
	}
	applier.result.Copied++
	applier.result.CopiedBytes += written
	// The remote modification time keeps make and other builds that compare
	// times right about what is up to date, and lets the next sync skip it.
	return applier.root.Chtimes(name, header.ModTime, header.ModTime)
}

// remove removes what existing describes at name, if anything.
func (applier *syncApplier) remove(name string, existing fs.FileInfo) error {
	switch {
	case existing == nil:
		return nil
	case existing.IsDir():
		return applier.root.RemoveAll(name)
	}
	return applier.root.Remove(name)
}

package run9

import (
	"archive/tar"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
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
// have are deleted too, once the whole archive arrived and verified.
//
// A changed file is written beside its name and renamed over it, and gets its
// remote modification time only once the archive is verified, so a sync that
// fails midway leaves each file with its old or its new content, and the next
// sync copies it again. An entry whose type changed, such as a directory that
// is now a file, is replaced as its entry arrives, as a complete sync would. A
// local file that changes while Sync runs fails it; syncing again repairs it.
// Sync never writes outside localPath, whatever names the archive holds, and
// never changes another name of a hard-linked local file.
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
	// sizes holds each listed file's size by its archive name, so a file the
	// gateway reports unchanged can be checked against what was listed.
	sizes map[string]int64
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
	held := syncTarget{exists: true, dir: info.IsDir(), manifest: []byte{}, sizes: map[string]int64{}}
	add := func(name string, info fs.FileInfo) {
		// A file its owner cannot read is left out, so the gateway sends it
		// whole: a new mode could otherwise only be chmod'ed onto it, which
		// changes every other name of a hard-linked file too.
		if !info.Mode().IsRegular() || info.Mode().Perm()&0o400 == 0 {
			return
		}
		line := fmt.Sprintf("%d %d %s\n", info.Size(), info.ModTime().UnixNano(), strconv.Quote(name))
		if len(held.manifest)+len(line) <= syncManifestBytes {
			held.manifest = append(held.manifest, line...)
			held.sizes[name] = info.Size()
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
	// sizes is syncTarget.sizes.
	sizes map[string]int64
	// seen holds every name the archive listed, and dirs those it listed as
	// directories. folded maps each seen name, folded as foldName does, to it.
	seen, dirs map[string]bool
	folded     map[string]string
	// written holds the files written from the archive and their remote
	// modification times, which are set only once the whole archive is
	// verified: a file keeps a local time until then, so a sync that fails
	// later, such as on a corrupt stream, leaves it for the next sync to copy.
	written []writtenFile
	result  SyncResult
}

// writtenFile is a file written from the archive, as it was once written, and
// its remote modification time.
type writtenFile struct {
	name    string
	info    fs.FileInfo
	modTime time.Time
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
	// last name in its parent.
	rootPath, top := localPath, "."
	if !isDir {
		rootPath, top = splitLocalPath(localPath)
		if top == "." || top == ".." {
			return SyncResult{}, fmt.Errorf("%s names a directory, but the remote path is a file: name the file it should become", localPath)
		}
	}
	if err := os.MkdirAll(rootPath, 0o755); err != nil {
		return SyncResult{}, err
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return SyncResult{}, err
	}
	defer root.Close()
	applier := &syncApplier{root: root, sizes: held.sizes, seen: map[string]bool{}, dirs: map[string]bool{}, folded: map[string]string{},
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
	for _, file := range applier.written {
		// A file edited here since it was written must not take the remote
		// time, which would make the next sync skip it.
		now, err := root.Lstat(file.name)
		if err != nil || !os.SameFile(now, file.info) || now.Size() != file.info.Size() || !now.ModTime().Equal(file.info.ModTime()) {
			return SyncResult{}, fmt.Errorf("%s changed during the sync", file.name)
		}
		if err := root.Chtimes(file.name, file.modTime, file.modTime); err != nil {
			return SyncResult{}, err
		}
	}
	if deleteMissing && isDir {
		for _, name := range held.entries {
			// Below a name the archive replaced with a file or link, or below
			// one already deleted, nothing is left to delete.
			if applier.seen[name] {
				continue
			}
			parent := filepath.Dir(name)
			parentAlias, err := applier.aliasOf(parent)
			if err != nil {
				return SyncResult{}, err
			}
			if parentAlias != "" {
				parent = parentAlias
			}
			alias, err := applier.aliasOf(name)
			if err != nil {
				return SyncResult{}, err
			}
			if alias != "" || !applier.dirs[parent] {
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
	// Two remote names this filesystem holds as one, such as lib and Lib
	// where case is ignored, cannot both be synced: the second would replace
	// the first.
	if other, found := applier.folded[foldName(name)]; found && other != name {
		same, err := applier.sameFile(name, other)
		if err != nil {
			return err
		}
		if same {
			return fmt.Errorf("the remote path has both %s and %s, which this filesystem holds as one name", other, name)
		}
	}
	applier.folded[foldName(name)] = name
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
			size, listed := applier.sizes[header.Name]
			if !exists || !existing.Mode().IsRegular() || !existing.ModTime().Equal(header.ModTime) || !listed || existing.Size() != size {
				return fmt.Errorf("%s changed during the sync", name)
			}
			applier.result.Unchanged++
			if existing.Mode().Perm() == fs.FileMode(header.Mode).Perm() {
				return nil
			}
			return applier.rewriteMode(name, header)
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

// write replaces name with a regular file of the entry's content and mode.
// The content goes to a new file beside name, which then takes name's place,
// so a sync cut midway leaves what name held, and a process running the old
// file keeps it. Its modification time is set once the archive is verified.
func (applier *syncApplier) write(name string, existing fs.FileInfo, header *tar.Header, content io.Reader) error {
	written, err := applier.replace(name, existing, header, content)
	if err != nil {
		return err
	}
	info, err := applier.root.Lstat(name)
	if err != nil {
		return err
	}
	applier.result.Copied++
	applier.result.CopiedBytes += written
	applier.written = append(applier.written, writtenFile{name, info, header.ModTime})
	return nil
}

// rewriteMode gives an unchanged file the entry's mode on a copy of its own
// content: a chmod would also change every other name of a hard-linked file,
// which may lie outside the local path.
func (applier *syncApplier) rewriteMode(name string, header *tar.Header) error {
	file, err := applier.root.Open(name)
	if err != nil {
		return err
	}
	defer file.Close()
	existing, err := applier.root.Lstat(name)
	if err != nil {
		return err
	}
	if _, err := applier.replace(name, existing, header, file); err != nil {
		return err
	}
	return applier.root.Chtimes(name, header.ModTime, header.ModTime)
}

// replace writes content with the entry's permission bits to a new file beside
// name and renames it over name, replacing a directory there too.
func (applier *syncApplier) replace(name string, existing fs.FileInfo, header *tar.Header, content io.Reader) (int64, error) {
	temporary := filepath.Join(filepath.Dir(name), ".run9-sync-"+rand.Text())
	file, err := applier.root.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	written, copyErr := io.Copy(file, content)
	err = errors.Join(copyErr, file.Close())
	if err == nil {
		// The remote permission bits exactly, whatever the umask.
		err = applier.root.Chmod(temporary, fs.FileMode(header.Mode).Perm())
	}
	if err == nil && existing != nil && existing.IsDir() {
		err = applier.root.RemoveAll(name)
	}
	if err == nil {
		err = applier.root.Rename(temporary, name)
	}
	if err != nil {
		_ = applier.root.Remove(temporary)
		return 0, fmt.Errorf("write %s: %w", name, err)
	}
	return written, nil
}

// aliasOf returns the name the archive listed that name, which the archive
// did not list, spells on a filesystem that ignores case or Unicode
// normalization, such as macOS's: deleting name would delete that entry. Two
// hard links are the same file too, but each is its own directory entry. It
// returns "" for no alias, and an error when it cannot tell, since deleting a
// name it could not check might delete a synced entry.
func (applier *syncApplier) aliasOf(name string) (string, error) {
	seen, found := applier.folded[foldName(name)]
	if !found || seen == name {
		return "", nil
	}
	same, err := applier.sameFile(name, seen)
	if err != nil || !same {
		return "", err
	}
	if same, err = applier.sameFile(filepath.Dir(name), filepath.Dir(seen)); err != nil || !same {
		return "", err
	}
	if filepath.Base(name) == filepath.Base(seen) {
		// The same entry of one directory, reached through its aliases.
		return seen, nil
	}
	directory, err := applier.root.Open(filepath.Dir(name))
	if err != nil {
		return "", err
	}
	defer directory.Close()
	names, err := directory.Readdirnames(-1)
	if err != nil {
		return "", err
	}
	if slices.Contains(names, filepath.Base(name)) && slices.Contains(names, filepath.Base(seen)) {
		// Each its own entry: hard links, not aliases.
		return "", nil
	}
	return seen, nil
}

// sameFile reports whether two names under the root are one file; a name
// that does not exist is no file.
func (applier *syncApplier) sameFile(name, other string) (bool, error) {
	nameInfo, err := applier.root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	otherInfo, err := applier.root.Lstat(other)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return os.SameFile(nameInfo, otherInfo), nil
}

// foldName is name in lower case and Unicode normalization form C, so the
// spellings a case- or normalization-insensitive filesystem equates match.
func foldName(name string) string {
	return strings.ToLower(norm.NFC.String(name))
}

// splitLocalPath splits localPath into its parent and last name without
// cleaning it: cleaning "link/../out" would name a sibling of link, where the
// system resolves it beside link's target.
func splitLocalPath(localPath string) (string, string) {
	end := len(localPath)
	for end > 1 && os.IsPathSeparator(localPath[end-1]) {
		end--
	}
	trimmed := localPath[:end]
	cut := strings.LastIndexFunc(trimmed, func(r rune) bool { return r < 0x80 && os.IsPathSeparator(uint8(r)) })
	if cut < 0 {
		return ".", trimmed
	}
	return trimmed[:cut+1], trimmed[cut+1:]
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

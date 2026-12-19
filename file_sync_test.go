package run9

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/stretchr/testify/require"
)

var remoteModified = time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC)

// remoteTree is the archive the gateway sends for a remote "out" directory
// when the local path holds nothing: an executable, a file in a subdirectory,
// a link to that subdirectory, a second name for the executable and a FIFO.
func remoteTree(t *testing.T) []byte {
	t.Helper()
	var stream bytes.Buffer
	archive := tar.NewWriter(&stream)
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "out/", Mode: 0o755}))
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "out/app", Mode: 0o755, Size: 3, ModTime: remoteModified}))
	_, err := archive.Write([]byte("bin"))
	require.NoError(t, err)
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "out/lib/", Mode: 0o755}))
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "out/lib/a.txt", Mode: 0o644, Size: 1, ModTime: remoteModified}))
	_, err = archive.Write([]byte("a"))
	require.NoError(t, err)
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeSymlink, Name: "out/current", Linkname: "lib"}))
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeLink, Name: "out/app-again", Linkname: "out/app"}))
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeFifo, Name: "out/pipe", Mode: 0o644}))
	require.NoError(t, archive.Close())
	return stream.Bytes()
}

// syncInto scans dest as Sync does and applies stream, as the gateway sent it
// for the remote "out", to it.
func syncInto(t *testing.T, stream []byte, dest string, deleteMissing bool) (SyncResult, error) {
	t.Helper()
	held, err := scanSyncTarget(dest, "out")
	require.NoError(t, err)
	return applySync(newFileArchiveReader(io.NopCloser(bytes.NewReader(stream))), "out", dest, held, deleteMissing)
}

func TestSyncMakesAMissingPathHoldTheRemoteDirectory(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "missing", "out")

	result, err := syncInto(t, remoteTree(t), dest, false)

	require.NoError(t, err)
	require.Equal(t, int64(2), result.Copied)
	require.Equal(t, int64(4), result.CopiedBytes)
	app, err := os.Stat(filepath.Join(dest, "app"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o755), app.Mode().Perm())
	require.True(t, app.ModTime().Equal(remoteModified))
	content, err := os.ReadFile(filepath.Join(dest, "lib", "a.txt"))
	require.NoError(t, err)
	require.Equal(t, "a", string(content))
	target, err := os.Readlink(filepath.Join(dest, "current"))
	require.NoError(t, err)
	require.Equal(t, "lib", target)
	again, err := os.Stat(filepath.Join(dest, "app-again"))
	require.NoError(t, err)
	require.True(t, os.SameFile(app, again), "a second name of one file is a hard link here too")
	require.NoFileExists(t, filepath.Join(dest, "pipe"))
	require.Equal(t, []string{"pipe"}, result.Skipped)
}

func TestSyncManifestNamesTargetsRegularFilesAsTheArchiveDoes(t *testing.T) {
	dest := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dest, "lib"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dest, "lib", "a b.txt"), []byte("ab"), 0o644))
	require.NoError(t, os.Chtimes(filepath.Join(dest, "lib", "a b.txt"), remoteModified, remoteModified))
	require.NoError(t, os.Symlink("lib", filepath.Join(dest, "current")))

	held, err := scanSyncTarget(dest, "out")

	require.NoError(t, err)
	require.Equal(t, "2 1795510800000000000 \"out/lib/a b.txt\"\n", string(held.manifest))
	require.Equal(t, []string{"current", "lib", filepath.Join("lib", "a b.txt")}, held.entries)
}

func TestSyncManifestReadsThroughALinkedDirectory(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "real"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "real", "app"), []byte("bin"), 0o644))
	require.NoError(t, os.Chtimes(filepath.Join(dir, "real", "app"), remoteModified, remoteModified))
	require.NoError(t, os.Symlink("real", filepath.Join(dir, "dest")))

	held, err := scanSyncTarget(filepath.Join(dir, "dest"), "out")

	require.NoError(t, err)
	require.Equal(t, "3 1795510800000000000 \"out/app\"\n", string(held.manifest))
	require.Equal(t, []string{"app"}, held.entries)
}

func TestSyncKeepsAnUnchangedFileAndAppliesItsMode(t *testing.T) {
	dest := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dest, "app"), []byte("bin"), 0o644))
	require.NoError(t, os.Chtimes(filepath.Join(dest, "app"), remoteModified, remoteModified))
	var stream bytes.Buffer
	archive := tar.NewWriter(&stream)
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "out/", Mode: 0o755}))
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "out/app", Mode: 0o755, ModTime: remoteModified,
		Format: tar.FormatPAX, PAXRecords: map[string]string{"RUN9.unchanged": "1"}}))
	require.NoError(t, archive.Close())

	result, err := syncInto(t, stream.Bytes(), dest, false)

	require.NoError(t, err)
	require.Equal(t, int64(0), result.Copied)
	require.Equal(t, int64(1), result.Unchanged)
	content, err := os.ReadFile(filepath.Join(dest, "app"))
	require.NoError(t, err)
	require.Equal(t, "bin", string(content))
	app, err := os.Stat(filepath.Join(dest, "app"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o755), app.Mode().Perm())
}

func TestSyncReplacesWhatDiffersWhateverItIs(t *testing.T) {
	dest := t.TempDir()
	// A read-only file of other content, a directory where the remote has a
	// link, and a file where the remote has a directory.
	require.NoError(t, os.WriteFile(filepath.Join(dest, "app"), []byte("old content"), 0o444))
	require.NoError(t, os.MkdirAll(filepath.Join(dest, "current", "stale"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dest, "lib"), []byte("not a directory"), 0o644))

	_, err := syncInto(t, remoteTree(t), dest, false)

	require.NoError(t, err)
	content, err := os.ReadFile(filepath.Join(dest, "app"))
	require.NoError(t, err)
	require.Equal(t, "bin", string(content))
	target, err := os.Readlink(filepath.Join(dest, "current"))
	require.NoError(t, err)
	require.Equal(t, "lib", target)
	require.FileExists(t, filepath.Join(dest, "lib", "a.txt"))
}

func TestSyncDeletesWhatTheRemoteLacksOnlyWithDelete(t *testing.T) {
	dest := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dest, "lib", "old"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dest, "lib", "old", "b.txt"), []byte("b"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dest, "stale.o"), []byte("o"), 0o644))

	_, err := syncInto(t, remoteTree(t), dest, false)
	require.NoError(t, err)
	require.FileExists(t, filepath.Join(dest, "stale.o"))
	require.FileExists(t, filepath.Join(dest, "lib", "old", "b.txt"))

	result, err := syncInto(t, remoteTree(t), dest, true)
	require.NoError(t, err)
	require.Equal(t, int64(2), result.Deleted)
	require.NoFileExists(t, filepath.Join(dest, "stale.o"))
	require.NoDirExists(t, filepath.Join(dest, "lib", "old"))
	require.FileExists(t, filepath.Join(dest, "lib", "a.txt"))
}

func TestSyncMakesThePathTheRemoteFile(t *testing.T) {
	dir := t.TempDir()
	var stream bytes.Buffer
	archive := tar.NewWriter(&stream)
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "out", Mode: 0o755, Size: 3, ModTime: remoteModified}))
	_, err := archive.Write([]byte("bin"))
	require.NoError(t, err)
	require.NoError(t, archive.Close())

	_, err = syncInto(t, stream.Bytes(), filepath.Join(dir, "bin", "app"), false)
	require.NoError(t, err)
	content, err := os.ReadFile(filepath.Join(dir, "bin", "app"))
	require.NoError(t, err)
	require.Equal(t, "bin", string(content))

	_, err = syncInto(t, stream.Bytes(), filepath.Join(dir, "bin"), false)
	require.EqualError(t, err, filepath.Join(dir, "bin")+" is a directory, but the remote path is a file: name the file it should become")
	_, err = syncInto(t, remoteTree(t), filepath.Join(dir, "bin", "app"), false)
	require.EqualError(t, err, filepath.Join(dir, "bin", "app")+" is a file, but the remote path is a directory")
}

func TestSyncFailsAStreamThatEndedEarlyAndDeletesNothing(t *testing.T) {
	dest := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dest, "stale.o"), []byte("o"), 0o644))
	whole := remoteTree(t)
	// Cut where a server that failed after its last entry stopped: before
	// both end-of-archive blocks, and between them.
	atEntryBoundary := whole[:len(whole)-1024]
	betweenEndBlocks := whole[:len(whole)-512]

	_, err := syncInto(t, atEntryBoundary, dest, true)
	require.EqualError(t, err, "read archive: unexpected EOF")
	_, err = syncInto(t, betweenEndBlocks, dest, true)
	require.EqualError(t, err, "read archive: unexpected EOF")
	require.FileExists(t, filepath.Join(dest, "stale.o"))
}

func TestSyncAcceptsAWholeStreamWhoseLastFileEndsInZeros(t *testing.T) {
	var stream bytes.Buffer
	archive := tar.NewWriter(&stream)
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "out/", Mode: 0o755}))
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "out/zeros.bin", Mode: 0o644, Size: 4096}))
	_, err := archive.Write(make([]byte, 4096))
	require.NoError(t, err)
	require.NoError(t, archive.Close())

	_, err = syncInto(t, stream.Bytes(), t.TempDir(), false)

	require.NoError(t, err)
}

func TestSyncFailsAStreamCutAfterAnEntrysPAXRecords(t *testing.T) {
	dest := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dest, "stale.o"), []byte("o"), 0o644))
	var stream bytes.Buffer
	archive := tar.NewWriter(&stream)
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "out/", Mode: 0o755}))
	whole := stream.Len()
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "out/app", Mode: 0o755, ModTime: remoteModified,
		Format: tar.FormatPAX, PAXRecords: map[string]string{"RUN9.unchanged": "1"}}))
	require.NoError(t, archive.Close())
	// The PAX header and its records, without the header they describe.
	cut := stream.Bytes()[:whole+2*512]

	_, err := syncInto(t, cut, dest, true)

	require.EqualError(t, err, "read archive: unexpected EOF")
	require.FileExists(t, filepath.Join(dest, "stale.o"))
}

func TestSyncFailsAnUnchangedFileThatChangedHere(t *testing.T) {
	dest := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dest, "app"), []byte("new"), 0o755))
	var stream bytes.Buffer
	archive := tar.NewWriter(&stream)
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "out/", Mode: 0o755}))
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "out/app", Mode: 0o755, ModTime: remoteModified,
		Format: tar.FormatPAX, PAXRecords: map[string]string{"RUN9.unchanged": "1"}}))
	require.NoError(t, archive.Close())

	_, err := syncInto(t, stream.Bytes(), dest, false)

	require.EqualError(t, err, "app changed during the sync")
}

func TestSyncPostsTheManifestAndReadsAZstdArchive(t *testing.T) {
	dest := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dest, "app"), []byte("old"), 0o755))
	require.NoError(t, os.Chtimes(filepath.Join(dest, "app"), remoteModified, remoteModified))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/access/work/out", r.URL.Path)
		require.Equal(t, "archive=tar", r.URL.RawQuery)
		require.Equal(t, "zstd", r.Header.Get("Accept-Encoding"))
		manifest, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.Equal(t, "3 1795510800000000000 \"out/app\"\n", string(manifest))
		w.Header().Set("Content-Type", "application/x-tar")
		w.Header().Set("Content-Encoding", "zstd")
		encoder, err := zstd.NewWriter(w)
		require.NoError(t, err)
		_, err = encoder.Write(remoteTree(t))
		require.NoError(t, err)
		require.NoError(t, encoder.Close())
	}))
	defer server.Close()
	files, err := OpenFileSystem(context.Background(), fixedFileAccessURL(server.URL+"/access/"))
	require.NoError(t, err)

	result, err := files.Sync(context.Background(), "/work/out", dest, SyncOptions{})

	require.NoError(t, err)
	require.Equal(t, SyncResult{Copied: 2, CopiedBytes: 4, Skipped: []string{"pipe"}}, result)
	content, err := os.ReadFile(filepath.Join(dest, "app"))
	require.NoError(t, err)
	require.Equal(t, "bin", string(content))
}

func TestSyncRefusesAnArchiveOfAnotherPath(t *testing.T) {
	held, err := scanSyncTarget(t.TempDir(), "other")
	require.NoError(t, err)

	_, err = applySync(newFileArchiveReader(io.NopCloser(bytes.NewReader(remoteTree(t)))), "other", t.TempDir(), held, false)

	require.EqualError(t, err, `archive starts with "out/", not "other"`)
}

func TestFileSystemErrorsNeverNameTheAccessURL(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	accessURL := server.URL + "/secret-capability/"
	server.Close()
	files, err := OpenFileSystem(context.Background(), fixedFileAccessURL(accessURL))
	require.NoError(t, err)

	_, err = files.Sync(context.Background(), "/out", t.TempDir(), SyncOptions{})

	require.Error(t, err)
	require.False(t, strings.Contains(err.Error(), "secret-capability"), err.Error())
}

func TestSyncFailsEntriesAfterAnEarlyEndAndDeletesNothing(t *testing.T) {
	dest := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dest, "stale.o"), []byte("o"), 0o644))
	var stream bytes.Buffer
	archive := tar.NewWriter(&stream)
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "out/", Mode: 0o755}))
	require.NoError(t, archive.Close())
	// Two zero blocks, then an entry a reader stopping at them would miss.
	require.NoError(t, tar.NewWriter(&stream).WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "out/stale.o/", Mode: 0o755}))

	_, err := syncInto(t, stream.Bytes(), dest, true)

	require.EqualError(t, err, "read archive: archive has data after its end-of-archive marker: unexpected EOF")
	require.FileExists(t, filepath.Join(dest, "stale.o"))
}

func TestSyncCutMidFileKeepsTheOldFileAndSetsNoRemoteTime(t *testing.T) {
	dest := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dest, "app"), []byte("old"), 0o755))
	whole := remoteTree(t)
	// out/ header, out/app header, then 2 of app's 3 bytes.
	cutInApp := whole[:2*512+2]
	// Everything but the end-of-archive marker: app is whole.
	cutAtEnd := whole[:len(whole)-1024]

	_, err := syncInto(t, cutInApp, dest, false)
	require.Error(t, err)
	content, err := os.ReadFile(filepath.Join(dest, "app"))
	require.NoError(t, err)
	require.Equal(t, "old", string(content))
	entries, err := os.ReadDir(dest)
	require.NoError(t, err)
	require.Len(t, entries, 1, "no temporary file is left")

	_, err = syncInto(t, cutAtEnd, dest, false)
	require.Error(t, err)
	app, err := os.Stat(filepath.Join(dest, "app"))
	require.NoError(t, err)
	require.False(t, app.ModTime().Equal(remoteModified), "an unverified file must not look synced")
}

func TestSyncFailsAnUnchangedFileWhoseSizeChangedHere(t *testing.T) {
	dest := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dest, "app"), []byte("bin"), 0o755))
	require.NoError(t, os.Chtimes(filepath.Join(dest, "app"), remoteModified, remoteModified))
	held, err := scanSyncTarget(dest, "out")
	require.NoError(t, err)
	// Rewritten after the scan with the same modification time.
	require.NoError(t, os.WriteFile(filepath.Join(dest, "app"), []byte("binary"), 0o755))
	require.NoError(t, os.Chtimes(filepath.Join(dest, "app"), remoteModified, remoteModified))
	var stream bytes.Buffer
	archive := tar.NewWriter(&stream)
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "out/", Mode: 0o755}))
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "out/app", Mode: 0o755, ModTime: remoteModified,
		Format: tar.FormatPAX, PAXRecords: map[string]string{"RUN9.unchanged": "1"}}))
	require.NoError(t, archive.Close())

	_, err = applySync(newFileArchiveReader(io.NopCloser(bytes.NewReader(stream.Bytes()))), "out", dest, held, false)

	require.EqualError(t, err, "app changed during the sync")
}

func TestSyncGivesAnUnchangedHardLinkedFileItsModeWithoutChangingTheOtherName(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "dest")
	require.NoError(t, os.Mkdir(dest, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "outside"), []byte("bin"), 0o644))
	require.NoError(t, os.Chtimes(filepath.Join(dir, "outside"), remoteModified, remoteModified))
	require.NoError(t, os.Link(filepath.Join(dir, "outside"), filepath.Join(dest, "app")))
	var stream bytes.Buffer
	archive := tar.NewWriter(&stream)
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "out/", Mode: 0o755}))
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "out/app", Mode: 0o755, ModTime: remoteModified,
		Format: tar.FormatPAX, PAXRecords: map[string]string{"RUN9.unchanged": "1"}}))
	require.NoError(t, archive.Close())

	_, err := syncInto(t, stream.Bytes(), dest, false)

	require.NoError(t, err)
	app, err := os.Stat(filepath.Join(dest, "app"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o755), app.Mode().Perm())
	require.True(t, app.ModTime().Equal(remoteModified))
	outside, err := os.Stat(filepath.Join(dir, "outside"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o644), outside.Mode().Perm())
}

func TestSyncWritesAFileWhereTheSystemResolvesItsParent(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "cache", "build"), 0o755))
	require.NoError(t, os.Symlink(filepath.Join("cache", "build"), filepath.Join(dir, "link")))
	var stream bytes.Buffer
	archive := tar.NewWriter(&stream)
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "out", Mode: 0o644, Size: 3, ModTime: remoteModified}))
	_, err := archive.Write([]byte("bin"))
	require.NoError(t, err)
	require.NoError(t, archive.Close())

	// The system resolves link/.. to cache, not to dir.
	_, err = syncInto(t, stream.Bytes(), dir+"/link/../app", false)

	require.NoError(t, err)
	require.FileExists(t, filepath.Join(dir, "cache", "app"))
	require.NoFileExists(t, filepath.Join(dir, "app"))
}

func TestSyncDeletesAHardLinkThatDiffersFromAKeptNameOnlyInCase(t *testing.T) {
	dest := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dest, "app"), []byte("bin"), 0o755))
	require.NoError(t, os.Chtimes(filepath.Join(dest, "app"), remoteModified, remoteModified))
	err := os.Link(filepath.Join(dest, "app"), filepath.Join(dest, "App"))
	if errors.Is(err, fs.ErrExist) {
		t.Skip("this filesystem ignores case")
	}
	require.NoError(t, err)
	var stream bytes.Buffer
	archive := tar.NewWriter(&stream)
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "out/", Mode: 0o755}))
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "out/app", Mode: 0o755, ModTime: remoteModified,
		Format: tar.FormatPAX, PAXRecords: map[string]string{"RUN9.unchanged": "1"}}))
	require.NoError(t, archive.Close())

	result, err := syncInto(t, stream.Bytes(), dest, true)

	require.NoError(t, err)
	require.Equal(t, int64(1), result.Deleted)
	require.NoFileExists(t, filepath.Join(dest, "App"))
	require.FileExists(t, filepath.Join(dest, "app"))
}

func TestSyncFailsAFileEditedHereBeforeTheArchiveVerified(t *testing.T) {
	dest := t.TempDir()
	held, err := scanSyncTarget(dest, "out")
	require.NoError(t, err)
	// Before the archive's last block is read, app has been written: edit it
	// with the same size, as a local process might. The kernel's clock moves
	// in ticks of a few milliseconds, which an edit within the same tick
	// would not change, so the edit comes a tick later.
	stream := &editBeforeEnd{data: remoteTree(t), edit: func() {
		time.Sleep(20 * time.Millisecond)
		require.NoError(t, os.WriteFile(filepath.Join(dest, "app"), []byte("BIN"), 0o755))
	}}

	_, err = applySync(newFileArchiveReader(io.NopCloser(stream)), "out", dest, held, false)

	require.EqualError(t, err, "app changed during the sync")
	app, err := os.Stat(filepath.Join(dest, "app"))
	require.NoError(t, err)
	require.False(t, app.ModTime().Equal(remoteModified))
}

// editBeforeEnd reads data, calling edit once before its last 512 bytes.
type editBeforeEnd struct {
	data   []byte
	read   int
	edit   func()
	edited bool
}

func (stream *editBeforeEnd) Read(buffer []byte) (int, error) {
	last := len(stream.data) - 512
	if stream.read == last && !stream.edited {
		stream.edit()
		stream.edited = true
	}
	end := last
	if stream.read >= last {
		end = len(stream.data)
	}
	if stream.read == end {
		return 0, io.EOF
	}
	n := copy(buffer, stream.data[stream.read:end])
	stream.read += n
	return n, nil
}

func TestSyncManifestLeavesOutAFileItsOwnerCannotRead(t *testing.T) {
	dest := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dest, "locked"), []byte("bin"), 0o000))
	require.NoError(t, os.WriteFile(filepath.Join(dest, "app"), []byte("bin"), 0o644))
	require.NoError(t, os.Chtimes(filepath.Join(dest, "app"), remoteModified, remoteModified))

	held, err := scanSyncTarget(dest, "out")

	require.NoError(t, err)
	require.Equal(t, "3 1795510800000000000 \"out/app\"\n", string(held.manifest))
}

func TestSyncDeletesAStaleNameHardLinkedToANewLink(t *testing.T) {
	dest := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dest, "a"), []byte("bin"), 0o755))
	require.NoError(t, os.Chtimes(filepath.Join(dest, "a"), remoteModified, remoteModified))
	require.NoError(t, os.Link(filepath.Join(dest, "a"), filepath.Join(dest, "App")))
	var stream bytes.Buffer
	archive := tar.NewWriter(&stream)
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "out/", Mode: 0o755}))
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "out/a", Mode: 0o755, ModTime: remoteModified,
		Format: tar.FormatPAX, PAXRecords: map[string]string{"RUN9.unchanged": "1"}}))
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeLink, Name: "out/app", Linkname: "out/a"}))
	require.NoError(t, archive.Close())

	_, err := syncInto(t, stream.Bytes(), dest, true)

	require.NoError(t, err)
	require.FileExists(t, filepath.Join(dest, "app"))
	if _, err := os.Lstat(filepath.Join(dest, "APP")); err == nil {
		t.Skip("this filesystem ignores case, so App is app")
	}
	require.NoFileExists(t, filepath.Join(dest, "App"))
}

func TestSyncKeepsTwoHardLinksThatDifferOnlyInCase(t *testing.T) {
	dest := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dest, "App"), []byte("bin"), 0o755))
	require.NoError(t, os.Chtimes(filepath.Join(dest, "App"), remoteModified, remoteModified))
	err := os.Link(filepath.Join(dest, "App"), filepath.Join(dest, "app"))
	if errors.Is(err, fs.ErrExist) {
		t.Skip("this filesystem ignores case")
	}
	require.NoError(t, err)
	var stream bytes.Buffer
	archive := tar.NewWriter(&stream)
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "out/", Mode: 0o755}))
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "out/App", Mode: 0o755, ModTime: remoteModified,
		Format: tar.FormatPAX, PAXRecords: map[string]string{"RUN9.unchanged": "1"}}))
	require.NoError(t, archive.WriteHeader(&tar.Header{Typeflag: tar.TypeLink, Name: "out/app", Linkname: "out/App"}))
	require.NoError(t, archive.Close())

	_, err = syncInto(t, stream.Bytes(), dest, true)

	require.NoError(t, err)
	require.FileExists(t, filepath.Join(dest, "App"))
	require.FileExists(t, filepath.Join(dest, "app"))
}

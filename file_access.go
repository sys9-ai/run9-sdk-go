package run9

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/klauspost/compress/zstd"
)

const (
	fileRootHeader = "X-Run9-File-Root"
	fileModeHeader = "X-Run9-File-Mode"
)

// FileType identifies the kind of one filesystem entry.
type FileType string

const (
	// FileTypeFile identifies a regular file.
	FileTypeFile FileType = "file"
	// FileTypeDirectory identifies a directory.
	FileTypeDirectory FileType = "directory"
	// FileTypeSymlink identifies a symbolic link in a directory listing.
	FileTypeSymlink FileType = "symlink"
)

// FileInfo describes one path returned by FileSystem.Stat.
type FileInfo struct {
	Path        string    `json:"path"`
	Type        FileType  `json:"type"`
	Size        int64     `json:"size"`
	ModTime     time.Time `json:"mod_time,omitempty"`
	ETag        string    `json:"etag,omitempty"`
	ContentType string    `json:"content_type,omitempty"`
	// Mode holds the permission bits the guest sees: Perm plus ModeSetuid,
	// ModeSetgid and ModeSticky, never type bits. Zero means unknown: gateways
	// older than this field do not report it, so a mode of 000 also reads as 0.
	// JSON carries it as Unix permission bits, as the gateway does.
	Mode os.FileMode `json:"-"`
}

// FileEntry describes one child returned by FileSystem.ReadDir.
type FileEntry struct {
	Name    string    `json:"name"`
	Type    FileType  `json:"type"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
	ETag    string    `json:"etag,omitempty"`
	// Mode holds the guest permission bits, with the same meaning and JSON
	// encoding as FileInfo.Mode. A symlink reports its own mode, not its target's.
	Mode os.FileMode `json:"-"`
}

// MarshalJSON encodes Mode as Unix permission bits, whose set-ID and sticky
// bits differ from os.FileMode's, so the JSON matches the gateway's.
func (info FileInfo) MarshalJSON() ([]byte, error) {
	type plain FileInfo
	return json.Marshal(struct {
		plain
		UnixMode uint32 `json:"mode,omitempty"`
	}{plain(info), unixFileMode(info.Mode)})
}

// UnmarshalJSON decodes Mode from Unix permission bits.
func (info *FileInfo) UnmarshalJSON(data []byte) error {
	type plain FileInfo
	var wire struct {
		*plain
		UnixMode uint32 `json:"mode"`
	}
	wire.plain = (*plain)(info)
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	info.Mode = fileModeFromUnix(wire.UnixMode)
	return nil
}

// MarshalJSON encodes Mode as Unix permission bits.
func (entry FileEntry) MarshalJSON() ([]byte, error) {
	type plain FileEntry
	return json.Marshal(struct {
		plain
		UnixMode uint32 `json:"mode,omitempty"`
	}{plain(entry), unixFileMode(entry.Mode)})
}

// UnmarshalJSON decodes Mode from Unix permission bits.
func (entry *FileEntry) UnmarshalJSON(data []byte) error {
	type plain FileEntry
	var wire struct {
		*plain
		UnixMode uint32 `json:"mode"`
	}
	wire.plain = (*plain)(entry)
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	entry.Mode = fileModeFromUnix(wire.UnixMode)
	return nil
}

// ReadDirRequest controls one bounded directory page.
type ReadDirRequest struct {
	// Limit is the maximum number of entries. Zero uses the gateway default.
	Limit int
	// Cursor continues a previous page for the same directory and filesystem view.
	Cursor string
}

// ReadDirPage is one name-ordered directory page.
type ReadDirPage struct {
	Entries []FileEntry `json:"entries"`
	Cursor  string      `json:"cursor,omitempty"`
}

// GlobFilesRequest controls one bounded recursive file glob.
type GlobFilesRequest struct {
	// Pattern is a case-sensitive doublestar glob relative to the requested directory.
	Pattern string
	// Limit is the maximum number of matches. Zero uses the gateway default.
	Limit int
	// ExcludeDirectories skips directories with these exact names at any depth.
	ExcludeDirectories []string
	// RankingQuery requests VS Code File Quick Open-style relevance ordering
	// before Limit is applied. Empty keeps lexical ordering.
	RankingQuery string
	// RespectGitIgnore applies hierarchical .gitignore files rooted at the
	// requested directory before matching, ranking, and limiting results.
	RespectGitIgnore bool
}

// FileGlobMatch identifies one regular file relative to the requested directory.
type FileGlobMatch struct {
	Path string `json:"path"`
}

// GlobFilesResult contains ordered matches from one bounded filesystem view.
type GlobFilesResult struct {
	Matches   []FileGlobMatch `json:"matches"`
	Truncated bool            `json:"truncated"`
}

// OpenFileOptions controls one streamed file read.
type OpenFileOptions struct {
	// Range is an optional HTTP byte range, for example "bytes=0-1023".
	// Single and multipart ranges supported by the gateway are accepted.
	Range string
}

// FileReader streams one file response and exposes its metadata.
type FileReader struct {
	body io.ReadCloser
	info FileInfo
}

// Read reads file content from the gateway response.
func (reader *FileReader) Read(data []byte) (int, error) {
	return reader.body.Read(data)
}

// Close releases the underlying HTTP response body.
func (reader *FileReader) Close() error {
	return reader.body.Close()
}

// Info returns metadata from the file response headers.
func (reader *FileReader) Info() FileInfo {
	return reader.info
}

// FileSystem is a reusable read-only Box or Snap filesystem capability.
// It reuses the parent Client's HTTP transport. A capability URL expires;
// the first request rejected as expired resolves a new one through the
// control plane, so a FileSystem stays usable while its credentials are.
// RootedAt copies share that capability.
type FileSystem struct {
	access *fileAccess
	root   string
}

// fileAccess is the capability URL shared by one resolution's FileSystems.
type fileAccess struct {
	http    *http.Client
	resolve func(context.Context) (string, error)
	renewMu sync.Mutex
	baseURL atomic.Pointer[url.URL]
}

// BoxFileSystem resolves one Box filesystem capability.
func (c *Client) BoxFileSystem(ctx context.Context, boxID string) (*FileSystem, error) {
	return resolveFileSystem(ctx, c.http, func(ctx context.Context) (string, error) {
		view, err := c.GetBox(ctx, boxID)
		return view.FileAccessURL, err
	})
}

// SnapFileSystem resolves a Snap's read-only filesystem capability. A detached
// Snap reads its immutable view; a Volume reads only its own contents. The
// original root Attached Snap retains the owning Box's composed view.
func (c *Client) SnapFileSystem(ctx context.Context, snapID string) (*FileSystem, error) {
	return resolveFileSystem(ctx, c.http, func(ctx context.Context) (string, error) {
		view, err := c.GetSnap(ctx, snapID)
		return view.FileAccessURL, err
	})
}

// OpenFileSystem opens the read-only filesystem behind a Box's or Snap's file
// access URL, for a caller that holds such a URL but no Run9 credentials,
// such as a service that hands its users one Box's files. resolve returns a
// current URL; it is called now, and again whenever the gateway reports the
// URL expired. The URL reads files without credentials, so no error names it.
//
// A URL from [Client.CreateBoxFileAccessURL] already fixes the root, so RootedAt
// a directory of its FileSystem fails every read.
func OpenFileSystem(ctx context.Context, resolve func(context.Context) (string, error)) (*FileSystem, error) {
	return resolveFileSystem(ctx, &http.Client{}, resolve)
}

func resolveFileSystem(ctx context.Context, client *http.Client, resolve func(context.Context) (string, error)) (*FileSystem, error) {
	access := &fileAccess{http: client, resolve: resolve}
	if _, err := access.renew(ctx, nil); err != nil {
		return nil, err
	}
	return &FileSystem{access: access, root: "/"}, nil
}

// renew replaces expired with a freshly resolved URL. Concurrent requests that
// saw the same expired URL share one resolution.
func (access *fileAccess) renew(ctx context.Context, expired *url.URL) (*url.URL, error) {
	access.renewMu.Lock()
	defer access.renewMu.Unlock()
	if current := access.baseURL.Load(); current != expired {
		return current, nil
	}
	accessURL, err := access.resolve(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(accessURL) == "" {
		return nil, errors.New("file access is unavailable for this resource")
	}
	parsed, err := url.Parse(accessURL)
	if err != nil {
		// url.Parse's error quotes the URL, which reads the whole Box.
		return nil, errors.New("file access URL is invalid")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, errors.New("file access URL must use HTTP or HTTPS")
	}
	if parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("invalid file access URL")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/"
	access.baseURL.Store(parsed)
	return parsed, nil
}

// RootedAt returns a filesystem whose "/" is rooted at root inside the Box or
// Snap. The gateway also resolves symlinks inside that root.
func (fileSystem *FileSystem) RootedAt(root string) (*FileSystem, error) {
	if fileSystem == nil || fileSystem.access == nil {
		return nil, errors.New("file system is not initialized")
	}
	canonicalRoot, err := canonicalFilePath(root)
	if err != nil {
		return nil, fmt.Errorf("file system root: %w", err)
	}
	return &FileSystem{access: fileSystem.access, root: canonicalRoot}, nil
}

// Open starts a streamed read of one regular file.
func (fileSystem *FileSystem) Open(ctx context.Context, filePath string, options OpenFileOptions) (*FileReader, error) {
	byteRange := strings.TrimSpace(options.Range)
	if byteRange != "" && !strings.HasPrefix(byteRange, "bytes=") {
		return nil, errors.New("file range must start with bytes=")
	}
	response, canonicalPath, err := fileSystem.send(ctx, http.MethodGet, filePath, nil, rangeHeader(byteRange), nil)
	if err != nil {
		return nil, err
	}
	return &FileReader{body: response.Body, info: fileInfoFromResponse(canonicalPath, response)}, nil
}

// OpenArchive streams archivePath and everything below it as one tar archive,
// built next to the data in a single request. A file becomes one entry named
// by its base name; a directory becomes "<base>/" followed by its descendants,
// and "/" becomes "./" followed by its contents. A symbolic link named by
// archivePath is followed; links below it stay links. Entries keep their type,
// including hard links between names in the archive, FIFOs and devices, and
// the mode, owner and modification time the guest sees. Sockets are omitted.
// The gateway compresses the stream with zstd when it has a compressor free,
// and the reader decompresses it.
//
// Reading a stopped Box does not start it. The archive is complete only when a
// read returns io.EOF: a stream that ends before tar's end-of-archive marker,
// however it was cut, fails with io.ErrUnexpectedEOF, so a short archive never
// reads as complete. Close releases the response.
func (fileSystem *FileSystem) OpenArchive(ctx context.Context, archivePath string) (io.ReadCloser, error) {
	return fileSystem.openArchive(ctx, archivePath, nil)
}

// openArchive opens archivePath's archive. A non-nil manifest is POSTed: one
// "SIZE MTIME_NS QUOTED_NAME" line per regular file the caller holds, named as
// the archive names it, each of which the gateway sends as a header without
// content marked with archiveUnchangedRecord when it still matches.
func (fileSystem *FileSystem) openArchive(ctx context.Context, archivePath string, manifest []byte) (io.ReadCloser, error) {
	method := http.MethodGet
	if manifest != nil {
		method = http.MethodPost
	}
	response, _, err := fileSystem.send(ctx, method, archivePath, url.Values{"archive": []string{"tar"}},
		http.Header{"Accept-Encoding": {"zstd"}}, manifest)
	if err != nil {
		return nil, err
	}
	// A gateway that predates archives ignores the parameter and serves the
	// file itself.
	if mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type")); err != nil || mediaType != "application/x-tar" {
		_ = response.Body.Close()
		return nil, fmt.Errorf("file gateway answered the archive request with %q, not a tar archive", response.Header.Get("Content-Type"))
	}
	body := response.Body
	if response.Header.Get("Content-Encoding") == "zstd" {
		decoder, err := zstd.NewReader(response.Body)
		if err != nil {
			_ = response.Body.Close()
			return nil, err
		}
		body = zstdBody{decoder, response.Body}
	}
	return newFileArchiveReader(body), nil
}

// zstdBody is a response body read through its zstd decoder.
type zstdBody struct {
	*zstd.Decoder
	body io.Closer
}

// Close closes the body before the decoder, so a decoder worker blocked
// reading a stalled response returns and the decoder's Close cannot hang.
func (body zstdBody) Close() error {
	err := body.body.Close()
	body.Decoder.Close()
	return err
}

// Stat loads metadata for one file or directory without reading its content.
func (fileSystem *FileSystem) Stat(ctx context.Context, filePath string) (FileInfo, error) {
	response, canonicalPath, err := fileSystem.send(ctx, http.MethodHead, filePath, nil, nil, nil)
	if err != nil {
		return FileInfo{}, err
	}
	defer response.Body.Close()
	return fileInfoFromResponse(canonicalPath, response), nil
}

// ReadDir loads one bounded, name-ordered directory page.
func (fileSystem *FileSystem) ReadDir(ctx context.Context, directoryPath string, request ReadDirRequest) (ReadDirPage, error) {
	if request.Limit < 0 || request.Limit > 1000 {
		return ReadDirPage{}, errors.New("file list limit must be between 1 and 1000, or zero for the default")
	}
	query := url.Values{"list": []string{"1"}}
	if request.Limit != 0 {
		query.Set("limit", strconv.Itoa(request.Limit))
	}
	if cursor := strings.TrimSpace(request.Cursor); cursor != "" {
		query.Set("cursor", cursor)
	}
	response, _, err := fileSystem.send(ctx, http.MethodGet, directoryPath, query, nil, nil)
	if err != nil {
		return ReadDirPage{}, err
	}
	defer response.Body.Close()
	var page ReadDirPage
	if err := json.NewDecoder(response.Body).Decode(&page); err != nil {
		return ReadDirPage{}, fmt.Errorf("decode file list: %w", err)
	}
	if page.Entries == nil {
		page.Entries = []FileEntry{}
	}
	return page, nil
}

// GlobFiles matches regular files in one server-side operation. Pattern uses
// doublestar glob syntax and is relative to directoryPath. Results are
// case-sensitive. Results are lexical unless RankingQuery requests relevance
// ordering. Symlinks are not returned or followed.
// Truncated reports additional matches or a scan stopped by safety bounds.
func (fileSystem *FileSystem) GlobFiles(ctx context.Context, directoryPath string, request GlobFilesRequest) (GlobFilesResult, error) {
	if request.Pattern == "" {
		return GlobFilesResult{}, errors.New("file glob pattern is required")
	}
	if len(request.Pattern) > 256 {
		return GlobFilesResult{}, errors.New("file glob pattern must be at most 256 bytes")
	}
	if strings.HasPrefix(request.Pattern, "/") {
		return GlobFilesResult{}, errors.New("file glob pattern must be relative to the requested directory")
	}
	if hasGlobBraceAlternative(request.Pattern) {
		return GlobFilesResult{}, errors.New("file glob brace alternatives are not supported")
	}
	if request.Limit < 0 || request.Limit > 200 {
		return GlobFilesResult{}, errors.New("file glob limit must be between 1 and 200, or zero for the default")
	}
	if len(request.RankingQuery) > 256 {
		return GlobFilesResult{}, errors.New("file glob ranking query must be at most 256 bytes")
	}
	if len(request.ExcludeDirectories) > 32 {
		return GlobFilesResult{}, errors.New("file glob accepts at most 32 excluded directory names")
	}
	query := url.Values{"glob": []string{request.Pattern}}
	if request.Limit != 0 {
		query.Set("limit", strconv.Itoa(request.Limit))
	}
	if request.RankingQuery != "" {
		query.Set("ranking_query", request.RankingQuery)
	}
	if request.RespectGitIgnore {
		query.Set("respect_gitignore", "1")
	}
	for _, name := range request.ExcludeDirectories {
		if name == "" || name == "." || name == ".." || len(name) > 255 || strings.ContainsAny(name, "/\\\x00") {
			return GlobFilesResult{}, errors.New("excluded directory names must be single path components")
		}
		query.Add("exclude_dir", name)
	}
	response, _, err := fileSystem.send(ctx, http.MethodGet, directoryPath, query, nil, nil)
	if err != nil {
		return GlobFilesResult{}, err
	}
	defer response.Body.Close()
	var result GlobFilesResult
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return GlobFilesResult{}, fmt.Errorf("decode file glob: %w", err)
	}
	if result.Matches == nil {
		result.Matches = []FileGlobMatch{}
	}
	return result, nil
}

func hasGlobBraceAlternative(pattern string) bool {
	inCharacterClass := false
	for index := 0; index < len(pattern); index++ {
		if pattern[index] == '\\' {
			index++
			continue
		}
		if pattern[index] == '[' && !inCharacterClass {
			inCharacterClass = true
			continue
		}
		if pattern[index] == ']' && inCharacterClass {
			inCharacterClass = false
			continue
		}
		if pattern[index] == '{' && !inCharacterClass {
			return true
		}
	}
	return false
}

// send performs one read and returns a successful response with the canonical
// path. An expired capability URL is renewed once and the read replayed.
// send makes one gateway request, and once more with a renewed URL when the
// gateway reports the URL expired. body, when not nil, is sent again then.
func (fileSystem *FileSystem) send(ctx context.Context, method string, filePath string, query url.Values, header http.Header, body []byte) (*http.Response, string, error) {
	if fileSystem == nil || fileSystem.access == nil {
		return nil, "", errors.New("file system is not initialized")
	}
	canonicalPath, err := canonicalFilePath(filePath)
	if err != nil {
		return nil, "", err
	}
	baseURL := fileSystem.access.baseURL.Load()
	response, err := fileSystem.sendTo(ctx, baseURL, method, canonicalPath, query, header, body)
	if err != nil {
		return nil, "", err
	}
	if response.StatusCode == http.StatusGone {
		_ = response.Body.Close()
		baseURL, err = fileSystem.access.renew(ctx, baseURL)
		if err != nil {
			return nil, "", err
		}
		response, err = fileSystem.sendTo(ctx, baseURL, method, canonicalPath, query, header, body)
		if err != nil {
			return nil, "", err
		}
	}
	if response.StatusCode >= http.StatusBadRequest {
		return nil, "", responseError(response)
	}
	return response, canonicalPath, nil
}

func (fileSystem *FileSystem) sendTo(ctx context.Context, baseURL *url.URL, method string, canonicalPath string, query url.Values, header http.Header, body []byte) (*http.Response, error) {
	var content io.Reader
	if body != nil {
		content = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, fileRequestURL(baseURL, canonicalPath, query), content)
	if err != nil {
		return nil, err
	}
	for name, values := range header {
		request.Header[name] = values
	}
	request.Header.Set(fileRootHeader, fileSystem.root)
	response, err := fileSystem.access.http.Do(request)
	// The URL is a credential that reads the whole Box or Snap; a transport
	// error would otherwise print it.
	var requestErr *url.Error
	if errors.As(err, &requestErr) {
		return nil, fmt.Errorf("file gateway %s: %w", method, requestErr.Err)
	}
	return response, err
}

// rangeHeader is the header asking for byteRange, or none for the whole file.
func rangeHeader(byteRange string) http.Header {
	if byteRange == "" {
		return nil
	}
	return http.Header{"Range": {byteRange}}
}

func fileRequestURL(baseURL *url.URL, canonicalPath string, query url.Values) string {
	target := *baseURL
	target.Path = strings.TrimRight(target.Path, "/") + canonicalPath
	target.RawPath = ""
	target.RawQuery = query.Encode()
	return target.String()
}

func canonicalFilePath(value string) (string, error) {
	if value == "" || value == "/" {
		return "/", nil
	}
	if strings.IndexByte(value, 0) >= 0 || strings.Contains(value, "\\") {
		return "", errors.New("file path contains an invalid character")
	}
	segments := strings.Split(strings.Trim(value, "/"), "/")
	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." {
			return "", errors.New("file path must be canonical")
		}
	}
	return path.Clean("/" + strings.Join(segments, "/")), nil
}

func fileInfoFromResponse(filePath string, response *http.Response) FileInfo {
	size := response.ContentLength
	if size < 0 {
		size = 0
	}
	modTime, _ := http.ParseTime(response.Header.Get("Last-Modified"))
	mode, _ := strconv.ParseUint(response.Header.Get(fileModeHeader), 8, 32)
	return FileInfo{
		Path:        filePath,
		Type:        FileType(response.Header.Get("X-Run9-File-Type")),
		Size:        size,
		ModTime:     modTime,
		ETag:        response.Header.Get("ETag"),
		ContentType: response.Header.Get("Content-Type"),
		Mode:        fileModeFromUnix(uint32(mode)),
	}
}

// fileModeFromUnix converts Unix permission bits, including setuid, setgid
// and sticky, to os.FileMode so os.Chmod applies them unchanged.
func fileModeFromUnix(bits uint32) os.FileMode {
	mode := os.FileMode(bits & 0o777)
	if bits&0o4000 != 0 {
		mode |= os.ModeSetuid
	}
	if bits&0o2000 != 0 {
		mode |= os.ModeSetgid
	}
	if bits&0o1000 != 0 {
		mode |= os.ModeSticky
	}
	return mode
}

// unixFileMode is the inverse of fileModeFromUnix.
func unixFileMode(mode os.FileMode) uint32 {
	bits := uint32(mode.Perm())
	if mode&os.ModeSetuid != 0 {
		bits |= 0o4000
	}
	if mode&os.ModeSetgid != 0 {
		bits |= 0o2000
	}
	if mode&os.ModeSticky != 0 {
		bits |= 0o1000
	}
	return bits
}

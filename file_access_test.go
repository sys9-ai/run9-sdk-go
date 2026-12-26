package run9

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBoxFileSystemResolvesOnceAndStreamsFiles(t *testing.T) {
	var boxLookups atomic.Int64
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/projects/default/workspace/boxes/box-a":
			boxLookups.Add(1)
			require.Equal(t, "ak-1", basicAuthUser(r))
			writeJSONResponse(t, w, http.StatusOK, BoxView{BoxID: "box-a", FileAccessURL: server.URL + "/file-token/"})
		case "/file-token/work/one.txt":
			require.Empty(t, r.Header.Get("Authorization"))
			require.Equal(t, "bytes=1-2", r.Header.Get("Range"))
			w.Header().Set("X-Run9-File-Type", "file")
			w.Header().Set("ETag", `"one"`)
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte("ne"))
		case "/file-token/work/two.txt":
			w.Header().Set("X-Run9-File-Type", "file")
			_, _ = w.Write([]byte("two"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(server.URL, Credentials{AK: "ak-1", SK: "sk-1"})
	require.NoError(t, err)
	files, err := client.WithProject("default").BoxFileSystem(context.Background(), "box-a")
	require.NoError(t, err)

	one, err := files.Open(context.Background(), "/work/one.txt", OpenFileOptions{Range: "bytes=1-2"})
	require.NoError(t, err)
	require.Equal(t, FileTypeFile, one.Info().Type)
	require.Equal(t, `"one"`, one.Info().ETag)
	data, err := io.ReadAll(one)
	require.NoError(t, err)
	require.NoError(t, one.Close())
	require.Equal(t, "ne", string(data))

	two, err := files.Open(context.Background(), "work/two.txt", OpenFileOptions{})
	require.NoError(t, err)
	data, err = io.ReadAll(two)
	require.NoError(t, err)
	require.NoError(t, two.Close())
	require.Equal(t, "two", string(data))
	require.Equal(t, int64(1), boxLookups.Load())
}

func TestBoxFileSystemRenewsExpiredURLOnce(t *testing.T) {
	var boxLookups atomic.Int64
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/projects/default/workspace/boxes/box-a":
			lookup := boxLookups.Add(1)
			writeJSONResponse(t, w, http.StatusOK, BoxView{BoxID: "box-a", FileAccessURL: server.URL + "/file-token-" + strconv.FormatInt(lookup, 10) + "/"})
		case "/file-token-1/work/one.txt":
			http.Error(w, "file access URL expired", http.StatusGone)
		case "/file-token-2/work/one.txt":
			require.Equal(t, "/workspace", r.Header.Get(fileRootHeader))
			_, _ = w.Write([]byte("one"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(server.URL, Credentials{AK: "ak-1", SK: "sk-1"})
	require.NoError(t, err)
	files, err := client.WithProject("default").BoxFileSystem(context.Background(), "box-a")
	require.NoError(t, err)
	workspace, err := files.RootedAt("/workspace")
	require.NoError(t, err)

	reader, err := workspace.Open(context.Background(), "/work/one.txt", OpenFileOptions{})
	require.NoError(t, err)
	data, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.NoError(t, reader.Close())
	require.Equal(t, "one", string(data))
	require.Equal(t, int64(2), boxLookups.Load())

	// The parent FileSystem shares the renewed URL.
	_, err = files.Open(context.Background(), "/work/missing.txt", OpenFileOptions{})
	require.ErrorContains(t, err, "404")
	require.Equal(t, int64(2), boxLookups.Load())
}

func TestCreateBoxFileAccessURLSendsItsLimits(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/projects/default/workspace/boxes/box-a/file-access-urls", r.URL.Path)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.JSONEq(t, `{"folder":"/home/dev","deny":[".ssh",".config/gh"]}`, string(body))
		writeJSONResponse(t, w, http.StatusCreated, map[string]string{"file_access_url": "https://files.test/signed/"})
	}))
	defer server.Close()

	accessURL, err := newProjectTestClient(t, server.URL, "default").CreateBoxFileAccessURL(t.Context(), "box-a", BoxFileAccessRequest{Folder: "/home/dev", Deny: []string{".ssh", ".config/gh"}})
	require.NoError(t, err)
	require.Equal(t, "https://files.test/signed/", accessURL)
}

func TestFileSystemReportsURLThatStaysExpired(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "file access URL expired", http.StatusGone)
	}))
	defer server.Close()

	files, err := resolveFileSystem(context.Background(), server.Client(), fixedFileAccessURL(server.URL+"/access/"))
	require.NoError(t, err)
	_, err = files.Stat(context.Background(), "/work")
	var apiErr *Error
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, http.StatusGone, apiErr.StatusCode)
}

func TestFileSystemOpenArchiveStreamsOneTarRequest(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/access/work/out", r.URL.Path)
		require.Equal(t, "archive=tar", r.URL.RawQuery)
		require.Equal(t, "/workspace", r.Header.Get(fileRootHeader))
		w.Header().Set("Content-Type", "application/x-tar")
		_, _ = w.Write(testTarArchive(t))
	}))
	defer server.Close()
	files, err := resolveFileSystem(context.Background(), server.Client(), fixedFileAccessURL(server.URL+"/access/"))
	require.NoError(t, err)
	files, err = files.RootedAt("/workspace")
	require.NoError(t, err)

	archive, err := files.OpenArchive(context.Background(), "/work/out")
	require.NoError(t, err)
	data, err := io.ReadAll(archive)
	require.NoError(t, err)
	require.NoError(t, archive.Close())
	require.Equal(t, testTarArchive(t), data)

	_, err = files.OpenArchive(context.Background(), "../out")
	require.EqualError(t, err, "file path must be canonical")
}

func TestFileSystemOpenArchiveReportsMissingPathAndAbortedStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/access/missing" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/access/plain" {
			_, _ = w.Write([]byte("a file, as a gateway without archives serves it"))
			return
		}
		w.Header().Set("Content-Type", "application/x-tar")
		_, _ = w.Write([]byte("partial"))
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}))
	defer server.Close()
	files, err := resolveFileSystem(context.Background(), server.Client(), fixedFileAccessURL(server.URL+"/access/"))
	require.NoError(t, err)

	_, err = files.OpenArchive(context.Background(), "/missing")
	var apiErr *Error
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, http.StatusNotFound, apiErr.StatusCode)

	_, err = files.OpenArchive(context.Background(), "/plain")
	require.EqualError(t, err, `file gateway answered the archive request with "text/plain; charset=utf-8", not a tar archive`)

	archive, err := files.OpenArchive(context.Background(), "/out")
	require.NoError(t, err)
	defer archive.Close()
	_, err = io.ReadAll(archive)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
}

func TestSnapFileSystemStatAndReadDir(t *testing.T) {
	modified := time.Date(2026, 7, 20, 12, 0, 0, 0, time.UTC)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/projects/default/workspace/snaps/snap-a":
			writeJSONResponse(t, w, http.StatusOK, SnapView{SnapID: "snap-a", Attached: true, AttachedBoxID: "box-a", MountPath: "/state", FileAccessURL: server.URL + "/snap-token/"})
		case "/snap-token/work/site/index.html":
			require.Equal(t, http.MethodHead, r.Method)
			w.Header().Set("X-Run9-File-Type", "file")
			w.Header().Set("Content-Length", "42")
			w.Header().Set("Last-Modified", modified.Format(http.TimeFormat))
			w.Header().Set("ETag", `"index"`)
		case "/snap-token/work/site":
			require.Equal(t, "1", r.URL.Query().Get("list"))
			require.Equal(t, "25", r.URL.Query().Get("limit"))
			require.Equal(t, "next-a", r.URL.Query().Get("cursor"))
			writeJSONResponse(t, w, http.StatusOK, ReadDirPage{
				Entries: []FileEntry{{Name: "index.html", Type: FileTypeFile, Size: 42, ModTime: modified, ETag: `"index"`}},
				Cursor:  "next-b",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(server.URL, Credentials{AK: "ak-1", SK: "sk-1"})
	require.NoError(t, err)
	files, err := client.WithProject("default").SnapFileSystem(context.Background(), "snap-a")
	require.NoError(t, err)

	info, err := files.Stat(context.Background(), "/work/site/index.html")
	require.NoError(t, err)
	require.Equal(t, FileInfo{Path: "/work/site/index.html", Type: FileTypeFile, Size: 42, ModTime: modified, ETag: `"index"`}, info)

	page, err := files.ReadDir(context.Background(), "/work/site", ReadDirRequest{Limit: 25, Cursor: "next-a"})
	require.NoError(t, err)
	require.Len(t, page.Entries, 1)
	require.Equal(t, "index.html", page.Entries[0].Name)
	require.Equal(t, "next-b", page.Cursor)
}

func TestFileSystemReportsGuestMode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/access/bin":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"entries":[` +
				`{"name":"setuid","type":"file","size":1,"mod_time":"2026-07-20T12:00:00Z","mode":2541},` +
				`{"name":"plain","type":"file","size":1,"mod_time":"2026-07-20T12:00:00Z","mode":420},` +
				`{"name":"older-gateway","type":"file","size":1,"mod_time":"2026-07-20T12:00:00Z"}]}`))
		case "/access/bin/tool":
			w.Header().Set(fileModeHeader, "0755")
			_, _ = w.Write([]byte("tool"))
		case "/access/tmp":
			w.Header().Set(fileModeHeader, "1777")
		case "/access/older-gateway":
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	files, err := resolveFileSystem(context.Background(), server.Client(), fixedFileAccessURL(server.URL+"/access/"))
	require.NoError(t, err)

	page, err := files.ReadDir(context.Background(), "/bin", ReadDirRequest{})
	require.NoError(t, err)
	require.Len(t, page.Entries, 3)
	require.Equal(t, os.ModeSetuid|0o755, page.Entries[0].Mode)
	require.Equal(t, os.FileMode(0o644), page.Entries[1].Mode)
	require.Equal(t, os.FileMode(0), page.Entries[2].Mode)

	tool, err := files.Open(context.Background(), "/bin/tool", OpenFileOptions{})
	require.NoError(t, err)
	require.NoError(t, tool.Close())
	require.Equal(t, os.FileMode(0o755), tool.Info().Mode)
	tmp, err := files.Stat(context.Background(), "/tmp")
	require.NoError(t, err)
	require.Equal(t, os.ModeSticky|0o777, tmp.Mode)
	older, err := files.Stat(context.Background(), "/older-gateway")
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0), older.Mode)
}

func TestFileModeJSONUsesUnixBits(t *testing.T) {
	modified := time.Date(2026, 7, 20, 12, 0, 0, 0, time.UTC)
	// 2541 is 04755 and 1023 is 01777, as the gateway sends them.
	entry := FileEntry{Name: "tool", Type: FileTypeFile, Size: 4, ModTime: modified, Mode: os.ModeSetuid | 0o755}
	encoded, err := json.Marshal(entry)
	require.NoError(t, err)
	require.JSONEq(t, `{"name":"tool","type":"file","size":4,"mod_time":"2026-07-20T12:00:00Z","mode":2541}`, string(encoded))
	var decodedEntry FileEntry
	require.NoError(t, json.Unmarshal(encoded, &decodedEntry))
	require.Equal(t, entry, decodedEntry)

	info := FileInfo{Path: "/tmp", Type: FileTypeDirectory, ModTime: modified, Mode: os.ModeSticky | 0o777}
	encoded, err = json.Marshal(info)
	require.NoError(t, err)
	require.JSONEq(t, `{"path":"/tmp","type":"directory","size":0,"mod_time":"2026-07-20T12:00:00Z","mode":1023}`, string(encoded))
	var decodedInfo FileInfo
	require.NoError(t, json.Unmarshal(encoded, &decodedInfo))
	require.Equal(t, info, decodedInfo)

	encoded, err = json.Marshal(FileEntry{Name: "older-gateway", Type: FileTypeFile, ModTime: modified})
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "mode", "an unknown mode is omitted")
}

func TestFileSystemGlobFilesUsesOneBoundedServerRequest(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/access/work", r.URL.Path)
		require.Equal(t, "**/*srch*", r.URL.Query().Get("glob"))
		require.Equal(t, "25", r.URL.Query().Get("limit"))
		require.Equal(t, "srch", r.URL.Query().Get("ranking_query"))
		require.Equal(t, []string{".git", "node_modules"}, r.URL.Query()["exclude_dir"])
		require.Equal(t, "1", r.URL.Query().Get("respect_gitignore"))
		require.Equal(t, "/workspace", r.Header.Get(fileRootHeader))
		writeJSONResponse(t, w, http.StatusOK, GlobFilesResult{
			Matches:   []FileGlobMatch{{Path: "src/search.go"}},
			Truncated: true,
		})
	}))
	defer server.Close()

	files, err := resolveFileSystem(context.Background(), server.Client(), fixedFileAccessURL(server.URL+"/access/"))
	require.NoError(t, err)
	files, err = files.RootedAt("/workspace")
	require.NoError(t, err)
	result, err := files.GlobFiles(context.Background(), "/work", GlobFilesRequest{
		Pattern:            "**/*srch*",
		Limit:              25,
		ExcludeDirectories: []string{".git", "node_modules"},
		RankingQuery:       "srch",
		RespectGitIgnore:   true,
	})
	require.NoError(t, err)
	require.Equal(t, []FileGlobMatch{{Path: "src/search.go"}}, result.Matches)
	require.True(t, result.Truncated)
	require.Equal(t, int64(1), requests.Load())
}

func TestFileSystemGlobFilesAllowsEscapedLiteralBrace(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Contains(t, []string{`\{foo\}.go`, `[{]foo[}].go`}, r.URL.Query().Get("glob"))
		writeJSONResponse(t, w, http.StatusOK, GlobFilesResult{
			Matches: []FileGlobMatch{{Path: "{foo}.go"}},
		})
	}))
	defer server.Close()

	files, err := resolveFileSystem(context.Background(), server.Client(), fixedFileAccessURL(server.URL+"/access/"))
	require.NoError(t, err)
	result, err := files.GlobFiles(context.Background(), "/", GlobFilesRequest{Pattern: `\{foo\}.go`})
	require.NoError(t, err)
	require.Equal(t, []FileGlobMatch{{Path: "{foo}.go"}}, result.Matches)
	result, err = files.GlobFiles(context.Background(), "/", GlobFilesRequest{Pattern: `[{]foo[}].go`})
	require.NoError(t, err)
	require.Equal(t, []FileGlobMatch{{Path: "{foo}.go"}}, result.Matches)
}

func TestFileSystemRejectsInvalidPathsAndRanges(t *testing.T) {
	files, err := resolveFileSystem(context.Background(), http.DefaultClient, fixedFileAccessURL("https://static.run.sys9.ai/file-token/"))
	require.NoError(t, err)

	_, err = files.Open(context.Background(), "../secret", OpenFileOptions{})
	require.EqualError(t, err, "file path must be canonical")
	_, err = files.Open(context.Background(), "/work/file", OpenFileOptions{Range: "0-10"})
	require.EqualError(t, err, "file range must start with bytes=")
	_, err = files.ReadDir(context.Background(), "/", ReadDirRequest{Limit: 1001})
	require.EqualError(t, err, "file list limit must be between 1 and 1000, or zero for the default")
	_, err = files.GlobFiles(context.Background(), "/", GlobFilesRequest{})
	require.EqualError(t, err, "file glob pattern is required")
	_, err = files.GlobFiles(context.Background(), "/", GlobFilesRequest{Pattern: "/**/*.go"})
	require.EqualError(t, err, "file glob pattern must be relative to the requested directory")
	_, err = files.GlobFiles(context.Background(), "/", GlobFilesRequest{Pattern: "{src,lib}/**/*.go"})
	require.EqualError(t, err, "file glob brace alternatives are not supported")
	_, err = files.GlobFiles(context.Background(), "/", GlobFilesRequest{Pattern: "**/*.go", Limit: 201})
	require.EqualError(t, err, "file glob limit must be between 1 and 200, or zero for the default")
	_, err = files.GlobFiles(context.Background(), "/", GlobFilesRequest{Pattern: "**/*.go", RankingQuery: strings.Repeat("a", 257)})
	require.EqualError(t, err, "file glob ranking query must be at most 256 bytes")
	_, err = files.GlobFiles(context.Background(), "/", GlobFilesRequest{Pattern: "**/*.go", ExcludeDirectories: []string{"src/generated"}})
	require.EqualError(t, err, "excluded directory names must be single path components")

	canonicalPath, err := canonicalFilePath("/work/ leading and trailing ")
	require.NoError(t, err)
	require.Equal(t, "/work/ leading and trailing ", canonicalPath)
	targetURL := fileRequestURL(files.access.baseURL.Load(), canonicalPath, nil)
	require.Equal(t, "https://static.run.sys9.ai/file-token/work/%20leading%20and%20trailing%20", targetURL)
}

func TestFileSystemRootedAtBindsEveryRequestToOneRoot(t *testing.T) {
	var roots []string
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		roots = append(roots, request.Header.Get(fileRootHeader))
		switch request.Method {
		case http.MethodHead:
			response.Header().Set("X-Run9-File-Type", "file")
		default:
			if request.URL.Query().Has("glob") {
				_ = json.NewEncoder(response).Encode(GlobFilesResult{Matches: []FileGlobMatch{}})
				return
			}
			if request.URL.Query().Get("list") == "1" {
				_ = json.NewEncoder(response).Encode(ReadDirPage{Entries: []FileEntry{}})
				return
			}
			_, _ = response.Write([]byte("content"))
		}
	}))
	defer server.Close()

	files, err := resolveFileSystem(context.Background(), server.Client(), fixedFileAccessURL(server.URL+"/access/"))
	require.NoError(t, err)
	workspace, err := files.RootedAt("/workspace")
	require.NoError(t, err)

	reader, err := workspace.Open(context.Background(), "/README.md", OpenFileOptions{})
	require.NoError(t, err)
	require.NoError(t, reader.Close())
	_, err = workspace.Stat(context.Background(), "/README.md")
	require.NoError(t, err)
	_, err = workspace.ReadDir(context.Background(), "/", ReadDirRequest{})
	require.NoError(t, err)
	_, err = workspace.GlobFiles(context.Background(), "/", GlobFilesRequest{Pattern: "**/*"})
	require.NoError(t, err)

	require.Equal(t, []string{"/workspace", "/workspace", "/workspace", "/workspace"}, roots)
}

func TestFileSystemRootedAtRejectsInvalidRootAndKeepsOriginalRoot(t *testing.T) {
	files, err := resolveFileSystem(context.Background(), http.DefaultClient, fixedFileAccessURL("https://static.run.sys9.ai/file-token/"))
	require.NoError(t, err)

	_, err = files.RootedAt("/workspace/../etc")
	require.EqualError(t, err, "file system root: file path must be canonical")

	workspace, err := files.RootedAt("/workspace")
	require.NoError(t, err)
	require.Equal(t, "/", files.root)
	require.Equal(t, "/workspace", workspace.root)
}

func fixedFileAccessURL(accessURL string) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return accessURL, nil }
}

func basicAuthUser(request *http.Request) string {
	username, _, _ := request.BasicAuth()
	return username
}

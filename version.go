package run9

import (
	"net/http"
	"runtime/debug"
	"sync"
)

const modulePath = "github.com/sys9-ai/run9-sdk-go"

// userAgent names this SDK and its version. Run9 records it with the API key
// that was used, so its operators can see which old versions are still in use
// before they change what those depend on.
var userAgent = sync.OnceValue(func() string {
	version := "devel"
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dependency := range info.Deps {
			if dependency.Path == modulePath {
				version = dependency.Version
			}
		}
	}
	return "run9-sdk-go/" + version
})

// versionTransport sends userAgent with every request.
type versionTransport struct {
	next http.RoundTripper
}

// RoundTrip implements http.RoundTripper.
func (t versionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("User-Agent", userAgent())
	return t.next.RoundTrip(req)
}

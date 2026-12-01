package controller

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

// A console page load sends its auth refresh from index.html, and its first
// data needs the access token that refresh returns: one more round trip to the
// server, about 170 ms from the mainland. The refresh can name those GET
// requests in its body; the server serves them with the new access token as
// if the browser had sent them, and returns their bodies with the token.
const (
	bootPrefetchMaxURLs   = 10
	bootPrefetchBodyLimit = 4 << 10
	// A prefetch that takes longer is left out; the console sends it itself.
	bootPrefetchWait = 300 * time.Millisecond
)

// bootPrefetchPaths are the routes a refresh may serve: the first data of the
// overview, the keys page, the wallet, the usage logs, the sidebar's balance and
// the console header. Each is a read of the signed-in user's own data, or of
// what any signed-in user may read, that the returned access token could make
// itself.
var bootPrefetchPaths = []string{
	"/api/data/self",
	"/api/log/self",
	"/api/log/self/stat",
	"/api/token/",
	"/api/perf-metrics/summary",
	"/api/subscription/self",
	"/api/subscription/self/plan-gate",
	"/api/subscription/plans",
	"/api/user/topup/info",
	"/api/affiliate/self",
	"/api/uptime/status",
	"/api/feedback/self/unread",
	"/api/notice",
}

type bootPrefetchResponse struct {
	Status int               `json:"status"`
	Data   common.RawMessage `json:"data"`
}

// readBootPrefetchURLs returns the allowed URLs a refresh body names. A body
// that is absent or malformed asks for nothing; it never fails the refresh.
func readBootPrefetchURLs(c *gin.Context) []string {
	if c.Request.Body == nil {
		return nil
	}
	var body struct {
		Prefetch []string `json:"prefetch"`
	}
	if err := common.DecodeJson(io.LimitReader(c.Request.Body, bootPrefetchBodyLimit), &body); err != nil {
		return nil
	}
	urls := make([]string, 0, min(len(body.Prefetch), bootPrefetchMaxURLs))
	for _, raw := range body.Prefetch {
		if len(urls) == bootPrefetchMaxURLs {
			break
		}
		target, err := url.Parse(raw)
		if err != nil || target.Scheme != "" || target.Host != "" || target.User != nil ||
			target.Fragment != "" || target.RawPath != "" || !slices.Contains(bootPrefetchPaths, target.Path) {
			continue
		}
		if !slices.Contains(urls, raw) {
			urls = append(urls, raw)
		}
	}
	return urls
}

// serveBootPrefetch runs each URL through handler as a GET from the same
// client, authenticated by accessToken, and returns the successful JSON
// responses that finish within bootPrefetchWait, keyed by URL. A prefetch still
// running then finishes on its own; it must not touch c, which gin reuses once
// the refresh returns.
func serveBootPrefetch(c *gin.Context, handler http.Handler, accessToken string, urls []string) map[string]bootPrefetchResponse {
	ctx, host, remoteAddr := c.Request.Context(), c.Request.Host, c.Request.RemoteAddr
	header := c.Request.Header.Clone()
	// The refresh cookie and the refresh's own body stay with the refresh.
	for _, name := range []string{"Cookie", "Content-Type", "Content-Length", "Accept-Encoding"} {
		header.Del(name)
	}
	header.Set("Authorization", "Bearer "+accessToken)

	var mu sync.Mutex
	results := make(map[string]bootPrefetchResponse, len(urls))
	closed := false
	var wg sync.WaitGroup
	for _, target := range urls {
		wg.Go(func() {
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
			if err != nil {
				return
			}
			request.Host = host
			request.RemoteAddr = remoteAddr
			request.Header = header.Clone()
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusOK ||
				!strings.HasPrefix(recorder.Header().Get("Content-Type"), "application/json") {
				return
			}
			var data common.RawMessage
			if common.Unmarshal(recorder.Body.Bytes(), &data) != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			if !closed {
				results[target] = bootPrefetchResponse{Status: http.StatusOK, Data: data}
			}
		})
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	timer := time.NewTimer(bootPrefetchWait)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	}
	mu.Lock()
	defer mu.Unlock()
	closed = true
	return results
}

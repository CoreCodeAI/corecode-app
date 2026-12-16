package service

import (
	"net/http"
	"net/http/httptrace"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const upstreamHTTPKey = "upstream_http"

// Offsets start at Client.Do. A transport can retry internally or answer
// before finishing the upload, so absent events stay absent from the log.
type upstreamHTTPTime struct {
	Calls        int    `json:"calls"`
	PreviousUS   int64  `json:"previous_us,omitempty"`
	ConnectionUS *int64 `json:"connection_us,omitempty"`
	Reused       *bool  `json:"reused,omitempty"`
	WrittenUS    *int64 `json:"written_us,omitempty"`
	FirstByteUS  *int64 `json:"first_byte_us,omitempty"`
	ElapsedUS    int64  `json:"elapsed_us"`
}

// DoUpstreamHTTP records the most recent HTTP exchange and the accumulated
// time in earlier calls. Streaming the response body happens after this point.
func DoUpstreamHTTP(c *gin.Context, client *http.Client, req *http.Request) (*http.Response, error) {
	timing := upstreamHTTPTime{Calls: 1}
	if value, ok := c.Get(upstreamHTTPKey); ok {
		previous := value.(upstreamHTTPTime)
		timing.Calls += previous.Calls
		timing.PreviousUS = previous.PreviousUS + previous.ElapsedUS
	}
	// Trace callbacks may outlive Do. They never retain the pooled Gin
	// context or mutate a previously published snapshot.
	var mu sync.Mutex
	start := time.Now()
	trace := &httptrace.ClientTrace{
		GotConn: func(conn httptrace.GotConnInfo) {
			mu.Lock()
			defer mu.Unlock()
			elapsed := time.Since(start).Microseconds()
			timing.ConnectionUS = &elapsed
			reused := conn.Reused
			timing.Reused = &reused
			timing.WrittenUS = nil
			timing.FirstByteUS = nil
		},
		WroteRequest: func(w httptrace.WroteRequestInfo) {
			if w.Err != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			elapsed := time.Since(start).Microseconds()
			timing.WrittenUS = &elapsed
		},
		GotFirstResponseByte: func() {
			mu.Lock()
			defer mu.Unlock()
			elapsed := time.Since(start).Microseconds()
			timing.FirstByteUS = &elapsed
		},
	}
	resp, err := client.Do(req.WithContext(httptrace.WithClientTrace(req.Context(), trace)))
	mu.Lock()
	timing.ElapsedUS = time.Since(start).Microseconds()
	snapshot := timing
	mu.Unlock()
	c.Set(upstreamHTTPKey, snapshot)
	return resp, err
}

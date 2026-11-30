package controller

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type pelicanEnvelope struct {
	Success bool        `json:"success"`
	Message string      `json:"message"`
	Data    pelicanData `json:"data"`
}

func pelicanTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/api/pelican", GetPelican)
	router.GET("/api/pelican/runs/:slug/:file", GetPelicanRun)
	return router
}

// getPelicanResponse runs one GET and returns its recorder.
func getPelicanResponse(t *testing.T, router *gin.Engine, path string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	return recorder
}

func getPelicanData(t *testing.T, router *gin.Engine) pelicanEnvelope {
	t.Helper()
	recorder := getPelicanResponse(t, router, "/api/pelican")
	require.Equal(t, http.StatusOK, recorder.Code)
	var envelope pelicanEnvelope
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &envelope))
	return envelope
}

// usePelicanDir stores raw files under a fresh PELICAN_DIR.
func usePelicanDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PELICAN_DIR", dir)
	for name, body := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
	}
	return dir
}

func TestGetPelicanReturnsEmptyGroupsWithoutData(t *testing.T) {
	usePelicanDir(t, nil)
	envelope := getPelicanData(t, pelicanTestRouter())

	require.True(t, envelope.Success)
	assert.Empty(t, envelope.Message)
	assert.NotNil(t, envelope.Data.Groups, "groups is a list, not null")
	assert.Empty(t, envelope.Data.Groups)
}

func TestGetPelicanReturnsEmptyGroupsWhenTheDirIsMissing(t *testing.T) {
	t.Setenv("PELICAN_DIR", filepath.Join(t.TempDir(), "not-mounted"))
	envelope := getPelicanData(t, pelicanTestRouter())

	require.True(t, envelope.Success)
	assert.NotNil(t, envelope.Data.Groups)
	assert.Empty(t, envelope.Data.Groups)
}

func TestGetPelicanPassesDataThrough(t *testing.T) {
	const data = `{"updated":1796103000,"interval":1800,"groups":[
		{"slug":"gpt","name":"GPT","model":"gpt-6.2-sol","runs":[
			{"at":1796101200,"model":"gpt-6.2-sol","ok":true,"out":3200,"reasoning":0,"s":92.9,"ttft":1.25,"finish":"stop","file":"20261130T082000Z.html","bytes":4210,"error":null},
			{"at":1796103000,"ok":false,"out":32000,"reasoning":null,"s":410.5,"ttft":null,"finish":"length","file":null,"bytes":null,"error":"cut off at the output limit"}
		]},
		{"slug":"fuli","name":"GPT 福利","model":"gpt-6.1-sol","runs":[]}
	]}`
	usePelicanDir(t, map[string]string{"data.json": data})
	var expected pelicanData
	require.NoError(t, common.Unmarshal([]byte(data), &expected))

	envelope := getPelicanData(t, pelicanTestRouter())

	require.True(t, envelope.Success)
	assert.Equal(t, expected, envelope.Data)
}

func TestGetPelicanReportsMalformedData(t *testing.T) {
	usePelicanDir(t, map[string]string{"data.json": `{"groups":[`})
	envelope := getPelicanData(t, pelicanTestRouter())

	assert.False(t, envelope.Success)
	assert.Equal(t, "pelican data is malformed", envelope.Message)
	assert.Empty(t, envelope.Data.Groups)
}

func TestGetPelicanRunServesTextUnderASandbox(t *testing.T) {
	const answer = `<html><body><script>alert(document.domain)</script><svg/></body></html>`
	usePelicanDir(t, map[string]string{
		"runs/gpt/20261130T083000Z.html": answer,
	})

	recorder := getPelicanResponse(t, pelicanTestRouter(), "/api/pelican/runs/gpt/20261130T083000Z.html")

	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, answer, recorder.Body.String())
	assert.Equal(t, "text/plain; charset=utf-8", recorder.Header().Get("Content-Type"))
	assert.Equal(t, "nosniff", recorder.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "sandbox", recorder.Header().Get("Content-Security-Policy"))
}

func TestGetPelicanRunRejectsInvalidPaths(t *testing.T) {
	usePelicanDir(t, map[string]string{
		"data.json":                      `{"groups":[]}`,
		"runs/gpt/20261130T083000Z.html": "<svg/>",
	})
	router := pelicanTestRouter()

	for _, test := range []struct {
		name string
		path string
	}{
		{name: "traversal slug", path: "/api/pelican/runs/../data.json"},
		{name: "encoded traversal", path: "/api/pelican/runs/gpt/..%2Fdata.json"},
		{name: "encoded data file", path: "/api/pelican/runs/gpt/%2E%2E%2Fdata.json"},
		{name: "nested file", path: "/api/pelican/runs/gpt/sub/20261130T083000Z.html"},
		{name: "uppercase slug", path: "/api/pelican/runs/GPT/20261130T083000Z.html"},
		{name: "unknown file name", path: "/api/pelican/runs/gpt/data.json"},
		{name: "lowercase timestamp", path: "/api/pelican/runs/gpt/20261130t083000Z.html"},
		{name: "extra suffix", path: "/api/pelican/runs/gpt/20261130T083000Z.html.bak"},
	} {
		t.Run(test.name, func(t *testing.T) {
			recorder := getPelicanResponse(t, router, test.path)
			assert.Equal(t, http.StatusNotFound, recorder.Code)
			assert.NotContains(t, recorder.Body.String(), "groups")
		})
	}
}

func TestGetPelicanRunRejectsNamesOutsideTheContract(t *testing.T) {
	usePelicanDir(t, map[string]string{
		"runs/gpt/20261130T083000Z.html": "<svg/>",
	})
	router := pelicanTestRouter()

	// Names a run could never have, whether or not a file happens to exist.
	for _, test := range []struct{ slug, file string }{
		{slug: "..", file: "20261130T083000Z.html"},
		{slug: "gpt", file: "../data.json"},
		{slug: "gpt", file: "../../etc/passwd"},
		{slug: "gpt/fuli", file: "20261130T083000Z.html"},
		{slug: "gpt", file: "20261130T083000Z.html/.."},
		{slug: "", file: "20261130T083000Z.html"},
		{slug: "gpt", file: ""},
		{slug: "gpt2", file: "20261130T083000Z.html"},
		{slug: strings.Repeat("a", 33), file: "20261130T083000Z.html"},
		{slug: "gpt", file: "20261130T083000.html"},
		{slug: "gpt", file: "20261130T083000Z.HTML"},
		{slug: "gpt", file: "20261130T083000Z.svg"},
		{slug: "gpt", file: " 20261130T083000Z.html"},
		{slug: "gpt", file: "20261130T083000Z.html "},
		{slug: "gpt", file: "20261130T083000Z.html\n"},
	} {
		t.Run(test.slug+"/"+test.file, func(t *testing.T) {
			assert.False(t, validPelicanRunPath(test.slug, test.file))
		})
	}

	assert.True(t, validPelicanRunPath("fuli", "20261130T083000Z.html"))
	assert.True(t, validPelicanRunPath(strings.Repeat("a", 32), "19990101T000000Z.html"))

	recorder := getPelicanResponse(t, router, "/api/pelican/runs/gpt/20261130T083000Z.html")
	assert.Equal(t, http.StatusOK, recorder.Code)
}

func TestGetPelicanRunMissingFileIsNotFound(t *testing.T) {
	usePelicanDir(t, nil)
	recorder := getPelicanResponse(t, pelicanTestRouter(), "/api/pelican/runs/gpt/20261130T083000Z.html")

	assert.Equal(t, http.StatusNotFound, recorder.Code)
}

func TestReadPelicanFileRejectsOversize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "answer.html")
	require.NoError(t, os.WriteFile(path, []byte("<svg></svg>"), 0o644))

	raw, err := readPelicanFile(path, 8)
	assert.ErrorIs(t, err, errPelicanFileTooLarge)
	assert.Nil(t, raw)

	raw, err = readPelicanFile(path, 11)
	require.NoError(t, err)
	assert.Equal(t, "<svg></svg>", string(raw))
}

package controller

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"

	"github.com/QuantumNous/new-api/common"

	"github.com/gin-gonic/gin"
)

const (
	pelicanDefaultDir = "/pelican"
	// pelicanDataLimit and pelicanRunLimit keep a malformed or runaway file
	// from filling memory; the contract keeps them far below these.
	pelicanDataLimit = 4 << 20
	pelicanRunLimit  = 1 << 20
)

var (
	pelicanSlugPattern    = regexp.MustCompile(`^[a-z]{1,32}$`)
	pelicanRunFilePattern = regexp.MustCompile(`^\d{8}T\d{6}Z\.html$`)
)

// errPelicanFileTooLarge marks a file over the caller's limit, so handlers can
// answer without reading the rest.
var errPelicanFileTooLarge = errors.New("pelican file exceeds size limit")

// pelicanRun is one scheduled drawing attempt. Optional fields stay pointers
// so "not reported" is passed through as null rather than zero.
type pelicanRun struct {
	At int64 `json:"at"`
	// The model this run asked for; null for runs recorded before it was kept.
	Model     *string  `json:"model"`
	Ok        bool     `json:"ok"`
	Out       *int     `json:"out"`
	Reasoning *int     `json:"reasoning"`
	S         *float64 `json:"s"`
	TTFT      *float64 `json:"ttft"`
	Finish    *string  `json:"finish"`
	File      *string  `json:"file"`
	Bytes     *int     `json:"bytes"`
	Error     *string  `json:"error"`
}

type pelicanGroup struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	// The model the group draws with now. Groups may differ: one that does not
	// offer the others' model draws with its own best one.
	Model string `json:"model"`
	// Oldest first, at most 96.
	Runs []pelicanRun `json:"runs"`
}

// pelicanData mirrors /pelican/data.json, written by the relay's pelican test.
type pelicanData struct {
	Updated  int64          `json:"updated"`
	Interval int            `json:"interval"`
	Groups   []pelicanGroup `json:"groups"`
}

// GetPelican returns the latest pelican test data. The relay keeps it on a
// volume mounted read-only into this container; before the first run the file
// does not exist yet, which is an empty result rather than an error.
func GetPelican(c *gin.Context) {
	raw, err := readPelicanFile(filepath.Join(pelicanDir(), "data.json"), pelicanDataLimit)
	if errors.Is(err, fs.ErrNotExist) {
		common.ApiSuccess(c, pelicanData{Groups: []pelicanGroup{}})
		return
	}
	if errors.Is(err, errPelicanFileTooLarge) {
		common.SysError(common.LogText("pelican data.json exceeds %d bytes", pelicanDataLimit))
		common.ApiErrorMsg(c, "pelican data is unavailable")
		return
	}
	if err != nil {
		common.SysError(common.LogText("failed to read pelican data.json: %s", err.Error()))
		common.ApiErrorMsg(c, "pelican data is unavailable")
		return
	}

	var data pelicanData
	if err := common.Unmarshal(raw, &data); err != nil {
		common.SysError(common.LogText("failed to parse pelican data.json: %s", err.Error()))
		common.ApiErrorMsg(c, "pelican data is malformed")
		return
	}
	if data.Groups == nil {
		data.Groups = []pelicanGroup{}
	}
	common.ApiSuccess(c, data)
}

// GetPelicanRun serves one run's raw answer. The answer is model output, so it
// is served as text/plain with nosniff and a sandbox CSP: opened directly, the
// browser can neither run nor render it on the console's origin, where it
// could read the token the console holds. The page renders it only inside a
// sandboxed iframe built from srcdoc, which has an opaque origin.
func GetPelicanRun(c *gin.Context) {
	slug := c.Param("slug")
	file := c.Param("file")
	if !validPelicanRunPath(slug, file) {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}

	raw, err := readPelicanFile(filepath.Join(pelicanDir(), "runs", slug, file), pelicanRunLimit)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, errPelicanFileTooLarge) {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	if err != nil {
		common.SysError(common.LogText("failed to read pelican run %s/%s: %s", slug, file, err.Error()))
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}

	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "sandbox")
	c.Data(http.StatusOK, "text/plain; charset=utf-8", raw)
}

// validPelicanRunPath is the whole of the file path contract: two names with a
// fixed shape, so nothing outside PELICAN_DIR/runs/<slug>/ can be addressed.
func validPelicanRunPath(slug, file string) bool {
	return pelicanSlugPattern.MatchString(slug) && pelicanRunFilePattern.MatchString(file)
}

func pelicanDir() string {
	return common.GetEnvOrDefaultString("PELICAN_DIR", pelicanDefaultDir)
}

// readPelicanFile reads at most limit bytes and rejects anything larger.
func readPelicanFile(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, errPelicanFileTooLarge
	}
	return raw, nil
}

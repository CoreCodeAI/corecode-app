package controller

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type bootPrefetchRefreshResponse struct {
	Success bool `json:"success"`
	Data    struct {
		AccessToken string `json:"access_token"`
	} `json:"data"`
	Prefetch map[string]bootPrefetchResponse `json:"prefetch"`
}

// newBootPrefetchServer returns an engine whose refresh route serves prefetch
// through it, a refresh token for a signed-in user, and a count of the GETs
// that reached a handler.
func newBootPrefetchServer(t *testing.T) (*gin.Engine, string, *atomic.Int32) {
	t.Helper()
	previousDB := model.DB
	previousRedis := common.RedisEnabled
	previousSecret := common.SessionSecret
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.UserSession{}))
	model.DB = db
	common.RedisEnabled = false
	common.SessionSecret = "auth-boot-prefetch-test-secret"
	t.Cleanup(func() {
		model.DB = previousDB
		common.RedisEnabled = previousRedis
		common.SessionSecret = previousSecret
	})
	user := &model.User{
		Username: "boot-prefetch-user", Password: "unused", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AuthVersion: 1,
	}
	require.NoError(t, db.Create(user).Error)
	session, err := service.CreateLoginSession(user.Id, "password", "127.0.0.1", "agent")
	require.NoError(t, err)

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	var served atomic.Int32
	echo := func(c *gin.Context) {
		served.Add(1)
		c.JSON(http.StatusOK, gin.H{
			"success":       true,
			"authorization": c.GetHeader("Authorization"),
			"cookie":        c.GetHeader("Cookie"),
			"query":         c.Request.URL.RawQuery,
			"client_ip":     c.ClientIP(),
		})
	}
	engine.GET("/api/token/", echo)
	engine.GET("/api/notice", echo)
	engine.GET("/api/user/self", echo)
	engine.GET("/api/log/self", func(c *gin.Context) {
		served.Add(1)
		c.JSON(http.StatusUnauthorized, gin.H{"success": false})
	})
	engine.GET("/api/uptime/status", func(c *gin.Context) {
		served.Add(1)
		time.Sleep(bootPrefetchWait + 200*time.Millisecond)
		c.JSON(http.StatusOK, gin.H{"success": true})
	})
	engine.POST("/api/user/auth/refresh", RefreshAuth(engine))
	return engine, session.RefreshToken, &served
}

func postBootRefresh(engine *gin.Engine, refreshToken, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/user/auth/refresh", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.RemoteAddr = "203.0.113.9:5000"
	request.AddCookie(&http.Cookie{Name: service.RefreshCookieName, Value: refreshToken})
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	return recorder
}

func TestRefreshServesAllowedPrefetchWithTheNewAccessToken(t *testing.T) {
	engine, refreshToken, _ := newBootPrefetchServer(t)

	recorder := postBootRefresh(engine, refreshToken, `{"prefetch":[
		"/api/token/?p=1&size=50", "/api/notice", "/api/log/self?p=1", "/api/uptime/status",
		"/api/user/self", "https://evil.example/api/notice", "//evil.example/api/token/?p=2",
		"/api/notice#x", "/api/%6eotice", "/api/notice/../user/self"]}`)

	require.Equal(t, http.StatusOK, recorder.Code)
	var response bootPrefetchRefreshResponse
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	require.True(t, response.Success)
	require.NotEmpty(t, response.Data.AccessToken)
	// Only allowed paths that answered 200 in time: not the failing log
	// request, the slow uptime one, or anything off the list.
	require.ElementsMatch(t, []string{"/api/token/?p=1&size=50", "/api/notice"}, slices.Collect(maps.Keys(response.Prefetch)))
	for url, served := range response.Prefetch {
		assert.Equal(t, http.StatusOK, served.Status, url)
		var echoed struct {
			Authorization string `json:"authorization"`
			Cookie        string `json:"cookie"`
			Query         string `json:"query"`
			ClientIP      string `json:"client_ip"`
		}
		require.NoError(t, common.Unmarshal(served.Data, &echoed))
		assert.Equal(t, "Bearer "+response.Data.AccessToken, echoed.Authorization, url)
		assert.Empty(t, echoed.Cookie, url)
		assert.Equal(t, "203.0.113.9", echoed.ClientIP, url)
	}
	var token struct {
		Query string `json:"query"`
	}
	require.NoError(t, common.Unmarshal(response.Prefetch["/api/token/?p=1&size=50"].Data, &token))
	assert.Equal(t, "p=1&size=50", token.Query)
}

func TestRefreshWithoutUsablePrefetchStillRotates(t *testing.T) {
	for name, body := range map[string]string{
		"no body":    "",
		"malformed":  `{"prefetch":`,
		"wrong type": `{"prefetch":"/api/notice"}`,
		"empty list": `{"prefetch":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			engine, refreshToken, served := newBootPrefetchServer(t)
			recorder := postBootRefresh(engine, refreshToken, body)

			require.Equal(t, http.StatusOK, recorder.Code)
			var response map[string]any
			require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
			assert.Equal(t, true, response["success"])
			assert.NotContains(t, response, "prefetch")
			assert.Zero(t, served.Load())
		})
	}
}

func TestRefreshWithAnInvalidCookieServesNoPrefetch(t *testing.T) {
	engine, _, served := newBootPrefetchServer(t)

	recorder := postBootRefresh(engine, "not-a-refresh-token", `{"prefetch":["/api/notice"]}`)

	assert.NotEqual(t, http.StatusOK, recorder.Code)
	assert.NotContains(t, recorder.Body.String(), "prefetch")
	assert.Zero(t, served.Load())
}

func TestRefreshPrefetchIsCapped(t *testing.T) {
	engine, refreshToken, served := newBootPrefetchServer(t)
	urls := make([]string, 0, bootPrefetchMaxURLs+5)
	for i := range bootPrefetchMaxURLs + 5 {
		urls = append(urls, `"/api/token/?p=`+string(rune('a'+i))+`"`)
	}

	recorder := postBootRefresh(engine, refreshToken, `{"prefetch":[`+strings.Join(urls, ",")+`]}`)

	require.Equal(t, http.StatusOK, recorder.Code)
	var response bootPrefetchRefreshResponse
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	assert.Len(t, response.Prefetch, bootPrefetchMaxURLs)
	assert.Equal(t, int32(bootPrefetchMaxURLs), served.Load())
}

package controller

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func useCampaignLinkTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.CampaignLink{}))
	model.DB = db
	t.Cleanup(func() { model.DB = previousDB })
	return db
}

func serveCampaignLink(target string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/c/:slug", RedirectCampaignLink)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
	return recorder
}

func TestRedirectCampaignLink(t *testing.T) {
	db := useCampaignLinkTestDB(t)
	_, err := model.CreateCampaignLink(model.CampaignLinkInput{
		Slug: "launch-x", Source: "x", Medium: "social", Campaign: "launch", Term: "claude api", TargetPath: "/en/",
	}, 1)
	require.NoError(t, err)

	for name, tc := range map[string]struct {
		target   string
		location string
	}{
		"known slug":           {"/c/launch-x", "/en/?utm_source=x&utm_medium=social&utm_campaign=launch&utm_term=claude+api"},
		"slug in another case": {"/c/LAUNCH-X", "/en/?utm_source=x&utm_medium=social&utm_campaign=launch&utm_term=claude+api"},
		// The link's tags replace the request's; an invite code passes through.
		"passes other parameters": {"/c/launch-x?aff=magpie&utm_source=evil&UTM_Campaign=other",
			"/en/?aff=magpie&utm_source=x&utm_medium=social&utm_campaign=launch&utm_term=claude+api"},
		"unknown slug":  {"/c/nobody", "/"},
		"invalid slug":  {"/c/-x", "/"},
		"overlong slug": {"/c/a2345678901234567890123456789012345678901", "/"},
	} {
		t.Run(name, func(t *testing.T) {
			recorder := serveCampaignLink(tc.target)
			assert.Equal(t, http.StatusFound, recorder.Code)
			assert.Equal(t, tc.location, recorder.Header().Get("Location"))
			assert.Equal(t, "no-store", recorder.Header().Get("Cache-Control"))
			assert.Empty(t, recorder.Header().Values("Set-Cookie"), "the redirect writes no touch")
		})
	}

	t.Run("archived link still redirects", func(t *testing.T) {
		link, err := model.FindCampaignLinkBySlug("launch-x")
		require.NoError(t, err)
		_, err = model.SetCampaignLinkArchived(link.Id, true)
		require.NoError(t, err)
		recorder := serveCampaignLink("/c/launch-x")
		assert.Equal(t, http.StatusFound, recorder.Code)
		assert.Contains(t, recorder.Header().Get("Location"), "utm_campaign=launch")
	})

	t.Run("database error answers 503, not the home page", func(t *testing.T) {
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
		recorder := serveCampaignLink("/c/launch-x")
		assert.Equal(t, http.StatusServiceUnavailable, recorder.Code)
		assert.Equal(t, campaignLinkRetryAfter, recorder.Header().Get("Retry-After"))
		assert.Empty(t, recorder.Header().Get("Location"))
	})
}

func TestFirstTouchAcquisitionReadsLastTouch(t *testing.T) {
	cookie := func(value string) string { return url.PathEscape(value) }
	read := func(cookies ...*http.Cookie) *model.UserAcquisition {
		gin.SetMode(gin.TestMode)
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/api/user/register", nil)
		for _, value := range cookies {
			c.Request.AddCookie(value)
		}
		return firstTouchAcquisition(c)
	}
	first := &http.Cookie{Name: model.FirstTouchCookieName, Value: cookie(`{"l":"/","a":100}`)}
	last := &http.Cookie{Name: model.LastTouchCookieName, Value: cookie(`{"s":"x","m":"social","c":"launch","r":"t.co","l":"/en/","a":200}`)}

	touch := read(first, last)
	require.NotNil(t, touch)
	assert.Empty(t, touch.Source)
	assert.Equal(t, "x", touch.LastSource)
	assert.Equal(t, "t.co", touch.LastReferrerHost)
	assert.Equal(t, "/en/", touch.LastLandingPath)
	assert.Equal(t, int64(200), touch.LastSeenAt)

	// A broken cc_lt leaves the last touch equal to the first.
	touch = read(first, &http.Cookie{Name: model.LastTouchCookieName, Value: "%zz"})
	require.NotNil(t, touch)
	assert.Zero(t, touch.LastSeenAt)
	assert.Equal(t, "/", touch.LastTouch().LandingPath)

	// A cc_lt without a readable cc_ft records nothing: the first touch is unknown.
	assert.Nil(t, read(last))
	assert.Nil(t, read(&http.Cookie{Name: model.FirstTouchCookieName, Value: "[]"}, last))
}

package controller

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const studioVerifier = "studio-verifier-0123456789-0123456789-0123456789"

func studioChallenge(verifier string) string {
	digest := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(digest[:])
}

type studioSignInResponse struct {
	Success bool   `json:"success"`
	Code    string `json:"code"`
	Data    struct {
		Code     string `json:"code"`
		Origin   string `json:"origin"`
		Key      string `json:"key"`
		Username string `json:"username"`
	} `json:"data"`
}

func setupStudioSignInTest(t *testing.T) (*model.User, service.AuthIdentity) {
	t.Helper()
	user, identity := setupSecurityEnrollmentTest(t)
	require.NoError(t, model.DB.AutoMigrate(&model.Token{}))
	return user, identity
}

func requestStudioCode(t *testing.T, identity service.AuthIdentity, challenge string) (int, studioSignInResponse) {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/user/studio/code", strings.NewReader(`{"code_challenge":"`+challenge+`"}`))
	c.Set("id", identity.UserID)
	c.Set("session_id", identity.SessionID)
	c.Set("auth_version", identity.UserAuthVersion)
	c.Set("session_version", identity.SessionVersion)
	CreateStudioSignInCode(c)
	var response studioSignInResponse
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	return recorder.Code, response
}

// exchangeStudioCode goes through the route's CORS header, as the studio's
// browser does.
func exchangeStudioCode(t *testing.T, code, verifier string) (*httptest.ResponseRecorder, studioSignInResponse) {
	t.Helper()
	engine := gin.New()
	engine.POST("/api/studio/token", middleware.CORS(), ExchangeStudioSignInCode)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/studio/token", strings.NewReader(`{"code":"`+code+`","code_verifier":"`+verifier+`"}`))
	request.Header.Set("Origin", "https://canvas.corecode.live")
	engine.ServeHTTP(recorder, request)
	var response studioSignInResponse
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	return recorder, response
}

func signInToStudio(t *testing.T, identity service.AuthIdentity) studioSignInResponse {
	t.Helper()
	_, issued := requestStudioCode(t, identity, studioChallenge(studioVerifier))
	require.True(t, issued.Success)
	recorder, response := exchangeStudioCode(t, issued.Data.Code, studioVerifier)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.True(t, response.Success)
	return response
}

func studioTokens(t *testing.T, userID int) []model.Token {
	t.Helper()
	var tokens []model.Token
	require.NoError(t, model.DB.Where("user_id = ?", userID).Order("id").Find(&tokens).Error)
	return tokens
}

// requireUsableStudioKey checks what the relay checks before it serves a key.
func requireUsableStudioKey(t *testing.T, key string) {
	t.Helper()
	var token model.Token
	require.NoError(t, model.DB.Where(&model.Token{Key: strings.TrimPrefix(key, "sk-")}).First(&token).Error)
	assert.Equal(t, common.TokenStatusEnabled, token.Status)
	assert.True(t, token.ExpiredTime == -1 || token.ExpiredTime > common.GetTimestamp())
	assert.True(t, token.UnlimitedQuota || token.RemainQuota > 0)
	assert.Equal(t, model.StudioTokenGroup, token.Group)
}

func TestStudioSignInCreatesOneKeyAndReusesIt(t *testing.T) {
	user, identity := setupStudioSignInTest(t)

	_, issued := requestStudioCode(t, identity, studioChallenge(studioVerifier))
	require.True(t, issued.Success)
	assert.Equal(t, "https://canvas.corecode.live", issued.Data.Origin)
	recorder, first := exchangeStudioCode(t, issued.Data.Code, studioVerifier)
	require.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "*", recorder.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, user.Username, first.Data.Username)

	tokens := studioTokens(t, user.Id)
	require.Len(t, tokens, 1)
	assert.Equal(t, "sk-"+tokens[0].Key, first.Data.Key)
	assert.Equal(t, model.StudioTokenName, tokens[0].Name)
	assert.Equal(t, "auto", tokens[0].Group)
	assert.True(t, tokens[0].UnlimitedQuota)
	assert.True(t, tokens[0].AllowUserQuotaQuery)
	assert.EqualValues(t, -1, tokens[0].ExpiredTime)
	requireUsableStudioKey(t, first.Data.Key)

	assert.Equal(t, first.Data.Key, signInToStudio(t, identity).Data.Key)
	assert.Len(t, studioTokens(t, user.Id), 1)

	var actions []string
	require.NoError(t, model.LOG_DB.Model(&model.AuditLog{}).Where("user_id = ?", user.Id).Order("id").Pluck("action", &actions).Error)
	assert.Equal(t, []string{"token.create", "token.key_view"}, actions)
	var logs []model.AuditLog
	require.NoError(t, model.LOG_DB.Find(&logs).Error)
	recorded, err := common.Marshal(logs)
	require.NoError(t, err)
	assert.NotContains(t, string(recorded), tokens[0].Key)
}

func TestStudioSignInReplacesAKeyThatNoLongerWorks(t *testing.T) {
	cases := map[string]func(t *testing.T, token *model.Token){
		"deleted": func(t *testing.T, token *model.Token) { require.NoError(t, token.Delete()) },
		"disabled": func(t *testing.T, token *model.Token) {
			require.NoError(t, model.DB.Model(token).Update("status", common.TokenStatusDisabled).Error)
		},
		"expired": func(t *testing.T, token *model.Token) {
			require.NoError(t, model.DB.Model(token).Update("expired_time", common.GetTimestamp()-1).Error)
		},
		"used up": func(t *testing.T, token *model.Token) {
			require.NoError(t, model.DB.Model(token).Updates(map[string]any{"unlimited_quota": false, "remain_quota": 0}).Error)
		},
		"moved to one group": func(t *testing.T, token *model.Token) {
			require.NoError(t, model.DB.Model(token).Update("group", "default").Error)
		},
	}
	for name, invalidate := range cases {
		t.Run(name, func(t *testing.T) {
			user, identity := setupStudioSignInTest(t)
			first := signInToStudio(t, identity)
			tokens := studioTokens(t, user.Id)
			invalidate(t, &tokens[0])

			second := signInToStudio(t, identity)
			assert.NotEqual(t, first.Data.Key, second.Data.Key)
			requireUsableStudioKey(t, second.Data.Key)
		})
	}
}

func TestStudioSignInCodeIsSingleUseAndBoundToItsBrowser(t *testing.T) {
	user, identity := setupStudioSignInTest(t)
	issue := func() string {
		_, issued := requestStudioCode(t, identity, studioChallenge(studioVerifier))
		require.True(t, issued.Success)
		return issued.Data.Code
	}
	reject := func(code, verifier string) {
		t.Helper()
		recorder, response := exchangeStudioCode(t, code, verifier)
		assert.Equal(t, http.StatusBadRequest, recorder.Code)
		assert.Equal(t, "STUDIO_CODE_INVALID", response.Code)
		assert.Empty(t, response.Data.Key)
	}

	// A wrong verifier spends the code, so the right one no longer works.
	code := issue()
	reject(code, strings.Repeat("x", 43))
	reject(code, studioVerifier)

	expired := issue()
	require.NoError(t, model.DB.Model(&model.AuthFlow{}).Where("purpose = ? AND consumed_at IS NULL", model.StudioSignInPurpose).
		Update("expires_at", time.Now().Add(-time.Second)).Error)
	reject(expired, studioVerifier)
	reject("unknown", studioVerifier)
	reject("", studioVerifier)

	otherPurpose, _, err := model.CreateAuthFlow(model.AuthFlowCreate{Purpose: model.AuthFlowPurposeOAuth, UserId: user.Id, ExpiresAt: time.Now().Add(time.Minute)})
	require.NoError(t, err)
	reject(otherPurpose, studioVerifier)
	assert.Empty(t, studioTokens(t, user.Id))

	used := issue()
	recorder, _ := exchangeStudioCode(t, used, studioVerifier)
	require.Equal(t, http.StatusOK, recorder.Code)
	reject(used, studioVerifier)

	revoked := issue()
	require.NoError(t, model.DB.Model(&model.UserSession{}).Where("sid = ?", identity.SessionID).Update("status", model.UserSessionStatusRevoked).Error)
	reject(revoked, studioVerifier)
}

func TestStudioSignInCodeNeedsASessionAndAChallenge(t *testing.T) {
	_, identity := setupStudioSignInTest(t)
	for _, challenge := range []string{"", "short", strings.Repeat("a", 44), strings.Repeat("a", 42) + "="} {
		_, response := requestStudioCode(t, identity, challenge)
		assert.False(t, response.Success, challenge)
	}
	// An access token authenticates the user but has no console session.
	status, response := requestStudioCode(t, service.AuthIdentity{UserID: identity.UserID}, studioChallenge(studioVerifier))
	assert.Equal(t, http.StatusForbidden, status)
	assert.False(t, response.Success)
}

func TestStudioSignInSharesOneKeyBetweenConcurrentTabs(t *testing.T) {
	user, identity := setupStudioSignInTest(t)
	const tabs = 6
	codes := make([]string, tabs)
	for i := range codes {
		code, err := model.CreateStudioSignInCode(identity, studioChallenge(studioVerifier))
		require.NoError(t, err)
		codes[i] = code
	}
	errs := make([]error, tabs)
	var wg sync.WaitGroup
	for i, code := range codes {
		wg.Go(func() { _, errs[i] = model.ExchangeStudioSignInCode(code, studioVerifier) })
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	assert.Len(t, studioTokens(t, user.Id), 1)
}

func TestStudioSignInReportsAFullKeyList(t *testing.T) {
	user, identity := setupStudioSignInTest(t)
	settings := operation_setting.GetTokenSetting()
	previous := settings.MaxUserTokens
	settings.MaxUserTokens = 1
	t.Cleanup(func() { settings.MaxUserTokens = previous })
	require.NoError(t, model.DB.Create(&model.Token{UserId: user.Id, Name: "mine", Key: "studio-limit-test", Status: common.TokenStatusEnabled, ExpiredTime: -1}).Error)

	_, issued := requestStudioCode(t, identity, studioChallenge(studioVerifier))
	recorder, response := exchangeStudioCode(t, issued.Data.Code, studioVerifier)
	assert.Equal(t, http.StatusConflict, recorder.Code)
	assert.Equal(t, "STUDIO_KEY_LIMIT", response.Code)
	assert.Len(t, studioTokens(t, user.Id), 1)
}

func TestStudioSignInSendsTheCodeToTheConfiguredStudio(t *testing.T) {
	_, identity := setupStudioSignInTest(t)
	previous := system_setting.CanvasStudioUrl
	system_setting.CanvasStudioUrl = "https://canvas.iskraapi.com/app"
	t.Cleanup(func() { system_setting.CanvasStudioUrl = previous })
	_, issued := requestStudioCode(t, identity, studioChallenge(studioVerifier))
	assert.Equal(t, "https://canvas.iskraapi.com", issued.Data.Origin)
}

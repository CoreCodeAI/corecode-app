package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSub2APIQuotaRequiresRootOpsRead(t *testing.T) {
	setupRelayRouterTestDB(t)
	require.NoError(t, model.DB.AutoMigrate(&model.UserAccessToken{}, &model.AuditLog{}))
	common.OptionMapRWMutex.Lock()
	previous, existed := common.OptionMap["Sub2APIQuotaKey"]
	delete(common.OptionMap, "Sub2APIQuotaKey")
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		if existed {
			common.OptionMap["Sub2APIQuotaKey"] = previous
		} else {
			delete(common.OptionMap, "Sub2APIQuotaKey")
		}
	})
	engine := gin.New()
	SetApiRouter(engine)
	const (
		quota    = "GET /api/site-insights/sub2api-quota"
		limits   = "GET /api/site-insights/sub2api-limits"
		platform = "PUT /api/site-insights/sub2api-limits/platforms/anthropic"
		account  = "PUT /api/site-insights/sub2api-limits/accounts/7"
		empty    = `{"success":true,"message":"","data":{"configured":false,"failed":false,"snapshot":null}}`
		missing  = `{"success":false,"message":"Sub2API is not configured.","message_key":"Sub2API is not configured."}`
		invalid  = `{"success":false,"message":"Invalid parameters","message_key":"Invalid parameters"}`
		valid    = `{"limits":{"5h":{"min":60,"max":70},"7d":null},"concurrency":4}`
	)
	for _, tc := range []struct {
		name, scope string
		role, want  int
		route, body string
		answer      string
	}{
		{"guest", "", 0, http.StatusUnauthorized, quota, "", ""},
		{"member", "profile:read", common.RoleCommonUser, http.StatusForbidden, quota, "", ""},
		{"admin", "ops:read", common.RoleAdminUser, http.StatusForbidden, quota, "", ""},
		{"root-profile", "profile:read", common.RoleRootUser, http.StatusForbidden, quota, "", ""},
		{"root-ops", "ops:read", common.RoleRootUser, http.StatusOK, quota, "", empty},
		{"admin-limits", "ops:read", common.RoleAdminUser, http.StatusForbidden, limits, "", ""},
		{"root-limits", "ops:read", common.RoleRootUser, http.StatusOK, limits, "", missing},
		{"root-reads-only", "ops:read", common.RoleRootUser, http.StatusForbidden, platform, valid, ""},
		{"admin-writes", "ops:write", common.RoleAdminUser, http.StatusForbidden, account, valid, ""},
		{"root-platform", "ops:write", common.RoleRootUser, http.StatusOK, platform, valid, missing},
		{"root-account", "ops:write", common.RoleRootUser, http.StatusOK, account, valid, missing},
		{"root-reversed", "ops:write", common.RoleRootUser, http.StatusOK, account, `{"limits":{"5h":{"min":70,"max":60}}}`, invalid},
		{"root-no-slots", "ops:write", common.RoleRootUser, http.StatusOK, account, `{"limits":{},"concurrency":0}`, invalid},
		{"root-no-limits", "ops:write", common.RoleRootUser, http.StatusOK, platform, `{}`, invalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			method, path, _ := strings.Cut(tc.route, " ")
			req := httptest.NewRequest(method, path, strings.NewReader(tc.body))
			if tc.role != 0 {
				user := model.User{Username: tc.name, AffCode: tc.name, Role: tc.role, Group: "default", Status: common.UserStatusEnabled}
				require.NoError(t, model.DB.Create(&user).Error)
				suffix, err := common.GenerateRandomCharsKey(43)
				require.NoError(t, err)
				raw := model.AccessTokenPrefix + suffix
				token := model.UserAccessToken{Name: tc.name, TokenHash: model.AccessTokenFingerprint(raw), TokenHint: model.AccessTokenHint(raw)}
				require.NoError(t, token.SetScopes([]string{tc.scope}))
				require.NoError(t, model.CreateUserAccessToken(user.Id, &token, service.AccessTokenMaxPerUser))
				req.Header.Set("Authorization", "Bearer "+raw)
			}
			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, req)
			assert.Equal(t, tc.want, recorder.Code)
			assert.Contains(t, recorder.Header().Get("Cache-Control"), "no-store")
			if tc.want == http.StatusOK {
				assert.JSONEq(t, tc.answer, recorder.Body.String())
			}
		})
	}
}

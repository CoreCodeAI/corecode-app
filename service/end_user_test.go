package service

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func endUserTestContext(userID int, header string) *gin.Context {
	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	if header != "" {
		ctx.Request.Header.Set(EndUserHeader, header)
	}
	if userID > 0 {
		common.SetContextKey(ctx, constant.ContextKeyUserId, userID)
	}
	return ctx
}

func TestValidEndUserID(t *testing.T) {
	for _, id := range []string{"u_3f9a1c07b2e4", "a", "A.b:c-d_e", strings.Repeat("x", 128)} {
		require.True(t, ValidEndUserID(id), id)
	}
	for _, id := range []string{"", "has space", "a@b.com", strings.Repeat("x", 129), "中文", "a/b", "a\tb"} {
		require.False(t, ValidEndUserID(id), id)
	}
}

func TestUpstreamEndUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	format := regexp.MustCompile(`^u_[0-9a-f]{16}$`)

	alice := UpstreamEndUser(endUserTestContext(7, "alice"))
	require.Regexp(t, format, alice)
	require.Equal(t, alice, UpstreamEndUser(endUserTestContext(7, "alice")), "stable for the same account and end user")
	require.NotContains(t, alice, "alice", "the customer's value is never sent as is")

	require.NotEqual(t, alice, UpstreamEndUser(endUserTestContext(7, "bob")), "end users of one account differ")
	require.NotEqual(t, alice, UpstreamEndUser(endUserTestContext(8, "alice")), "the same name on two accounts differs")

	own := UpstreamEndUser(endUserTestContext(7, ""))
	require.Regexp(t, format, own, "an account that names no end user is its own end user")
	require.NotEqual(t, alice, own)
	require.Equal(t, own, UpstreamEndUser(endUserTestContext(7, "not valid@")), "an invalid value counts as absent")

	require.Empty(t, UpstreamEndUser(endUserTestContext(0, "alice")), "no account, no id")
}

func TestEndUserLogInfo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := endUserTestContext(7, "alice")
	RecordUpstreamSticky(ctx, "hit", "a1b2c3d4e5f6")

	other := model.NewLogOther()
	appendEndUserInfo(ctx, other)
	snapshot := other.Snapshot()
	require.Equal(t, "alice", snapshot["end_user"], "the customer reads back the end user they named")
	require.NotContains(t, snapshot, "upstream_end_user", "the upstream id is admin-only")

	admin := snapshot["admin_info"].(map[string]any)
	require.Equal(t, UpstreamEndUser(ctx), admin["upstream_end_user"])
	require.Equal(t, "hit", admin["upstream_sticky_status"])
	require.Equal(t, "a1b2c3d4e5f6", admin["upstream_sticky_account"])

	hostile := endUserTestContext(7, "")
	RecordUpstreamSticky(hostile, "<script>", strings.Repeat("a", 65))
	other = model.NewLogOther()
	appendEndUserInfo(hostile, other)
	snapshot = other.Snapshot()
	admin = snapshot["admin_info"].(map[string]any)
	require.NotContains(t, admin, "upstream_sticky_status", "an upstream value outside the token format is dropped")
	require.NotContains(t, admin, "upstream_sticky_account")
	require.NotContains(t, snapshot, "end_user")
}

func TestLastChannelIsKeptPerEndUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setLastChannelRuleForTest(t, 600)
	const model = "claude-opus-5-5"
	alice := lastChannelTestContext(t, "eu-alice", model)
	tokenID := alice.GetInt(string(constant.ContextKeyTokenId))
	alice.Request.Header.Set(EndUserHeader, "alice")

	bob := lastChannelTestContext(t, "eu-bob", model)
	bob.Set(string(constant.ContextKeyTokenId), tokenID)
	bob.Request.Header.Set(EndUserHeader, "bob")

	anonymous := lastChannelTestContext(t, "eu-none", model)
	anonymous.Set(string(constant.ContextKeyTokenId), tokenID)

	// The distributor matches a rule before it records a channel.
	for _, ctx := range []*gin.Context{alice, bob, anonymous} {
		_, found := GetPreferredChannelByAffinity(ctx, model, "default")
		require.False(t, found, "nothing is recorded yet")
	}
	RecordLastChannel(alice, model, 26)
	RecordLastChannel(bob, model, 27)
	t.Cleanup(func() {
		ClearLastChannel(alice, model)
		ClearLastChannel(bob, model)
	})

	got, found := getPreferredLastChannel(alice, model, "default")
	require.True(t, found)
	require.Equal(t, 26, got)
	got, found = getPreferredLastChannel(bob, model, "default")
	require.True(t, found)
	require.Equal(t, 27, got, "bob on the same key keeps his own channel")
	_, found = getPreferredLastChannel(anonymous, model, "default")
	require.False(t, found, "a request naming no end user does not take one end user's channel")
}

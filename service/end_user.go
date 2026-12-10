package service

import (
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/gin-gonic/gin"
)

// EndUserHeader names the end user a request is made for. A customer serving
// many people through one API key sends it so each person is told apart
// upstream; the upstream keeps one person on one account, which keeps their
// prompt cache readable and their refusals off everyone else's account.
const EndUserHeader = "X-End-User"

const (
	endUserMaxLen     = 128
	endUserHMACDomain = "corecode/end-user/v1"
	// 16 hex digits (64 bits) keep ids distinct across every account and
	// end user an upstream key will ever see.
	upstreamEndUserHexLen = 16
	stickyValueMaxLen     = 64
)

// Context keys for the upstream's sticky-routing response headers.
const (
	ctxKeyUpstreamStickyStatus  = "upstream_sticky_status"
	ctxKeyUpstreamStickyAccount = "upstream_sticky_account"
)

// ValidEndUserID reports whether id matches ^[A-Za-z0-9_.:-]{1,128}$, the
// format CoreCode accepts from customers and sends to upstreams.
func ValidEndUserID(id string) bool {
	if id == "" || len(id) > endUserMaxLen {
		return false
	}
	for i := 0; i < len(id); i++ {
		if !endUserByte(id[i]) {
			return false
		}
	}
	return true
}

func endUserByte(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9':
		return true
	case b == '_', b == '.', b == ':', b == '-':
		return true
	default:
		return false
	}
}

// ClientEndUser returns the end user the customer named in X-End-User. A
// value outside the accepted format counts as absent: the request is served
// as the account's own, with no error.
func ClientEndUser(c *gin.Context) (string, bool) {
	if c == nil || c.Request == nil {
		return "", false
	}
	id := c.Request.Header.Get(EndUserHeader)
	if !ValidEndUserID(id) {
		return "", false
	}
	return id, true
}

// UpstreamEndUser returns the end-user id CoreCode sends upstream for this
// request: "u_" and 16 hex digits of an HMAC over the account id and the
// customer's end user, if one was named. It is stable for the same pair,
// reveals neither, and never carries the customer's value as sent, so one
// customer cannot pose as another's end user. It is empty without an account.
func UpstreamEndUser(c *gin.Context) string {
	if c == nil {
		return ""
	}
	userID := common.GetContextKeyInt(c, constant.ContextKeyUserId)
	if userID <= 0 {
		return ""
	}
	data := endUserHMACDomain + "\x00" + strconv.Itoa(userID)
	if clientID, ok := ClientEndUser(c); ok {
		data += "\x00" + clientID
	}
	return "u_" + common.GenerateHMACWithKey([]byte(common.CryptoSecret), data)[:upstreamEndUserHexLen]
}

// RecordUpstreamSticky keeps the upstream's X-Sticky-Status and
// X-Sticky-Account response headers for the request log, so stickiness can be
// checked without the upstream's logs. Each attempt overwrites the last, so
// the log shows the attempt that answered.
func RecordUpstreamSticky(c *gin.Context, status string, account string) {
	if c == nil {
		return
	}
	c.Set(ctxKeyUpstreamStickyStatus, stickyValue(status))
	c.Set(ctxKeyUpstreamStickyAccount, stickyValue(account))
}

// stickyValue keeps an upstream's value only when it is a short token: it is
// untrusted and lands in the log row.
func stickyValue(value string) string {
	if len(value) > stickyValueMaxLen || !ValidEndUserID(value) {
		return ""
	}
	return value
}

// appendEndUserInfo records the customer's end user where they can read it,
// and the id sent upstream and the upstream's sticky answer for admins.
func appendEndUserInfo(c *gin.Context, other interface {
	SetPublic(string, any) bool
	SetAdmin(string, any) bool
}) {
	if c == nil || other == nil {
		return
	}
	if clientID, ok := ClientEndUser(c); ok {
		other.SetPublic("end_user", clientID)
	}
	if upstreamID := UpstreamEndUser(c); upstreamID != "" {
		other.SetAdmin("upstream_end_user", upstreamID)
	}
	if status := c.GetString(ctxKeyUpstreamStickyStatus); status != "" {
		other.SetAdmin("upstream_sticky_status", status)
	}
	if account := c.GetString(ctxKeyUpstreamStickyAccount); account != "" {
		other.SetAdmin("upstream_sticky_account", account)
	}
}

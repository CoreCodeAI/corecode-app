package model

import (
	"net/url"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestParseFirstTouchCookie(t *testing.T) {
	value := url.PathEscape(`{"s":"google","m":"社区","c":"launch","t":"claude api","n":"banner",` +
		`"r":"www.google.com","l":"/en/docs?utm_source=google","a":1759248000}`)
	touch := ParseFirstTouchCookie(value)
	require.NotNil(t, touch)
	assert.Equal(t, UserAcquisition{
		Source: "google", Medium: "社区", Campaign: "launch", Term: "claude api", Content: "banner",
		ReferrerHost: "www.google.com", LandingPath: "/en/docs", FirstSeenAt: 1759248000,
	}, *touch)

	// Fields are clipped to 100 characters, control characters are dropped and
	// a referrer is kept to its hostname.
	touch = ParseFirstTouchCookie(url.PathEscape(
		`{"s":"` + strings.Repeat("a", 120) + `","r":"Bad Host<script>.Example.COM","l":"/docs\n?x=1","a":0}`))
	require.NotNil(t, touch)
	assert.Equal(t, strings.Repeat("a", 100), touch.Source)
	assert.Equal(t, "badhostscript.example.com", touch.ReferrerHost)
	assert.Equal(t, "/docs", touch.LandingPath)

	// A landing path that is not a path is dropped.
	touch = ParseFirstTouchCookie(url.PathEscape(`{"l":"javascript:alert(1)","r":"example.com"}`))
	require.NotNil(t, touch)
	assert.Empty(t, touch.LandingPath)
	assert.Equal(t, "example.com", touch.ReferrerHost)

	for name, raw := range map[string]string{
		"empty":      "",
		"not json":   "hello",
		"bad escape": "%zz",
		"json array": "[]",
		"too long":   strings.Repeat("a", firstTouchCookieMaxLength+1),
	} {
		t.Run(name, func(t *testing.T) {
			assert.Nil(t, ParseFirstTouchCookie(raw))
		})
	}
}

func TestAcquisitionChannel(t *testing.T) {
	cases := []struct {
		name        string
		touch       *UserAcquisition
		channelCode string
		invited     bool
		channel     string
	}{
		{"no row", nil, "", false, "unknown"},
		{"utm source wins over a referrer", &UserAcquisition{Source: "  Google ", ReferrerHost: "github.com"}, "", false, "google"},
		{"google", &UserAcquisition{ReferrerHost: "www.google.com"}, "", false, "google"},
		{"google country domain", &UserAcquisition{ReferrerHost: "google.com.hk"}, "", false, "google"},
		{"gmail is not a search", &UserAcquisition{ReferrerHost: "mail.google.com"}, "", false, "mail.google.com"},
		{"bing", &UserAcquisition{ReferrerHost: "cn.bing.com"}, "", false, "bing"},
		{"yandex", &UserAcquisition{ReferrerHost: "yandex.com.tr"}, "", false, "yandex"},
		{"yandex ya.ru", &UserAcquisition{ReferrerHost: "ya.ru"}, "", false, "yandex"},
		{"baidu", &UserAcquisition{ReferrerHost: "www.baidu.com"}, "", false, "baidu"},
		{"linux.do", &UserAcquisition{ReferrerHost: "linux.do"}, "", false, "linux.do"},
		{"v2ex", &UserAcquisition{ReferrerHost: "www.v2ex.com"}, "", false, "v2ex.com"},
		{"telegram", &UserAcquisition{ReferrerHost: "t.me"}, "", false, "telegram"},
		{"telegram org", &UserAcquisition{ReferrerHost: "telegram.org"}, "", false, "telegram"},
		{"github", &UserAcquisition{ReferrerHost: "github.com"}, "", false, "github.com"},
		{"twitter", &UserAcquisition{ReferrerHost: "twitter.com"}, "", false, "x.com"},
		{"x", &UserAcquisition{ReferrerHost: "x.com"}, "", false, "x.com"},
		{"t.co", &UserAcquisition{ReferrerHost: "t.co"}, "", false, "x.com"},
		{"reddit", &UserAcquisition{ReferrerHost: "www.reddit.com"}, "", false, "reddit.com"},
		{"other host", &UserAcquisition{ReferrerHost: "blog.example.com"}, "", false, "blog.example.com"},
		{"direct", &UserAcquisition{LandingPath: "/"}, "", false, "direct"},
		{"channel code names a visit without a referrer", &UserAcquisition{LandingPath: "/"}, "Magpie", true, "magpie"},
		{"channel code wins over a referrer", &UserAcquisition{ReferrerHost: "linux.do"}, "linuxdo", true, "linuxdo"},
		{"utm source wins over a channel code", &UserAcquisition{Source: "newsletter"}, "magpie", true, "newsletter"},
		{"channel code names an account from before the cookie", nil, "v2ex", true, "v2ex"},
		{"ordinary inviter without a referrer", &UserAcquisition{LandingPath: "/"}, "", true, "referral"},
		{"referrer wins over an ordinary inviter", &UserAcquisition{ReferrerHost: "tianjg.com"}, "", true, "tianjg.com"},
		{"ordinary inviter from before the cookie", nil, "", true, "referral"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.channel, AcquisitionChannel(tc.touch, tc.channelCode, tc.invited))
		})
	}
}

func TestSignupRecordsAcquisition(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			useAffiliateTestDB(t, dialect)
			newUser := func(name string, touch *UserAcquisition) *User {
				return &User{Username: name, Password: "password", DisplayName: name,
					Role: common.RoleCommonUser, Status: common.UserStatusEnabled, Acquisition: touch}
			}

			inserted := newUser("inserted", &UserAcquisition{Source: "linux", Medium: "community", LandingPath: "/en/", FirstSeenAt: 100})
			require.NoError(t, inserted.Insert(0))
			// A retry of the post-commit step must not add a second row.
			recordUserAcquisition(inserted)

			inTx := newUser("in-tx", &UserAcquisition{ReferrerHost: "v2ex.com", LandingPath: "/"})
			require.NoError(t, DB.Transaction(func(tx *gorm.DB) error { return inTx.InsertWithTx(tx, 0) }))
			inTx.FinishInsert(0)

			oauth := newUser("oauth", &UserAcquisition{Source: "google"})
			require.NoError(t, DB.Transaction(func(tx *gorm.DB) error { return oauth.InsertWithTx(tx, 0) }))
			oauth.FinalizeOAuthUserCreation(0)

			// No cookie: no row, and the sign-up still succeeds.
			require.NoError(t, newUser("without-cookie", nil).Insert(0))

			var rows []UserAcquisition
			require.NoError(t, DB.Order("user_id").Find(&rows).Error)
			require.Len(t, rows, 3)
			byUser := make(map[int]UserAcquisition, len(rows))
			for _, row := range rows {
				byUser[row.UserId] = row
			}
			assert.Equal(t, "linux", byUser[inserted.Id].Source)
			assert.Equal(t, int64(100), byUser[inserted.Id].FirstSeenAt, "the browser's first-seen time is kept")
			assert.Equal(t, "v2ex.com", byUser[inTx.Id].ReferrerHost)
			assert.Equal(t, "google", byUser[oauth.Id].Source)
			assert.NotZero(t, byUser[oauth.Id].CreatedAt)
			assert.GreaterOrEqual(t, byUser[oauth.Id].FirstSeenAt, byUser[oauth.Id].CreatedAt)
		})
	}
}

// legacyUserAcquisition is user_acquisitions as app#429 created it, before the
// last-touch columns.
type legacyUserAcquisition struct {
	UserId       int    `gorm:"primaryKey;autoIncrement:false"`
	Source       string `gorm:"type:varchar(100);not null;default:''"`
	Medium       string `gorm:"type:varchar(100);not null;default:''"`
	Campaign     string `gorm:"type:varchar(100);not null;default:''"`
	Term         string `gorm:"type:varchar(100);not null;default:''"`
	Content      string `gorm:"type:varchar(100);not null;default:''"`
	ReferrerHost string `gorm:"type:varchar(100);not null;default:''"`
	LandingPath  string `gorm:"type:varchar(100);not null;default:''"`
	FirstSeenAt  int64
	CreatedAt    int64
}

func (legacyUserAcquisition) TableName() string { return "user_acquisitions" }

func TestUserAcquisitionsGainLastTouchColumns(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			useAffiliateTestDB(t, dialect)
			require.NoError(t, DB.Migrator().DropTable(&UserAcquisition{}))
			require.NoError(t, DB.AutoMigrate(&legacyUserAcquisition{}))
			require.NoError(t, DB.Create(&legacyUserAcquisition{UserId: 1, Source: "google", LandingPath: "/", FirstSeenAt: 10, CreatedAt: 20}).Error)

			require.NoError(t, DB.AutoMigrate(&UserAcquisition{}))
			var row UserAcquisition
			require.NoError(t, DB.First(&row, "user_id = ?", 1).Error)
			assert.Equal(t, "google", row.Source)
			assert.Empty(t, row.LastSource)
			assert.Zero(t, row.LastSeenAt)
			assert.Equal(t, row, row.LastTouch(), "a row from before cc_lt reports its first touch as the last")
		})
	}
}

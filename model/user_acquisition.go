package model

import (
	"net/url"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm/clause"
)

// FirstTouchCookieName is the first-party cookie the site and the console write
// on a visitor's first landing. Its value is encodeURIComponent(JSON) of the
// touch below, and it is written only when absent so the first touch wins.
const FirstTouchCookieName = "cc_ft"

// LastTouchCookieName is the cookie the site and the console overwrite on every
// landing that carries a utm tag or an external referrer, in the same format as
// cc_ft. A landing back from a sign-in provider is not a touch, so it never
// replaces the campaign that brought the visitor.
const LastTouchCookieName = "cc_lt"

const (
	firstTouchCookieMaxLength = 1024
	firstTouchFieldMaxRunes   = 100
)

// UserAcquisition records where a user first arrived from: the utm tags and
// the external referrer host that the cc_ft cookie carried at sign-up. There is
// one row per user; a user created before the cookie existed has no row and
// reports as unknown. It is a separate table because users is upstream's.
//
// The Last fields are the cc_lt cookie: the last landing before sign-up that
// had a utm tag or an external referrer. LastSeenAt is zero when the browser
// sent no cc_lt, so the last touch is the first one (LastTouch).
type UserAcquisition struct {
	UserId       int    `json:"user_id" gorm:"primaryKey;autoIncrement:false"`
	Source       string `json:"source" gorm:"type:varchar(100);not null;default:''"`
	Medium       string `json:"medium" gorm:"type:varchar(100);not null;default:''"`
	Campaign     string `json:"campaign" gorm:"type:varchar(100);not null;default:''"`
	Term         string `json:"term" gorm:"type:varchar(100);not null;default:''"`
	Content      string `json:"content" gorm:"type:varchar(100);not null;default:''"`
	ReferrerHost string `json:"referrer_host" gorm:"type:varchar(100);not null;default:''"`
	LandingPath  string `json:"landing_path" gorm:"type:varchar(100);not null;default:''"`
	// FirstSeenAt is when the browser wrote the touch. CreatedAt is when the
	// account was created and the row was kept.
	FirstSeenAt int64 `json:"first_seen_at"`
	CreatedAt   int64 `json:"created_at"`

	LastSource       string `json:"last_source" gorm:"type:varchar(100);not null;default:''"`
	LastMedium       string `json:"last_medium" gorm:"type:varchar(100);not null;default:''"`
	LastCampaign     string `json:"last_campaign" gorm:"type:varchar(100);not null;default:''"`
	LastTerm         string `json:"last_term" gorm:"type:varchar(100);not null;default:''"`
	LastContent      string `json:"last_content" gorm:"type:varchar(100);not null;default:''"`
	LastReferrerHost string `json:"last_referrer_host" gorm:"type:varchar(100);not null;default:''"`
	LastLandingPath  string `json:"last_landing_path" gorm:"type:varchar(100);not null;default:''"`
	LastSeenAt       int64  `json:"last_seen_at" gorm:"not null;default:0"`
}

func (UserAcquisition) TableName() string {
	return "user_acquisitions"
}

// firstTouchCookie is the JSON shape the site and the console write. The short
// keys keep the cookie under its 1 KB budget.
type firstTouchCookie struct {
	Source       string `json:"s"`
	Medium       string `json:"m"`
	Campaign     string `json:"c"`
	Term         string `json:"t"`
	Content      string `json:"n"`
	ReferrerHost string `json:"r"`
	LandingPath  string `json:"l"`
	FirstSeenAt  int64  `json:"a"`
}

// ParseFirstTouchCookie turns a raw cc_ft cookie value into the acquisition row
// to store. A missing, oversized, undecodable or non-JSON value returns nil and
// the sign-up proceeds without an acquisition row. Every field is clipped to
// 100 characters; the referrer must be a hostname and the landing a path.
func ParseFirstTouchCookie(value string) *UserAcquisition {
	if value == "" || len(value) > firstTouchCookieMaxLength {
		return nil
	}
	decoded, err := url.PathUnescape(value)
	if err != nil {
		return nil
	}
	var cookie firstTouchCookie
	if err := common.Unmarshal([]byte(decoded), &cookie); err != nil {
		return nil
	}
	return &UserAcquisition{
		Source:       cleanFirstTouchField(cookie.Source),
		Medium:       cleanFirstTouchField(cookie.Medium),
		Campaign:     cleanFirstTouchField(cookie.Campaign),
		Term:         cleanFirstTouchField(cookie.Term),
		Content:      cleanFirstTouchField(cookie.Content),
		ReferrerHost: cleanFirstTouchHost(cookie.ReferrerHost),
		LandingPath:  cleanFirstTouchPath(cookie.LandingPath),
		FirstSeenAt:  cookie.FirstSeenAt,
	}
}

// WithLastTouch copies the touch a cc_lt cookie carried (parsed like cc_ft)
// into the Last fields. A nil last touch, or one with neither a utm tag nor a
// referrer, leaves them empty.
func (a *UserAcquisition) WithLastTouch(last *UserAcquisition) *UserAcquisition {
	if a == nil || last == nil || !last.hasSignal() {
		return a
	}
	a.LastSource = last.Source
	a.LastMedium = last.Medium
	a.LastCampaign = last.Campaign
	a.LastTerm = last.Term
	a.LastContent = last.Content
	a.LastReferrerHost = last.ReferrerHost
	a.LastLandingPath = last.LandingPath
	a.LastSeenAt = max(last.FirstSeenAt, 1)
	return a
}

// LastTouch is the last landing before sign-up as a first-touch-shaped row:
// the cc_lt fields when the browser sent one, else the first touch itself,
// since a visitor with no later touch was last brought by the first.
func (a UserAcquisition) LastTouch() UserAcquisition {
	if a.LastSeenAt <= 0 {
		return a
	}
	return UserAcquisition{
		UserId:       a.UserId,
		Source:       a.LastSource,
		Medium:       a.LastMedium,
		Campaign:     a.LastCampaign,
		Term:         a.LastTerm,
		Content:      a.LastContent,
		ReferrerHost: a.LastReferrerHost,
		LandingPath:  a.LastLandingPath,
		FirstSeenAt:  a.LastSeenAt,
		CreatedAt:    a.CreatedAt,
	}
}

func (a *UserAcquisition) hasSignal() bool {
	return a.Source != "" || a.Medium != "" || a.Campaign != "" || a.Term != "" || a.Content != "" || a.ReferrerHost != ""
}

func cleanFirstTouchField(value string) string {
	value = strings.TrimSpace(strings.ToValidUTF8(value, ""))
	value = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, value)
	runes := []rune(value)
	if len(runes) > firstTouchFieldMaxRunes {
		return string(runes[:firstTouchFieldMaxRunes])
	}
	return value
}

func cleanFirstTouchHost(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var host strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == ':' {
			host.WriteRune(r)
		}
	}
	return strings.Trim(cleanFirstTouchField(host.String()), ".")
}

func cleanFirstTouchPath(value string) string {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "/") {
		return ""
	}
	if i := strings.IndexAny(value, "?#"); i >= 0 {
		value = value[:i]
	}
	return cleanFirstTouchField(value)
}

// recordUserAcquisition stores the acquisition row of a freshly created user.
// It runs after the account transaction commits and never fails a sign-up:
// a broken cookie or a database error just leaves the user unknown.
func recordUserAcquisition(user *User) {
	if user == nil || user.Id <= 0 || user.Acquisition == nil {
		return
	}
	row := *user.Acquisition
	row.UserId = user.Id
	now := common.GetTimestamp()
	if row.CreatedAt == 0 {
		row.CreatedAt = now
	}
	if row.FirstSeenAt <= 0 || row.FirstSeenAt > row.CreatedAt {
		row.FirstSeenAt = row.CreatedAt
	}
	if row.LastSeenAt > row.CreatedAt {
		row.LastSeenAt = row.CreatedAt
	}
	if err := DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
		common.SysError(common.LogText("failed to record the acquisition source of user %d: %s", user.Id, err.Error()))
	}
}

const (
	// AcquisitionChannelUnknown is the channel of a user with no first touch
	// and no inviter: created before the cc_ft cookie existed, or whose cookie
	// could not be read.
	AcquisitionChannelUnknown = "unknown"
	// AcquisitionChannelDirect is the channel of a first touch with neither a
	// utm source nor an external referrer, and no inviter.
	AcquisitionChannelDirect = "direct"
	// AcquisitionChannelReferral is the channel of a user an ordinary inviter,
	// not a promotion channel, brought, when nothing else names a source.
	AcquisitionChannelReferral = "referral"
)

// AcquisitionChannel is the reporting channel of a user, in this order: the
// utm source of the first touch; the invite code of the promotion channel that
// invited the user (channelCode, empty when the inviter is not one); a group
// for the touch's referrer host; referral when an ordinary inviter brought the
// user; else direct, or unknown with no touch. The invite code comes before the
// referrer because desktop apps and chat clients send no referrer, and lets a
// user from before the cookie report its channel. A utm source and an invite
// code with the same name share a row. The mapping lives here only.
func AcquisitionChannel(touch *UserAcquisition, channelCode string, invited bool) string {
	if touch != nil {
		if source := strings.ToLower(strings.TrimSpace(touch.Source)); source != "" {
			return source
		}
	}
	if code := strings.ToLower(strings.TrimSpace(channelCode)); code != "" {
		return code
	}
	if touch != nil {
		if host := strings.ToLower(strings.TrimSpace(touch.ReferrerHost)); host != "" {
			return referrerChannel(host)
		}
	}
	switch {
	case invited:
		return AcquisitionChannelReferral
	case touch == nil:
		return AcquisitionChannelUnknown
	default:
		return AcquisitionChannelDirect
	}
}

func referrerChannel(host string) string {
	switch {
	case host == "mail.google.com" || host == "drive.google.com":
		// A link opened in Gmail is a mail click, not a Google search.
		return host
	case matchBrandLabel(host, "google"):
		return "google"
	case hostMatchesDomain(host, "bing.com"):
		return "bing"
	case matchBrandLabel(host, "yandex") || hostMatchesDomain(host, "ya.ru"):
		return "yandex"
	case hostMatchesDomain(host, "baidu.com"):
		return "baidu"
	case hostMatchesDomain(host, "linux.do"):
		return "linux.do"
	case hostMatchesDomain(host, "v2ex.com"):
		return "v2ex.com"
	case hostMatchesDomain(host, "t.me") || hostMatchesDomain(host, "telegram.org") || hostMatchesDomain(host, "telegram.me"):
		return "telegram"
	case hostMatchesDomain(host, "github.com"):
		return "github.com"
	case hostMatchesDomain(host, "x.com") || hostMatchesDomain(host, "twitter.com") || host == "t.co":
		return "x.com"
	case hostMatchesDomain(host, "reddit.com"):
		return "reddit.com"
	default:
		return host
	}
}

// matchBrandLabel matches a search engine's country domains (google.com.hk,
// yandex.com.tr) by their label, so a new top-level domain still reports.
func matchBrandLabel(host, brand string) bool {
	for label := range strings.SplitSeq(host, ".") {
		if label == brand {
			return true
		}
	}
	return false
}

func hostMatchesDomain(host, domain string) bool {
	return host == domain || strings.HasSuffix(host, "."+domain)
}

// readUserAcquisitionsByID reads the first touches of the given users, like
// readRiskUsersByID and in the same chunks.
func readUserAcquisitionsByID(ids []int) (map[int]UserAcquisition, error) {
	rows := make(map[int]UserAcquisition, len(ids))
	for chunk := range slices.Chunk(ids, sharedAddressChunk) {
		var found []UserAcquisition
		if err := DB.Where("user_id IN ?", chunk).Find(&found).Error; err != nil {
			return nil, err
		}
		for _, row := range found {
			rows[row.UserId] = row
		}
	}
	return rows, nil
}

// readPromotionChannelCodes maps each of the given inviters that is a
// promotion channel (an affiliate with a tier) to its invite code. A deleted
// channel's account still names the channel its invitees came through.
func readPromotionChannelCodes(inviterIDs []int) (map[int]string, error) {
	codes := make(map[int]string)
	for chunk := range slices.Chunk(inviterIDs, sharedAddressChunk) {
		var found []struct {
			UserId  int
			AffCode string
		}
		err := DB.Table("affiliates").
			Select("affiliates.user_id, users.aff_code").
			Joins("JOIN users ON users.id = affiliates.user_id").
			Where("affiliates.tier <> ? AND affiliates.user_id IN ?", "", chunk).
			Scan(&found).Error
		if err != nil {
			return nil, err
		}
		for _, row := range found {
			codes[row.UserId] = row.AffCode
		}
	}
	return codes, nil
}

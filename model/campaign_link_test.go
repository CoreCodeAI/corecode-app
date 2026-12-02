package model

import (
	"net/url"
	"strconv"
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCampaignVocabularyProducesValidLinks(t *testing.T) {
	for _, source := range CampaignSources {
		t.Run(source.Value, func(t *testing.T) {
			assert.NotEmpty(t, source.Label)
			require.NotEmpty(t, source.DefaultMedium)
			assert.True(t, campaignVocabularyHas(CampaignMedia, source.DefaultMedium), "default medium %q is not offered", source.DefaultMedium)
			_, err := NormalizeCampaignLinkInput(CampaignLinkInput{
				Slug: source.Value + "-launch", Source: source.Value, Medium: source.DefaultMedium,
				Campaign: "launch_202612", TargetPath: "/",
			})
			assert.NoError(t, err)
		})
	}
	for _, path := range CampaignTargetPaths {
		_, err := NormalizeCampaignLinkInput(CampaignLinkInput{Slug: "t", Source: "x", Medium: "social", Campaign: "c", TargetPath: path})
		assert.NoError(t, err, path)
	}
}

func TestNormalizeCampaignLinkInput(t *testing.T) {
	valid := CampaignLinkInput{
		Slug: " Launch-X ", Source: "X", Medium: "social", Campaign: "Launch_202612", Content: "pinned_post",
		Term: "  Claude   API ", TargetPath: "/en/", Note: " pinned tweet ",
	}
	link, err := NormalizeCampaignLinkInput(valid)
	require.NoError(t, err)
	assert.Equal(t, CampaignLink{
		Slug: "launch-x", Source: "x", Medium: "social", Campaign: "launch_202612", Content: "pinned_post",
		Term: "claude api", TargetPath: "/en/", Note: "pinned tweet",
	}, link)

	for name, tc := range map[string]struct {
		edit func(*CampaignLinkInput)
		want error
	}{
		"slug with a slash":       {func(in *CampaignLinkInput) { in.Slug = "a/b" }, ErrCampaignLinkSlug},
		"slug starting with dash": {func(in *CampaignLinkInput) { in.Slug = "-a" }, ErrCampaignLinkSlug},
		"slug of 41 characters":   {func(in *CampaignLinkInput) { in.Slug = "a234567890123456789012345678901234567890" + "1" }, ErrCampaignLinkSlug},
		"source off the list":     {func(in *CampaignLinkInput) { in.Source = "myspace" }, ErrCampaignLinkSource},
		"medium off the list":     {func(in *CampaignLinkInput) { in.Medium = "carrier_pigeon" }, ErrCampaignLinkMedium},
		"empty campaign":          {func(in *CampaignLinkInput) { in.Campaign = "" }, ErrCampaignLinkCampaign},
		"campaign with a space":   {func(in *CampaignLinkInput) { in.Campaign = "spring sale" }, ErrCampaignLinkCampaign},
		"content with a dot":      {func(in *CampaignLinkInput) { in.Content = "ep.3" }, ErrCampaignLinkContent},
		"term with a tab":         {func(in *CampaignLinkInput) { in.Term = "a\tb\x01" }, ErrCampaignLinkTerm},
		"landing off the list":    {func(in *CampaignLinkInput) { in.TargetPath = "/c/launch-x" }, ErrCampaignLinkTarget},
		"external landing":        {func(in *CampaignLinkInput) { in.TargetPath = "//evil.example" }, ErrCampaignLinkTarget},
		"email in the term":       {func(in *CampaignLinkInput) { in.Term = "me@example.com" }, ErrCampaignLinkSecret},
		"phone in the campaign":   {func(in *CampaignLinkInput) { in.Campaign = "call_13800138000" }, ErrCampaignLinkSecret},
		"wallet in the content":   {func(in *CampaignLinkInput) { in.Content = "0x" + "ab12cd34ef56ab12cd34ef56ab12cd34ef56ab12" }, ErrCampaignLinkSecret},
		"key in the term":         {func(in *CampaignLinkInput) { in.Term = "sk-abc" }, ErrCampaignLinkSecret},
	} {
		t.Run(name, func(t *testing.T) {
			input := valid
			tc.edit(&input)
			_, err := NormalizeCampaignLinkInput(input)
			assert.ErrorIs(t, err, tc.want)
		})
	}
}

func TestCampaignLinkUTMOrderAndEmptyTags(t *testing.T) {
	link := CampaignLink{Source: "x", Medium: "social", Campaign: "launch", Term: "claude api"}
	assert.Equal(t, [][2]string{{"utm_source", "x"}, {"utm_medium", "social"}, {"utm_campaign", "launch"}, {"utm_term", "claude api"}}, link.UTM())
}

func TestCampaignLinksRefuseReuse(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			useAffiliateTestDB(t, dialect)
			first, err := CreateCampaignLink(CampaignLinkInput{Slug: "launch-x", Source: "x", Medium: "social", Campaign: "launch", TargetPath: "/"}, 7)
			require.NoError(t, err)
			assert.Equal(t, 7, first.CreatedBy)
			assert.NotZero(t, first.CreatedAt)

			_, err = CreateCampaignLink(CampaignLinkInput{Slug: "LAUNCH-X", Source: "x", Medium: "social", Campaign: "other", TargetPath: "/"}, 7)
			assert.ErrorIs(t, err, ErrCampaignLinkSlugTaken)
			_, err = CreateCampaignLink(CampaignLinkInput{Slug: "launch-x2", Source: "x", Medium: "social", Campaign: "launch", TargetPath: "/en/"}, 7)
			assert.ErrorIs(t, err, ErrCampaignLinkTagsTaken, "the same tags to another page would share one row of figures")

			// Archived links keep their slug and tags reserved, and still resolve.
			archived, err := SetCampaignLinkArchived(first.Id, true)
			require.NoError(t, err)
			assert.NotZero(t, archived.ArchivedAt)
			_, err = CreateCampaignLink(CampaignLinkInput{Slug: "launch-x", Source: "x", Medium: "social", Campaign: "again", TargetPath: "/"}, 7)
			assert.ErrorIs(t, err, ErrCampaignLinkSlugTaken)
			found, err := FindCampaignLinkBySlug("Launch-X")
			require.NoError(t, err)
			assert.Equal(t, first.Id, found.Id)

			restored, err := SetCampaignLinkArchived(first.Id, false)
			require.NoError(t, err)
			assert.Zero(t, restored.ArchivedAt)
			_, err = SetCampaignLinkArchived(first.Id+100, true)
			assert.ErrorIs(t, err, ErrCampaignLinkNotFound)

			// A second link with the same campaign but another source is a new row.
			_, err = CreateCampaignLink(CampaignLinkInput{Slug: "launch-tg", Source: "telegram", Medium: "community", Campaign: "launch", TargetPath: "/"}, 7)
			require.NoError(t, err)
			links, err := ListCampaignLinks()
			require.NoError(t, err)
			require.Len(t, links, 2)
			assert.Equal(t, "launch-tg", links[0].Slug, "newest first")
		})
	}
}

func TestCampaignLinkStats(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			useAffiliateTestDB(t, dialect)
			forum, err := CreateCampaignLink(CampaignLinkInput{Slug: "ld", Source: "linuxdo", Medium: "forum", Campaign: "launch", TargetPath: "/"}, 1)
			require.NoError(t, err)
			pinned, err := CreateCampaignLink(CampaignLinkInput{Slug: "xp", Source: "x", Medium: "social", Campaign: "launch", Content: "pinned", TargetPath: "/"}, 1)
			require.NoError(t, err)
			unused, err := CreateCampaignLink(CampaignLinkInput{Slug: "yt", Source: "youtube", Medium: "video", Campaign: "ep3", TargetPath: "/"}, 1)
			require.NoError(t, err)

			now := common.GetTimestamp()
			user := func(name string, role int, createdAt int64, touch *UserAcquisition) int {
				u := &User{Username: name, Password: "password", DisplayName: name, Role: role, Status: common.UserStatusEnabled, Acquisition: touch}
				require.NoError(t, u.Insert(0))
				require.NoError(t, DB.Model(&User{}).Where("id = ?", u.Id).Update("created_at", createdAt).Error)
				return u.Id
			}
			pay := func(userID int, money float64) {
				require.NoError(t, DB.Create(&TopUp{UserId: userID, Money: money, Status: common.TopUpStatusSuccess, TradeNo: url.QueryEscape(common.GetRandomString(12)), CreateTime: now}).Error)
			}
			// The forum link brought this one, with the tags typed in another
			// case by hand, and no later touch: last touch is the first.
			viaForum := user("via-forum", common.RoleCommonUser, now-3600, &UserAcquisition{Source: "LinuxDo", Medium: "Forum", Campaign: "launch"})
			pay(viaForum, 10)
			pay(viaForum, 5)
			// A direct first visit, then the pinned post before signing up.
			directThenX := user("direct-then-x", common.RoleCommonUser, now-3600, (&UserAcquisition{LandingPath: "/"}).
				WithLastTouch(&UserAcquisition{Source: "x", Medium: "social", Campaign: "launch", Content: "pinned", ReferrerHost: "t.co"}))
			// A hand-written link with another campaign: counted by source and
			// campaign, under no link.
			handWritten := user("hand-written", common.RoleCommonUser, now-3600, &UserAcquisition{Source: "linuxdo", Medium: "forum", Campaign: "spring"})
			pay(handWritten, 20)
			// No acquisition row: unknown.
			user("before-cookie", common.RoleCommonUser, now-3600, nil)
			// Staff and accounts outside the window are left out.
			user("staff", common.RoleAdminUser, now-3600, &UserAcquisition{Source: "linuxdo", Medium: "forum", Campaign: "launch"})
			user("old", common.RoleCommonUser, now-40*86400, &UserAcquisition{Source: "linuxdo", Medium: "forum", Campaign: "launch"})

			var stored UserAcquisition
			require.NoError(t, DB.Where("user_id = ?", directThenX).First(&stored).Error)
			assert.Equal(t, "t.co", stored.LastReferrerHost)
			assert.Equal(t, "pinned", stored.LastContent)
			assert.NotZero(t, stored.LastSeenAt)
			assert.LessOrEqual(t, stored.LastSeenAt, stored.CreatedAt, "a last touch is never after the sign-up")

			stats, err := GetCampaignLinkStats(now - 30*86400)
			require.NoError(t, err)
			assert.Equal(t, int64(4), stats.Registered)

			rows := func(list []CampaignStatsRow) map[string]CampaignStatsRow {
				byKey := make(map[string]CampaignStatsRow, len(list))
				for _, row := range list {
					byKey[row.Key] = row
				}
				return byKey
			}
			key := func(link *CampaignLink) string { return strconv.Itoa(link.Id) }
			links := rows(stats.ByLink)
			require.Len(t, links, 3, "every link is listed, one with no sign-ups too")
			assert.Equal(t, CampaignTouchFigures{Registered: 1, Paid: 1, PaidAmount: 15}, links[key(forum)].First)
			assert.Equal(t, CampaignTouchFigures{Registered: 1, Paid: 1, PaidAmount: 15}, links[key(forum)].Last)
			assert.Equal(t, CampaignTouchFigures{}, links[key(pinned)].First)
			assert.Equal(t, CampaignTouchFigures{Registered: 1}, links[key(pinned)].Last)
			assert.Equal(t, CampaignStatsRow{Key: key(unused)}, links[key(unused)])

			campaigns := rows(stats.ByCampaign)
			assert.Equal(t, CampaignTouchFigures{Registered: 1, Paid: 1, PaidAmount: 15}, campaigns["launch"].First)
			assert.Equal(t, CampaignTouchFigures{Registered: 2, Paid: 1, PaidAmount: 15}, campaigns["launch"].Last)
			assert.Equal(t, CampaignTouchFigures{Registered: 1, Paid: 1, PaidAmount: 20}, campaigns["spring"].First)
			assert.NotContains(t, campaigns, "", "a touch with no campaign is no campaign row")

			sources := rows(stats.BySource)
			assert.Equal(t, CampaignTouchFigures{Registered: 2, Paid: 2, PaidAmount: 35}, sources["linuxdo"].First)
			assert.Equal(t, CampaignTouchFigures{Registered: 1}, sources[AcquisitionChannelDirect].First)
			assert.Equal(t, CampaignTouchFigures{}, sources[AcquisitionChannelDirect].Last)
			assert.Equal(t, CampaignTouchFigures{Registered: 1}, sources["x"].Last)
			assert.Equal(t, CampaignTouchFigures{Registered: 1}, sources[AcquisitionChannelUnknown].First)
			assert.Equal(t, CampaignTouchFigures{Registered: 1}, sources[AcquisitionChannelUnknown].Last)

			all, err := GetCampaignLinkStats(0)
			require.NoError(t, err)
			assert.Equal(t, int64(5), all.Registered, "all time adds the old account, not staff")
		})
	}
}

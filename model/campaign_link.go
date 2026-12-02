package model

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

// CampaignLink is a promotion link an administrator made: /c/<slug> redirects
// to TargetPath with these utm tags. Links are matched to sign-ups by the five
// tags, not by the slug, so a visitor who opens the full link counts as one who
// opens the short one. The tags are unique together (Content and Term are ”
// rather than NULL so the index holds), a link is archived rather than deleted,
// and neither its slug nor its tags change once made, so its numbers stay
// comparable over time.
type CampaignLink struct {
	Id         int    `json:"id" gorm:"primaryKey"`
	Slug       string `json:"slug" gorm:"type:varchar(40);not null;uniqueIndex:idx_campaign_links_slug"`
	Source     string `json:"source" gorm:"type:varchar(100);not null;uniqueIndex:idx_campaign_links_utm,priority:1"`
	Medium     string `json:"medium" gorm:"type:varchar(100);not null;uniqueIndex:idx_campaign_links_utm,priority:2"`
	Campaign   string `json:"campaign" gorm:"type:varchar(100);not null;uniqueIndex:idx_campaign_links_utm,priority:3"`
	Content    string `json:"content" gorm:"type:varchar(100);not null;default:'';uniqueIndex:idx_campaign_links_utm,priority:4"`
	Term       string `json:"term" gorm:"type:varchar(100);not null;default:'';uniqueIndex:idx_campaign_links_utm,priority:5"`
	TargetPath string `json:"target_path" gorm:"type:varchar(200);not null"`
	Note       string `json:"note" gorm:"type:varchar(200);not null;default:''"`
	CreatedBy  int    `json:"created_by" gorm:"not null;default:0"`
	CreatedAt  int64  `json:"created_at" gorm:"not null;default:0"`
	// ArchivedAt hides a link from the generator's list; a printed QR code may
	// still point at it, so /c/<slug> keeps redirecting.
	ArchivedAt int64 `json:"archived_at" gorm:"not null;default:0"`
}

func (CampaignLink) TableName() string {
	return "campaign_links"
}

// CampaignVocabularyEntry is one utm source or medium the generator offers.
// Label is the platform's own name; DefaultMedium is the medium a source
// selects until the administrator picks another.
type CampaignVocabularyEntry struct {
	Value         string `json:"value"`
	Label         string `json:"label"`
	DefaultMedium string `json:"default_medium,omitempty"`
}

// CampaignSources and CampaignMedia are the only utm_source and utm_medium
// values a link may carry, so one platform never reports under two spellings.
// A source named like a promotion channel's invite code (linuxdo, magpie,
// v2ex) reports in the same row of the growth view as that channel's invitees.
// Add a value here, in review; never in the database.
var CampaignSources = []CampaignVocabularyEntry{
	{Value: "linuxdo", Label: "Linux.do", DefaultMedium: "forum"},
	{Value: "v2ex", Label: "V2EX", DefaultMedium: "forum"},
	{Value: "wechat", Label: "微信", DefaultMedium: "social"},
	{Value: "xiaohongshu", Label: "小红书", DefaultMedium: "social"},
	{Value: "zhihu", Label: "知乎", DefaultMedium: "social"},
	{Value: "juejin", Label: "掘金", DefaultMedium: "community"},
	{Value: "bilibili", Label: "哔哩哔哩", DefaultMedium: "video"},
	{Value: "douyin", Label: "抖音", DefaultMedium: "video"},
	{Value: "x", Label: "X", DefaultMedium: "social"},
	{Value: "telegram", Label: "Telegram", DefaultMedium: "community"},
	{Value: "discord", Label: "Discord", DefaultMedium: "community"},
	{Value: "reddit", Label: "Reddit", DefaultMedium: "forum"},
	{Value: "github", Label: "GitHub", DefaultMedium: "referral"},
	{Value: "youtube", Label: "YouTube", DefaultMedium: "video"},
	{Value: "google", Label: "Google", DefaultMedium: "cpc"},
	{Value: "bing", Label: "Bing", DefaultMedium: "cpc"},
	{Value: "newsletter", Label: "Newsletter", DefaultMedium: "email"},
	{Value: "offline", Label: "Offline", DefaultMedium: "qr"},
	{Value: "partner", Label: "Partner", DefaultMedium: "referral"},
}

var CampaignMedia = []CampaignVocabularyEntry{
	{Value: "social", Label: "social"},
	{Value: "forum", Label: "forum"},
	{Value: "community", Label: "community"},
	{Value: "video", Label: "video"},
	{Value: "email", Label: "email"},
	{Value: "cpc", Label: "cpc"},
	{Value: "paid_social", Label: "paid_social"},
	{Value: "referral", Label: "referral"},
	{Value: "qr", Label: "qr"},
}

// CampaignTargetPaths are the pages a link may land on: the static home in
// each language, the sign-up page, pricing and the docs. Each one runs the
// first-touch script, so the touch is written where the visitor lands.
var CampaignTargetPaths = []string{"/", "/en/", "/ja/", "/ko/", "/ru/", "/zh-tw/", "/sign-up", "/pricing", "/docs/"}

var (
	campaignSlugPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	campaignTagPattern     = regexp.MustCompile(`^[a-z0-9_]{1,100}$`)
	campaignContentPattern = regexp.MustCompile(`^[a-z0-9_]{0,100}$`)
	// A tag must never carry a person or a secret: an email, a wallet address,
	// a key or a token, or a run of digits as long as a phone number.
	campaignSecretPattern = regexp.MustCompile(`@|0x[0-9a-f]{40}|sk-|eyj[a-z0-9_-]{10,}|[0-9]{11,}|[0-9a-f]{24,}`)
)

var (
	ErrCampaignLinkSlug      = common.NewMessage("The short name must be 1 to 40 lowercase letters, digits or hyphens, starting with a letter or digit")
	ErrCampaignLinkSlugTaken = common.NewMessage("Another link already uses this short name")
	ErrCampaignLinkSource    = common.NewMessage("Choose a source from the list")
	ErrCampaignLinkMedium    = common.NewMessage("Choose a medium from the list")
	ErrCampaignLinkCampaign  = common.NewMessage("The campaign must be 1 to 100 lowercase letters, digits or underscores")
	ErrCampaignLinkContent   = common.NewMessage("The placement must be up to 100 lowercase letters, digits or underscores")
	ErrCampaignLinkTerm      = common.NewMessage("The keyword must be lowercase, trimmed and at most 100 characters")
	ErrCampaignLinkSecret    = common.NewMessage("A link must not carry an email, an account id, an address or a key")
	ErrCampaignLinkTarget    = common.NewMessage("Choose a landing page from the list")
	ErrCampaignLinkNote      = common.NewMessage("The note must be at most 200 characters")
	ErrCampaignLinkTagsTaken = common.NewMessage("Another link already carries these tags")
	ErrCampaignLinkNotFound  = common.NewMessage("Link not found")
)

// CampaignLinkInput is what the generator sends to create a link.
type CampaignLinkInput struct {
	Slug       string `json:"slug"`
	Source     string `json:"source"`
	Medium     string `json:"medium"`
	Campaign   string `json:"campaign"`
	Content    string `json:"content"`
	Term       string `json:"term"`
	TargetPath string `json:"target_path"`
	Note       string `json:"note"`
}

func campaignVocabularyHas(entries []CampaignVocabularyEntry, value string) bool {
	return slices.ContainsFunc(entries, func(entry CampaignVocabularyEntry) bool { return entry.Value == value })
}

// NormalizeCampaignLinkInput trims and lowercases the input and checks it, so
// a stored link always passes the same rules the redirect and the stats rely
// on.
func NormalizeCampaignLinkInput(input CampaignLinkInput) (CampaignLink, error) {
	link := CampaignLink{
		Slug:       strings.ToLower(strings.TrimSpace(input.Slug)),
		Source:     strings.ToLower(strings.TrimSpace(input.Source)),
		Medium:     strings.ToLower(strings.TrimSpace(input.Medium)),
		Campaign:   strings.ToLower(strings.TrimSpace(input.Campaign)),
		Content:    strings.ToLower(strings.TrimSpace(input.Content)),
		Term:       strings.Join(strings.Fields(strings.ToLower(input.Term)), " "),
		TargetPath: strings.TrimSpace(input.TargetPath),
		Note:       strings.TrimSpace(input.Note),
	}
	switch {
	case !campaignSlugPattern.MatchString(link.Slug):
		return link, ErrCampaignLinkSlug
	case !campaignVocabularyHas(CampaignSources, link.Source):
		return link, ErrCampaignLinkSource
	case !campaignVocabularyHas(CampaignMedia, link.Medium):
		return link, ErrCampaignLinkMedium
	case !campaignTagPattern.MatchString(link.Campaign):
		return link, ErrCampaignLinkCampaign
	case !campaignContentPattern.MatchString(link.Content):
		return link, ErrCampaignLinkContent
	case len([]rune(link.Term)) > firstTouchFieldMaxRunes || strings.ContainsFunc(link.Term, func(r rune) bool { return r < ' ' || r == 0x7f }):
		return link, ErrCampaignLinkTerm
	case !slices.Contains(CampaignTargetPaths, link.TargetPath):
		return link, ErrCampaignLinkTarget
	case len([]rune(link.Note)) > 200:
		return link, ErrCampaignLinkNote
	}
	for _, tag := range []string{link.Slug, link.Campaign, link.Content, link.Term} {
		if campaignSecretPattern.MatchString(tag) {
			return link, ErrCampaignLinkSecret
		}
	}
	return link, nil
}

// CreateCampaignLink stores a new link. A slug or a set of tags already in use,
// archived links included, is refused: neither is ever reused.
func CreateCampaignLink(input CampaignLinkInput, createdBy int) (*CampaignLink, error) {
	link, err := NormalizeCampaignLinkInput(input)
	if err != nil {
		return nil, err
	}
	var taken int64
	if err := DB.Model(&CampaignLink{}).Where("slug = ?", link.Slug).Count(&taken).Error; err != nil {
		return nil, err
	}
	if taken > 0 {
		return nil, ErrCampaignLinkSlugTaken
	}
	if err := DB.Model(&CampaignLink{}).
		Where("source = ? AND medium = ? AND campaign = ? AND content = ? AND term = ?", link.Source, link.Medium, link.Campaign, link.Content, link.Term).
		Count(&taken).Error; err != nil {
		return nil, err
	}
	if taken > 0 {
		return nil, ErrCampaignLinkTagsTaken
	}
	link.CreatedBy = createdBy
	link.CreatedAt = common.GetTimestamp()
	if err := DB.Create(&link).Error; err != nil {
		// Two administrators creating the same link at once: the unique
		// indexes refuse the second.
		if errors.Is(err, gorm.ErrDuplicatedKey) || isUniqueViolation(err) {
			return nil, ErrCampaignLinkTagsTaken
		}
		return nil, err
	}
	return &link, nil
}

func isUniqueViolation(err error) bool {
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "unique") || strings.Contains(text, "duplicate")
}

// ListCampaignLinks returns every link, newest first, archived ones included.
func ListCampaignLinks() ([]CampaignLink, error) {
	var links []CampaignLink
	err := DB.Order("id DESC").Find(&links).Error
	return links, err
}

// SetCampaignLinkArchived archives a link or brings it back. Its slug and tags
// stay reserved either way.
func SetCampaignLinkArchived(id int, archived bool) (*CampaignLink, error) {
	var link CampaignLink
	if err := DB.First(&link, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCampaignLinkNotFound
		}
		return nil, err
	}
	archivedAt := int64(0)
	if archived {
		archivedAt = common.GetTimestamp()
	}
	if err := DB.Model(&link).Update("archived_at", archivedAt).Error; err != nil {
		return nil, err
	}
	link.ArchivedAt = archivedAt
	return &link, nil
}

// FindCampaignLinkBySlug looks a slug up case-insensitively. A slug that cannot
// be a link returns gorm.ErrRecordNotFound without a query.
func FindCampaignLinkBySlug(slug string) (*CampaignLink, error) {
	slug = strings.ToLower(slug)
	if !campaignSlugPattern.MatchString(slug) {
		return nil, gorm.ErrRecordNotFound
	}
	var link CampaignLink
	if err := DB.Where("slug = ?", slug).First(&link).Error; err != nil {
		return nil, err
	}
	return &link, nil
}

// UTM returns the link's tags as query parameters, the empty ones left out.
func (link CampaignLink) UTM() [][2]string {
	tags := [][2]string{
		{"utm_source", link.Source},
		{"utm_medium", link.Medium},
		{"utm_campaign", link.Campaign},
		{"utm_content", link.Content},
		{"utm_term", link.Term},
	}
	return slices.DeleteFunc(tags, func(tag [2]string) bool { return tag[1] == "" })
}

// campaignTagKey is the five tags of a touch or a link, as the stats match
// them: lowercased and trimmed, since a hand-written link may differ in case.
type campaignTagKey struct {
	source, medium, campaign, content, term string
}

func touchTagKey(touch UserAcquisition) campaignTagKey {
	norm := func(value string) string { return strings.Join(strings.Fields(strings.ToLower(value)), " ") }
	return campaignTagKey{norm(touch.Source), norm(touch.Medium), norm(touch.Campaign), norm(touch.Content), norm(touch.Term)}
}

func (link CampaignLink) tagKey() campaignTagKey {
	return campaignTagKey{link.Source, link.Medium, link.Campaign, link.Content, link.Term}
}

// CampaignTouchFigures is what one touch model (first or last) credits to a
// row: the accounts it brought in the window, how many of them paid, and how
// much they paid up to now.
type CampaignTouchFigures struct {
	Registered int64   `json:"registered"`
	Paid       int64   `json:"paid"`
	PaidAmount float64 `json:"paid_amount"`
}

// CampaignStatsRow is one link, campaign or source. First and Last answer
// different questions (who first made the visitor aware, who finally brought
// the sign-up) and must not be added together.
type CampaignStatsRow struct {
	Key   string               `json:"key"`
	First CampaignTouchFigures `json:"first"`
	Last  CampaignTouchFigures `json:"last"`
}

// CampaignLinkStats is the promotion links page's figures for the accounts
// created since Since (0 for all time). BySource uses the growth view's
// channels (AcquisitionChannel), so direct, unknown and referral are rows too;
// unknown includes every account from before the first-touch cookie.
type CampaignLinkStats struct {
	Since      int64              `json:"since"`
	Registered int64              `json:"registered"`
	ByLink     []CampaignStatsRow `json:"by_link"`
	ByCampaign []CampaignStatsRow `json:"by_campaign"`
	BySource   []CampaignStatsRow `json:"by_source"`
}

// GetCampaignLinkStats credits the customers created since since to links,
// campaigns and channels by their first and their last touch. ByLink is keyed
// by the link's id, as a string, and lists every link, archived ones too.
func GetCampaignLinkStats(since int64) (*CampaignLinkStats, error) {
	users, err := readRiskUsers(func(tx *gorm.DB) *gorm.DB {
		tx = tx.Where("role < ?", customerRoleBound)
		if since > 0 {
			tx = tx.Where("created_at >= ?", since)
		}
		return tx
	})
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(users))
	inviterIDs := make([]int, 0, len(users))
	for _, user := range users {
		ids = append(ids, user.Id)
		if user.InviterId > 0 {
			inviterIDs = append(inviterIDs, user.InviterId)
		}
	}
	slices.Sort(inviterIDs)
	inviterIDs = slices.Compact(inviterIDs)
	acquisitions, err := readUserAcquisitionsByID(ids)
	if err != nil {
		return nil, err
	}
	channelCodes, err := readPromotionChannelCodes(inviterIDs)
	if err != nil {
		return nil, err
	}
	links, err := ListCampaignLinks()
	if err != nil {
		return nil, err
	}
	orders, err := readPaidOrders(0, 0)
	if err != nil {
		return nil, err
	}
	paidMoney := make(map[int]float64)
	for _, order := range orders {
		if order.Money > 0 {
			paidMoney[order.UserId] += order.Money
		}
	}

	linkByTags := make(map[campaignTagKey]string, len(links))
	byLink := make(map[string]*CampaignStatsRow, len(links))
	for _, link := range links {
		key := strconv.Itoa(link.Id)
		linkByTags[link.tagKey()] = key
		byLink[key] = &CampaignStatsRow{Key: key}
	}
	byCampaign := make(map[string]*CampaignStatsRow)
	bySource := make(map[string]*CampaignStatsRow)
	credit := func(rows map[string]*CampaignStatsRow, key string, last bool, money float64) {
		if key == "" {
			return
		}
		row := rows[key]
		if row == nil {
			row = &CampaignStatsRow{Key: key}
			rows[key] = row
		}
		figures := &row.First
		if last {
			figures = &row.Last
		}
		figures.Registered++
		if money > 0 {
			figures.Paid++
			figures.PaidAmount += money
		}
	}

	result := &CampaignLinkStats{Since: since}
	for _, user := range users {
		result.Registered++
		money := paidMoney[user.Id]
		row, ok := acquisitions[user.Id]
		if !ok {
			channel := AcquisitionChannel(nil, channelCodes[user.InviterId], user.InviterId > 0)
			credit(bySource, channel, false, money)
			credit(bySource, channel, true, money)
			continue
		}
		for _, last := range []bool{false, true} {
			touch := row
			if last {
				touch = row.LastTouch()
			}
			credit(bySource, AcquisitionChannel(&touch, channelCodes[user.InviterId], user.InviterId > 0), last, money)
			tags := touchTagKey(touch)
			credit(byCampaign, tags.campaign, last, money)
			if key, ok := linkByTags[tags]; ok {
				credit(byLink, key, last, money)
			}
		}
	}
	result.ByLink = sortedCampaignRows(byLink)
	result.ByCampaign = sortedCampaignRows(byCampaign)
	result.BySource = sortedCampaignRows(bySource)
	return result, nil
}

func sortedCampaignRows(rows map[string]*CampaignStatsRow) []CampaignStatsRow {
	sorted := make([]CampaignStatsRow, 0, len(rows))
	for _, row := range rows {
		row.First.PaidAmount = roundTo(row.First.PaidAmount, 2)
		row.Last.PaidAmount = roundTo(row.Last.PaidAmount, 2)
		sorted = append(sorted, *row)
	}
	slices.SortFunc(sorted, func(a, b CampaignStatsRow) int {
		return cmp.Or(cmp.Compare(b.First.Registered, a.First.Registered), cmp.Compare(b.Last.Registered, a.Last.Registered), cmp.Compare(a.Key, b.Key))
	})
	return sorted
}

package model

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"regexp"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"gorm.io/gorm"
)

const (
	// StudioSignInPurpose labels one-time codes that sign the Creation Studio in
	// with a console session. The studio is another origin, so it gets an API key
	// and never the console's session.
	StudioSignInPurpose = "studio_sign_in"
	StudioSignInTTL     = 2 * time.Minute

	// StudioTokenName and StudioTokenGroup are the console's CANVAS_KEY_NAME and
	// CANVAS_KEY_GROUP: both ways into the studio share one key. Only an `auto`
	// key reaches the chat, image and video groups together.
	StudioTokenName  = "创作台"
	StudioTokenGroup = "auto"
)

var (
	ErrStudioSignInInvalid = errors.New("studio sign-in code is invalid or has expired")
	ErrStudioTokenLimit    = errors.New("maximum number of tokens reached")

	studioCodeChallenge = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	studioCodeVerifier  = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
)

type studioSignInState struct {
	CodeChallenge string              `json:"code_challenge"`
	Identity      AuthSessionIdentity `json:"identity"`
}

// StudioSignIn is what a spent code yields. Created tells a new key from one
// the account already had.
type StudioSignIn struct {
	User    User
	Token   Token
	Created bool
}

// CreateStudioSignInCode issues a single-use code for a signed-in console
// session. challenge is the S256 PKCE challenge (RFC 7636) of a verifier only
// the requesting browser holds, so the code is useless to anyone who reads it
// from the address bar.
func CreateStudioSignInCode(identity AuthSessionIdentity, challenge string) (string, error) {
	if !studioCodeChallenge.MatchString(challenge) {
		return "", ErrStudioSignInInvalid
	}
	payload, err := common.Marshal(studioSignInState{CodeChallenge: challenge, Identity: identity})
	if err != nil {
		return "", err
	}
	code, _, err := CreateAuthFlow(AuthFlowCreate{
		Purpose:   StudioSignInPurpose,
		UserId:    identity.UserID,
		SessionId: identity.SessionID,
		Payload:   string(payload),
		ExpiresAt: time.Now().Add(StudioSignInTTL),
	})
	return code, err
}

// ExchangeStudioSignInCode spends a code and returns the account's studio key,
// creating it when the account has none that works. The code is spent before
// the verifier is checked, so a wrong verifier cannot be retried. The session
// that issued the code must still be active.
func ExchangeStudioSignInCode(code, verifier string) (*StudioSignIn, error) {
	if !studioCodeVerifier.MatchString(verifier) {
		return nil, ErrStudioSignInInvalid
	}
	flow, err := ConsumeAuthFlow(code, AuthFlowMatch{Purpose: StudioSignInPurpose})
	if errors.Is(err, ErrAuthFlowInvalid) || errors.Is(err, ErrAuthFlowExpired) || errors.Is(err, ErrAuthFlowConsumed) {
		return nil, ErrStudioSignInInvalid
	}
	if err != nil {
		return nil, err
	}
	var state studioSignInState
	if err := common.UnmarshalJsonStr(flow.Payload, &state); err != nil {
		return nil, ErrStudioSignInInvalid
	}
	digest := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(digest[:])
	if subtle.ConstantTimeCompare([]byte(challenge), []byte(state.CodeChallenge)) != 1 {
		return nil, ErrStudioSignInInvalid
	}

	result := &StudioSignIn{}
	err = DB.Transaction(func(tx *gorm.DB) error {
		// Holds the user row, so two tabs signing in at once share one key.
		if err := ValidateAuthSessionWithTx(tx, state.Identity); err != nil {
			if errors.Is(err, ErrUserSessionInactive) || errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrStudioSignInInvalid
			}
			return err
		}
		if err := tx.First(&result.User, state.Identity.UserID).Error; err != nil {
			return err
		}
		result.Created, err = ensureStudioTokenWithTx(tx, state.Identity.UserID, &result.Token)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ensureStudioTokenWithTx loads the newest studio key a request would accept,
// or creates one. A key the customer disabled, let expire or used up stays as
// it is: signing in again is how the studio replaces it.
func ensureStudioTokenWithTx(tx *gorm.DB, userID int, token *Token) (bool, error) {
	err := tx.Where(map[string]any{
		"user_id": userID, "name": StudioTokenName, "group": StudioTokenGroup, "status": common.TokenStatusEnabled,
	}).
		Where("expired_time = ? OR expired_time > ?", -1, common.GetTimestamp()).
		Where("unlimited_quota = ? OR remain_quota > ?", true, 0).
		Order("id desc").First(token).Error
	if err == nil || !errors.Is(err, gorm.ErrRecordNotFound) {
		return false, err
	}
	var count int64
	if err := tx.Model(&Token{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
		return false, err
	}
	if int(count) >= operation_setting.GetMaxUserTokens() {
		return false, ErrStudioTokenLimit
	}
	key, err := common.GenerateKey()
	if err != nil {
		return false, err
	}
	now := common.GetTimestamp()
	*token = Token{
		UserId:              userID,
		Name:                StudioTokenName,
		Key:                 key,
		Status:              common.TokenStatusEnabled,
		CreatedTime:         now,
		AccessedTime:        now,
		ExpiredTime:         -1,
		UnlimitedQuota:      true,
		Group:               StudioTokenGroup,
		CrossGroupRetry:     true,
		AllowUserQuotaQuery: true,
	}
	return true, tx.Create(token).Error
}

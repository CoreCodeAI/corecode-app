package service

import (
	"errors"
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A key-limit refusal must say the limit is the key's, because the customer
// otherwise compares it with the wallet balance and reads it as a bug.
func TestTokenQuotaErrorNamesTheKeyLimit(t *testing.T) {
	require.NoError(t, i18n.Init())
	previousUnit, previousLang := common.QuotaPerUnit, common.DefaultLanguage
	common.QuotaPerUnit, common.DefaultLanguage = 500000, ""
	t.Cleanup(func() { common.QuotaPerUnit, common.DefaultLanguage = previousUnit, previousLang })

	refusal := &TokenQuotaError{Name: "Image2", Remain: 1021004, Need: 1124250}
	for _, tc := range []struct {
		name, lang, want string
	}{
		{"english", i18n.LangEn, `API key "Image2" has $2.04 left of its own spending limit, and this request needs $2.25 reserved. The limit is set on the key and is separate from the wallet balance: raise it or make it unlimited at https://corecode.live/keys, or use another key`},
		{"nothing stated is bilingual", "", `API 密钥「Image2」自身的额度上限只剩 $2.04，本次需预扣 $2.25。这是密钥上设的限额，不是钱包余额：请到 https://corecode.live/keys 调高该密钥的额度或改为无限额度，或换用其他密钥（API key limit reached: key "Image2" has $2.04 left, needs $2.25; this is the key's own limit, not the wallet balance）`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, refusal.Message(tc.lang))
		})
	}

	t.Run("a key whose name could not be read", func(t *testing.T) {
		got := (&TokenQuotaError{Remain: 0, Need: 500000}).Message(i18n.LangEn)
		assert.Contains(t, got, "This API key has $0 left")
	})

	t.Run("the session keeps the code and status clients match on", func(t *testing.T) {
		apiErr := (&BillingSession{lang: i18n.LangEn}).tokenQuotaError(refusal)
		assert.Equal(t, types.ErrorCodePreConsumeTokenQuotaFailed, apiErr.GetErrorCode())
		assert.Equal(t, http.StatusForbidden, apiErr.StatusCode)
		assert.Equal(t, refusal.Message(i18n.LangEn), apiErr.Error())
		var unwrapped *TokenQuotaError
		assert.True(t, errors.As(apiErr, &unwrapped))
	})

	t.Run("other reservation errors pass through", func(t *testing.T) {
		apiErr := (&BillingSession{lang: i18n.LangEn}).tokenQuotaError(errors.New("db down"))
		assert.Equal(t, "db down", apiErr.Error())
	})
}
